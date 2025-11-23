package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Config struct {
	ListenAddr string   `json:"listenAddr"`
	APIToken   string   `json:"apiToken"`
	CertFile   string   `json:"certFile"`
	KeyFile    string   `json:"keyFile"`
	Agents     []*Agent `json:"agents"`
}

var config Config

type Tunnel struct {
	ID         string    `json:"id"`
	AgentID    string    `json:"agent_id"`
	LocalPort  int       `json:"local_port"`
	RemoteHost string    `json:"remote_host"`
	RemotePort int       `json:"remote_port"`
	TTL        int       `json:"ttl"` // seconds
	CreatedAt  time.Time `json:"created_at"`
}

type Agent struct {
	ID        string `json:"id"`
	Connected bool   `json:"connected"`
}

// In-memory state
var (
	tunnels      = make(map[string]*Tunnel)
	tunnelsMutex sync.RWMutex

	agents      []*Agent
	agentsMutex sync.RWMutex
)

// --- Middleware ---
func loadConfig(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	// Initialize agents from config
	agents = config.Agents

	return nil
}

// --- Middleware ---
func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		if token != "Bearer "+config.APIToken {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// --- Handlers ---
func createTunnelHandler(w http.ResponseWriter, r *http.Request) {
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

	tunnelID := fmt.Sprintf("%d", rand.Int63())
	t := &Tunnel{
		ID:         tunnelID,
		AgentID:    req.AgentID,
		LocalPort:  req.LocalPort,
		RemoteHost: req.RemoteHost,
		RemotePort: req.RemotePort,
		TTL:        req.TTL,
		CreatedAt:  time.Now(),
	}

	tunnelsMutex.Lock()
	tunnels[tunnelID] = t
	tunnelsMutex.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(t)
}

func listTunnelsHandler(w http.ResponseWriter, _ *http.Request) {
	tunnelsMutex.RLock()
	defer tunnelsMutex.RUnlock()

	var list []*Tunnel
	for _, t := range tunnels {
		list = append(list, t)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

func getOrDeleteTunnelHandler(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 3 {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	id := parts[2]

	tunnelsMutex.Lock()
	defer tunnelsMutex.Unlock()

	t, ok := tunnels[id]
	if !ok {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(t)
	case http.MethodDelete:
		delete(tunnels, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func listAgentsHandler(w http.ResponseWriter, r *http.Request) {
	agentsMutex.RLock()
	defer agentsMutex.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agents)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	agentsMutex.RLock()
	defer agentsMutex.RUnlock()

	allConnected := true
	for _, a := range agents {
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

// --- Main ---
func main() {
	// Load configuration
	if err := loadConfig("config.json"); err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Loaded configuration with %d agents", len(agents))

	http.HandleFunc("/tunnels", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			createTunnelHandler(w, r)
		case http.MethodGet:
			listTunnelsHandler(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	http.HandleFunc("/tunnels/", authMiddleware(getOrDeleteTunnelHandler))
	http.HandleFunc("/agents", authMiddleware(listAgentsHandler))
	http.HandleFunc("/health", authMiddleware(healthHandler))

	log.Println("Starting HTTPS server on", config.ListenAddr)
	err := http.ListenAndServeTLS(config.ListenAddr, config.CertFile, config.KeyFile, nil)
	if err != nil {
		log.Fatal(err)
	}
}
