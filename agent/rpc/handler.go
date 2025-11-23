package rpc

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"tunnel-broker/agent/config"
	"tunnel-broker/agent/models"
	"tunnel-broker/agent/tunnel"

	"github.com/hashicorp/yamux"
)

// Handler manages JSON-RPC message handling for the agent
type Handler struct {
	cfg          *models.Config
	tunnelMgr    *tunnel.Manager
	shutdownFunc func()
}

// NewHandler creates a new RPC handler
func NewHandler(cfg *models.Config, tunnelMgr *tunnel.Manager) *Handler {
	return &Handler{
		cfg:       cfg,
		tunnelMgr: tunnelMgr,
	}
}

// SetShutdownFunc sets the shutdown callback function
func (h *Handler) SetShutdownFunc(fn func()) {
	h.shutdownFunc = fn
}

// HandleMessages processes control stream pings and accepts command streams
func (h *Handler) HandleMessages(controlStream *yamux.Stream, session *yamux.Session) {
	// Handle pings on control stream (stream 0)
	go h.handleControlStream(controlStream)

	// Accept command streams from broker
	for {
		stream, err := session.AcceptStream()
		if err != nil {
			log.Printf("AGT: Session closed: %v", err)
			return
		}

		log.Println("AGT: Accepted command stream from broker")

		// Handle each command in a goroutine
		go h.handleCommandStream(stream)
	}
}

// handleControlStream processes ping messages on the control stream
func (h *Handler) handleControlStream(controlStream *yamux.Stream) {
	decoder := json.NewDecoder(controlStream)
	encoder := json.NewEncoder(controlStream)

	// Send initial ping
	initialPing := models.JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  "ping",
		ID:      1,
	}
	if err := encoder.Encode(initialPing); err != nil {
		log.Printf("AGT: Error sending initial ping: %v", err)
		return
	}
	log.Println("AGT: → Sent initial ping to broker")

	// Start periodic ping sender
	pingID := 1
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			pingID++
			ping := models.JSONRPCRequest{
				JSONRPC: "2.0",
				Method:  "ping",
				ID:      pingID,
			}
			if err := encoder.Encode(ping); err != nil {
				log.Printf("AGT: Error sending periodic ping: %v", err)
				return
			}
			log.Println("AGT: → Sent periodic ping to broker")
		}
	}()

	for {
		// Try to decode as response first (for our ping responses)
		var resp models.JSONRPCResponse
		var req models.JSONRPCRequest

		// Peek at the message to determine type
		raw := json.RawMessage{}
		if err := decoder.Decode(&raw); err != nil {
			log.Printf("AGT: Error reading control message: %v", err)
			return
		}

		// Try to unmarshal as response first (has "result" field)
		if err := json.Unmarshal(raw, &resp); err == nil && resp.Result != nil {
			log.Printf("AGT: ← Received pong from broker: %v", resp.Result)
			continue
		}

		// Otherwise treat as request (has "method" field)
		if err := json.Unmarshal(raw, &req); err != nil {
			log.Printf("AGT: Error parsing control message: %v", err)
			continue
		}

		log.Printf("AGT: Received on control stream: method=%s id=%v", req.Method, req.ID)

		switch req.Method {
		case "ping":
			// Respond to ping from broker
			encoder.Encode(models.JSONRPCResponse{
				JSONRPC: "2.0",
				Result:  "pong",
				ID:      req.ID,
			})
		case "shutdown":
			// Handle shutdown command from broker
			log.Println("AGT: Received shutdown command from broker")
			encoder.Encode(models.JSONRPCResponse{
				JSONRPC: "2.0",
				Result:  "shutting down",
				ID:      req.ID,
			})
			// Trigger shutdown after response
			if h.shutdownFunc != nil {
				go h.shutdownFunc()
			}
			return
		default:
			log.Printf("AGT: Unknown control method: %s", req.Method)
			if req.ID != nil {
				encoder.Encode(models.JSONRPCResponse{
					JSONRPC: "2.0",
					Error: &models.RPCError{
						Code:    -32601,
						Message: "Method not found",
					},
					ID: req.ID,
				})
			}
		}
	}
}

// handleCommandStream processes tunnel commands on a command stream
func (h *Handler) handleCommandStream(cmdStream *yamux.Stream) {
	defer cmdStream.Close()

	decoder := json.NewDecoder(cmdStream)
	encoder := json.NewEncoder(cmdStream)

	var req models.JSONRPCRequest
	err := decoder.Decode(&req)
	if err != nil {
		log.Printf("AGT: Error reading command: %v", err)
		return
	}

	log.Printf("AGT: Received command: method=%s id=%v", req.Method, req.ID)

	switch req.Method {
	case "tunnel.create":
		h.handleTunnelCreate(&req, encoder)
	case "tunnel.delete":
		h.handleTunnelDelete(&req, encoder)
	default:
		log.Printf("AGT: Unknown command: %s", req.Method)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32601,
				Message: "Method not found",
			},
			ID: req.ID,
		})
	}
}

// handleTunnelCreate processes tunnel.create requests
func (h *Handler) handleTunnelCreate(req *models.JSONRPCRequest, encoder *json.Encoder) {
	// Parse tunnel params
	paramsJSON, _ := json.Marshal(req.Params)
	var params models.TunnelParams
	if err := json.Unmarshal(paramsJSON, &params); err != nil {
		log.Printf("AGT: Error parsing tunnel params: %v", err)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32602,
				Message: "Invalid params",
			},
			ID: req.ID,
		})
		return
	}

	// Validate target is allowed
	if !config.IsTargetAllowed(h.cfg, params.RemoteHost, params.RemotePort) {
		log.Printf("AGT: Target %s:%d not allowed", params.RemoteHost, params.RemotePort)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32603,
				Message: "Target not allowed by policy",
			},
			ID: req.ID,
		})
		return
	}

	log.Printf("AGT: Creating tunnel %s on port %d to %s:%d",
		params.TunnelID, params.LocalPort, params.RemoteHost, params.RemotePort)

	// Create the tunnel
	err := h.tunnelMgr.Create(params.TunnelID, params.LocalPort, params.RemoteHost, params.RemotePort)
	if err != nil {
		log.Printf("AGT: Failed to create tunnel: %v", err)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32603,
				Message: fmt.Sprintf("Failed to create tunnel: %v", err),
			},
			ID: req.ID,
		})
		return
	}

	log.Printf("AGT: ✓ Tunnel %s created successfully", params.TunnelID)

	// Send success response
	encoder.Encode(models.JSONRPCResponse{
		JSONRPC: "2.0",
		Result:  map[string]string{"status": "ok"},
		ID:      req.ID,
	})
}

// handleTunnelDelete processes tunnel.delete requests
func (h *Handler) handleTunnelDelete(req *models.JSONRPCRequest, encoder *json.Encoder) {
	// Parse delete params
	paramsJSON, _ := json.Marshal(req.Params)
	var params struct {
		TunnelID string `json:"tunnel_id"`
	}
	if err := json.Unmarshal(paramsJSON, &params); err != nil {
		log.Printf("AGT: Error parsing delete params: %v", err)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32602,
				Message: "Invalid params",
			},
			ID: req.ID,
		})
		return
	}

	log.Printf("AGT: Deleting tunnel %s", params.TunnelID)

	// Delete the tunnel
	err := h.tunnelMgr.Delete(params.TunnelID)
	if err != nil {
		log.Printf("AGT: Failed to delete tunnel: %v", err)
		encoder.Encode(models.JSONRPCResponse{
			JSONRPC: "2.0",
			Error: &models.RPCError{
				Code:    -32603,
				Message: fmt.Sprintf("Failed to delete tunnel: %v", err),
			},
			ID: req.ID,
		})
		return
	}

	log.Printf("AGT: ✓ Tunnel %s deleted successfully", params.TunnelID)

	// Send success response
	encoder.Encode(models.JSONRPCResponse{
		JSONRPC: "2.0",
		Result:  map[string]string{"status": "ok"},
		ID:      req.ID,
	})
}
