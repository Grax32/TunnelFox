package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

// ConfigHandler handles HTTP requests for auto-configuration
type ConfigHandler struct {
	certFile string
}

// NewConfigHandler creates a new config handler
func NewConfigHandler(certFile string) *ConfigHandler {
	return &ConfigHandler{
		certFile: certFile,
	}
}

// AutoConfig handles GET /config/auto - returns server certificate for agent setup
func (h *ConfigHandler) AutoConfig(w http.ResponseWriter, r *http.Request) {
	// Read the server certificate
	certPEM, err := os.ReadFile(h.certFile)
	if err != nil {
		log.Printf("BRK: Failed to read certificate for auto-config: %v", err)
		http.Error(w, "Failed to read server certificate", http.StatusInternalServerError)
		return
	}

	// Return JSON with the certificate
	response := map[string]string{
		"serverCert": string(certPEM),
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("BRK: Failed to encode auto-config response: %v", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}

	log.Printf("BRK: Auto-config requested from %s", r.RemoteAddr)
}
