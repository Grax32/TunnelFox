package handlers

import (
	"net/http"
	"sync"
)

// HealthHandler handles HTTP requests for health checks
type HealthHandler struct {
	agents []*Agent
	mutex  *sync.RWMutex
}

// NewHealthHandler creates a new health handler
func NewHealthHandler(agents []*Agent, mutex *sync.RWMutex) *HealthHandler {
	return &HealthHandler{
		agents: agents,
		mutex:  mutex,
	}
}

// Check handles GET /health - checks if all agents are connected
func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	allConnected := true
	for _, a := range h.agents {
		if !a.Connected {
			allConnected = false
			break
		}
	}

	if allConnected {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	} else {
		http.Error(w, "Some agents disconnected", http.StatusServiceUnavailable)
	}
}
