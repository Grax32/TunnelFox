package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"
)

// JSONRPCRequest represents a JSON-RPC 2.0 request
type JSONRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
	ID      interface{} `json:"id,omitempty"`
}

// ShutdownHandler handles graceful shutdown of broker and agents
type ShutdownHandler struct {
	agents     []*Agent
	mutex      *sync.RWMutex
	shutdownFn func()
}

// NewShutdownHandler creates a new shutdown handler
func NewShutdownHandler(agents []*Agent, mutex *sync.RWMutex, shutdownFn func()) *ShutdownHandler {
	return &ShutdownHandler{
		agents:     agents,
		mutex:      mutex,
		shutdownFn: shutdownFn,
	}
}

// Shutdown handles POST /api/shutdown - sends shutdown to all agents and stops broker
func (h *ShutdownHandler) Shutdown(w http.ResponseWriter, r *http.Request) {
	log.Println("BRK: Shutdown requested via API")

	h.mutex.RLock()
	agentCount := len(h.agents)
	shutdownCount := 0
	h.mutex.RUnlock()

	// Send shutdown command to all agents
	h.mutex.RLock()
	for _, agent := range h.agents {
		if agent.Connected && agent.Session != nil {
			// Open a control stream to send shutdown command
			controlStream, err := agent.Session.Open()
			if err != nil {
				log.Printf("BRK: Failed to open control stream for agent %s: %v", agent.ID, err)
				continue
			}

			shutdownCmd := JSONRPCRequest{
				JSONRPC: "2.0",
				Method:  "shutdown",
				ID:      time.Now().UnixNano(),
			}

			encoder := json.NewEncoder(controlStream)
			if err := encoder.Encode(shutdownCmd); err != nil {
				log.Printf("BRK: Failed to send shutdown to agent %s: %v", agent.ID, err)
			} else {
				log.Printf("BRK: Sent shutdown command to agent %s", agent.ID)
				shutdownCount++
			}
			controlStream.Close()
		}
	}
	h.mutex.RUnlock()

	// Send response
	response := map[string]interface{}{
		"message":         "Shutdown initiated",
		"agents_total":    agentCount,
		"agents_notified": shutdownCount,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)

	// Give agents time to shutdown gracefully, then stop broker
	go func() {
		time.Sleep(2 * time.Second)
		log.Println("BRK: Initiating broker shutdown...")
		if h.shutdownFn != nil {
			h.shutdownFn()
		}
	}()
}
