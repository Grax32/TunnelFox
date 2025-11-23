package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"tunnel-broker/broker/logger"
	"tunnel-broker/broker/metrics"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

// Agent represents an agent in the system
type Agent struct {
	ID        string          `json:"id"`
	Connected bool            `json:"connected"`
	Conn      *websocket.Conn `json:"-"` // WebSocket connection (not serialized)
	Session   *yamux.Session  `json:"-"` // Yamux session for multiplexing
}

// AgentHandler handles HTTP requests for agent operations
type AgentHandler struct {
	agents           []*Agent
	mutex            *sync.RWMutex
	upgrader         websocket.Upgrader
	requestIDCounter int64
}

// NewAgentHandler creates a new agent handler
func NewAgentHandler(agents []*Agent, mutex *sync.RWMutex, allowedOrigins []string) *AgentHandler {
	// Setup CheckOrigin function
	checkOrigin := func(r *http.Request) bool {
		// If no allowed origins configured, allow all (backward compatible)
		if len(allowedOrigins) == 0 {
			return true
		}

		origin := r.Header.Get("Origin")
		if origin == "" {
			// No origin header - allow (for non-browser clients)
			return true
		}

		// Check if origin is in allowed list
		for _, allowed := range allowedOrigins {
			if origin == allowed {
				return true
			}
		}

		logger.Log.Warn("Rejected WebSocket connection from disallowed origin", "origin", origin, "remote_addr", r.RemoteAddr)
		return false
	}

	return &AgentHandler{
		agents: agents,
		mutex:  mutex,
		upgrader: websocket.Upgrader{
			CheckOrigin: checkOrigin,
		},
	}
}

// List handles GET /agents - lists all agents
func (h *AgentHandler) List(w http.ResponseWriter, r *http.Request) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(h.agents)
}

// Connect handles GET /agents/connect - upgrades to WebSocket for agent connection
func (h *AgentHandler) Connect(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Log.Error("Failed to upgrade connection to WebSocket", "error", err, "remote_addr", r.RemoteAddr)
		http.Error(w, "Failed to upgrade to WebSocket", http.StatusInternalServerError)
		return
	}
	defer conn.Close()

	// Extract agent ID from header
	agentID := r.Header.Get("Agent-ID")
	if agentID == "" {
		agentID = "unknown-agent" // Fallback if not provided
		logger.Log.Warn("Agent connected without Agent-ID header", "remote_addr", r.RemoteAddr)
	}

	// Wrap WebSocket in a ReadWriteCloser adapter for yamux
	wsAdapter := &websocketAdapter{conn: conn}

	// Create yamux session (server side)
	yamuxConfig := yamux.DefaultConfig()
	yamuxConfig.LogOutput = io.Discard // Suppress yamux debug logs
	session, err := yamux.Server(wsAdapter, yamuxConfig)
	if err != nil {
		logger.Log.Error("Failed to create yamux session", "error", err, "agent_id", agentID)
		return
	}
	defer session.Close()

	logger.Log.Info("Yamux session established", "agent_id", agentID)

	// Accept the control stream (stream 0)
	controlStream, err := session.AcceptStream()
	if err != nil {
		logger.Log.Error("Failed to accept control stream", "error", err, "agent_id", agentID)
		return
	}
	defer controlStream.Close()

	logger.Log.Debug("Control stream established", "agent_id", agentID)

	// Register the agent connection (create if doesn't exist)
	h.mutex.Lock()
	agentFound := false
	for _, agent := range h.agents {
		if agent.ID == agentID {
			agent.Connected = true
			agent.Conn = conn
			agent.Session = session
			agentFound = true
			break
		}
	}

	// If agent doesn't exist, create it
	if !agentFound {
		newAgent := &Agent{
			ID:        agentID,
			Connected: true,
			Conn:      conn,
			Session:   session,
		}
		h.agents = append(h.agents, newAgent)
		logger.Log.Info("Registered new agent", "agent_id", agentID)
	}
	h.mutex.Unlock()

	// Track metrics
	metrics.ActiveAgents.Inc()
	metrics.AgentConnections.WithLabelValues(agentID).Inc()
	defer func() {
		metrics.ActiveAgents.Dec()
		metrics.AgentDisconnections.WithLabelValues(agentID, "disconnected").Inc()
	}()

	logger.Log.Info("Agent connected", "agent_id", agentID, "remote_addr", r.RemoteAddr)

	// Unregister on disconnect
	defer func() {
		h.mutex.Lock()
		for _, agent := range h.agents {
			if agent.ID == agentID {
				agent.Connected = false
				agent.Conn = nil
				agent.Session = nil
				break
			}
		}
		h.mutex.Unlock()
		logger.Log.Info("Agent disconnected", "agent_id", agentID, "remote_addr", r.RemoteAddr)
	}() // JSON-RPC 2.0 message structures
	type JSONRPCRequest struct {
		JSONRPC string      `json:"jsonrpc"`
		Method  string      `json:"method"`
		Params  interface{} `json:"params,omitempty"`
		ID      interface{} `json:"id,omitempty"`
	}

	type RPCError struct {
		Code    int         `json:"code"`
		Message string      `json:"message"`
		Data    interface{} `json:"data,omitempty"`
	}

	type JSONRPCResponse struct {
		JSONRPC string      `json:"jsonrpc"`
		Result  interface{} `json:"result,omitempty"`
		Error   *RPCError   `json:"error,omitempty"`
		ID      interface{} `json:"id"`
	}

	// Use JSON decoder on the control stream
	decoder := json.NewDecoder(controlStream)
	encoder := json.NewEncoder(controlStream)

	// Keep connection alive and handle messages
	for {
		var req JSONRPCRequest
		err := decoder.Decode(&req)
		if err != nil {
			logger.Log.Error("Error reading message from control stream", "error", err, "agent_id", agentID)
			break
		}

		logger.Log.Debug("Received message from agent", "agent_id", agentID, "method", req.Method, "id", req.ID)

		// Handle different methods
		switch req.Method {
		case "ping":
			// Respond with pong
			if err := encoder.Encode(JSONRPCResponse{
				JSONRPC: "2.0",
				Result:  "pong",
				ID:      req.ID,
			}); err != nil {
				logger.Log.Error("Error sending pong response", "error", err, "agent_id", agentID)
				break
			}
			logger.Log.Debug("Sent pong response to agent", "agent_id", agentID)
		default:

			logger.Log.Warn("Received unknown method from agent", "agent_id", agentID, "method", req.Method)
			if req.ID != nil {
				encoder.Encode(JSONRPCResponse{
					JSONRPC: "2.0",
					Error: &RPCError{
						Code:    -32601,
						Message: "Method not found",
					},
					ID: req.ID,
				})
			}
			// Log error and close connection gracefully
			logger.Log.Info("Closing connection due to unknown method", "agent_id", agentID, "method", req.Method)
			return
		}
	}

	logger.Log.Debug("Control stream ended", "agent_id", agentID, "remote_addr", r.RemoteAddr)
}

// SendCommand sends a JSON-RPC command to a specific agent
// Opens a new yamux stream per command for isolated request/response
func (h *AgentHandler) SendCommand(agentID string, method string, params interface{}) (interface{}, error) {
	start := time.Now()
	var status string
	var errorType string

	defer func() {
		metrics.CommandLatency.WithLabelValues(agentID, method, status).Observe(time.Since(start).Seconds())
		if status == "error" {
			metrics.CommandErrors.WithLabelValues(agentID, method, errorType).Inc()
		}
	}()

	metrics.CommandsIssued.WithLabelValues(agentID, method).Inc()

	h.mutex.RLock()
	var session *yamux.Session
	for _, agent := range h.agents {
		if agent.ID == agentID && agent.Connected {
			session = agent.Session
			break
		}
	}
	h.mutex.RUnlock()

	if session == nil {
		status = "error"
		errorType = "agent_not_connected"
		return nil, fmt.Errorf("agent %s not connected", agentID)
	}

	// Open a new stream for this command
	stream, err := session.Open()
	if err != nil {
		status = "error"
		errorType = "stream_open_failed"
		return nil, fmt.Errorf("failed to open command stream: %w", err)
	}
	defer stream.Close()

	logger.Log.Debug("Opened command stream", "agent_id", agentID, "method", method)

	// Send JSON-RPC request
	type JSONRPCRequest struct {
		JSONRPC string      `json:"jsonrpc"`
		Method  string      `json:"method"`
		Params  interface{} `json:"params,omitempty"`
		ID      int         `json:"id"`
	}

	type JSONRPCResponse struct {
		JSONRPC string      `json:"jsonrpc"`
		Result  interface{} `json:"result,omitempty"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
		ID int `json:"id"`
	}

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
		ID:      int(atomic.AddInt64(&h.requestIDCounter, 1)),
	}

	encoder := json.NewEncoder(stream)
	if err := encoder.Encode(req); err != nil {
		status = "error"
		errorType = "encode_failed"
		return nil, fmt.Errorf("failed to send command: %w", err)
	}

	logger.Log.Debug("Sent command, waiting for response", "agent_id", agentID, "method", method, "request_id", req.ID)

	// Set read deadline to prevent hanging
	stream.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer stream.SetReadDeadline(time.Time{}) // Clear deadline

	// Read response
	var resp JSONRPCResponse
	decoder := json.NewDecoder(stream)
	if err := decoder.Decode(&resp); err != nil {
		status = "error"
		errorType = "decode_failed"
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	logger.Log.Debug("Received command response", "agent_id", agentID, "method", method, "has_error", resp.Error != nil)

	if resp.Error != nil {
		status = "error"
		errorType = "agent_error"
		return nil, fmt.Errorf("agent error: %s", resp.Error.Message)
	}

	status = "success"
	return resp.Result, nil
}

// websocketAdapter adapts websocket.Conn to io.ReadWriteCloser for yamux
type websocketAdapter struct {
	conn *websocket.Conn
}

func (w *websocketAdapter) Read(p []byte) (n int, err error) {
	msgType, reader, err := w.conn.NextReader()
	if err != nil {
		return 0, err
	}
	if msgType != websocket.BinaryMessage {
		return 0, fmt.Errorf("expected binary message, got %d", msgType)
	}
	return reader.Read(p)
}

func (w *websocketAdapter) Write(p []byte) (n int, err error) {
	writer, err := w.conn.NextWriter(websocket.BinaryMessage)
	if err != nil {
		return 0, err
	}
	n, err = writer.Write(p)
	if err != nil {
		return n, err
	}
	return n, writer.Close()
}

func (w *websocketAdapter) Close() error {
	return w.conn.Close()
}
