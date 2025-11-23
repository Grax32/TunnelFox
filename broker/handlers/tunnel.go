package handlers

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"tunnel-broker/broker/logger"
	"tunnel-broker/broker/metrics"
	"tunnel-broker/broker/storage"

	"github.com/go-chi/chi/v5"
)

// TunnelHandler handles HTTP requests for tunnel operations
type TunnelHandler struct {
	store        storage.TunnelStore
	agentHandler *AgentHandler
}

// NewTunnelHandler creates a new tunnel handler
func NewTunnelHandler(store storage.TunnelStore, agentHandler *AgentHandler) *TunnelHandler {
	return &TunnelHandler{
		store:        store,
		agentHandler: agentHandler,
	}
}

// Create handles POST /tunnels - creates a new tunnel
func (h *TunnelHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AgentID    string `json:"agent_id"`
		LocalPort  int    `json:"local_port"`
		RemoteHost string `json:"remote_host"`
		RemotePort int    `json:"remote_port"`
		TTL        int    `json:"ttl"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate input parameters
	if req.LocalPort < 1 || req.LocalPort > 65535 {
		http.Error(w, "Invalid local_port: must be between 1 and 65535", http.StatusBadRequest)
		return
	}
	if req.RemotePort < 1 || req.RemotePort > 65535 {
		http.Error(w, "Invalid remote_port: must be between 1 and 65535", http.StatusBadRequest)
		return
	}
	if req.RemoteHost == "" {
		http.Error(w, "remote_host is required", http.StatusBadRequest)
		return
	}
	if req.AgentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}

	tunnelID := fmt.Sprintf("%d", rand.Int63())
	tunnel := &storage.Tunnel{
		ID:         tunnelID,
		AgentID:    req.AgentID,
		LocalPort:  req.LocalPort,
		RemoteHost: req.RemoteHost,
		RemotePort: req.RemotePort,
		TTL:        req.TTL,
		CreatedAt:  time.Now(),
	}

	if err := h.store.Create(tunnel); err != nil {
		http.Error(w, fmt.Sprintf("BRK: Failed to create tunnel: %v", err), http.StatusInternalServerError)
		return
	}

	// Track metrics
	metrics.ActiveTunnels.Inc()
	metrics.TunnelsCreated.WithLabelValues(req.AgentID).Inc()

	// Send tunnel.create command to agent
	params := map[string]any{
		"tunnel_id":   tunnelID,
		"local_port":  req.LocalPort,
		"remote_host": req.RemoteHost,
		"remote_port": req.RemotePort,
	}

	result, err := h.agentHandler.SendCommand(req.AgentID, "tunnel.create", params)
	if err != nil {
		logger.Log.Error("Failed to send tunnel.create command to agent", "error", err, "agent_id", req.AgentID, "tunnel_id", tunnelID)
		// Rollback tunnel creation
		h.store.Delete(tunnelID)
		metrics.ActiveTunnels.Dec()
		http.Error(w, fmt.Sprintf("BRK: Failed to send command to agent: %v", err), http.StatusInternalServerError)
		return
	}

	logger.Log.Info("Tunnel created successfully", "tunnel_id", tunnelID, "agent_id", req.AgentID, "local_port", req.LocalPort, "remote_host", req.RemoteHost, "remote_port", req.RemotePort, "result", result)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tunnel)
}

// List handles GET /tunnels - lists all tunnels
func (h *TunnelHandler) List(w http.ResponseWriter, r *http.Request) {
	list := h.store.List()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// Get handles GET /tunnels/{id} - retrieves a specific tunnel
func (h *TunnelHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	tunnel, err := h.store.Get(id)
	if err != nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tunnel)
}

// Delete handles DELETE /tunnels/{id} - deletes a specific tunnel
func (h *TunnelHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	// Get tunnel info before deleting
	tunnel, err := h.store.Get(id)
	if err != nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	// Send tunnel.delete command to agent
	params := map[string]interface{}{
		"tunnel_id": id,
	}

	_, err = h.agentHandler.SendCommand(tunnel.AgentID, "tunnel.delete", params)
	if err != nil {
		logger.Log.Warn("Failed to send delete command to agent, continuing with deletion", "error", err, "agent_id", tunnel.AgentID, "tunnel_id", id)
		// Continue with deletion anyway
	}

	if err := h.store.Delete(id); err != nil {
		logger.Log.Error("Failed to delete tunnel from store", "error", err, "tunnel_id", id)
		http.Error(w, "Failed to delete tunnel", http.StatusInternalServerError)
		return
	}

	// Track metrics
	metrics.ActiveTunnels.Dec()
	metrics.TunnelsDeleted.WithLabelValues(tunnel.AgentID, "user_request").Inc()

	logger.Log.Info("Tunnel deleted successfully", "tunnel_id", id, "agent_id", tunnel.AgentID)

	w.WriteHeader(http.StatusNoContent)
}
