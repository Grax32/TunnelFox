package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"tunnel-broker/broker/handlers"
	"tunnel-broker/broker/storage"
	"tunnel-broker/broker/tracing"

	_ "tunnel-broker/broker/metrics" // Register Prometheus metrics

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Config struct {
	ListenAddr      string   `json:"listenAddr"`      // Public API (agent connections)
	AdminListenAddr string   `json:"adminListenAddr"` // Admin API (management)
	APIToken        string   `json:"apiToken"`
	CertFile        string   `json:"certFile"`
	KeyFile         string   `json:"keyFile"`
	AllowedOrigins  []string `json:"allowedOrigins,omitempty"` // For WebSocket CORS
}

var config Config
var tunnelStore storage.TunnelStore

// In-memory state
var (
	agents      []*handlers.Agent
	agentsMutex sync.RWMutex
)

// promptForInput prompts the user for input with a default value
func promptForInput(prompt string, defaultValue string) string {
	reader := bufio.NewReader(os.Stdin)
	if defaultValue != "" {
		fmt.Printf("%s [%s]: ", prompt, defaultValue)
	} else {
		fmt.Printf("%s: ", prompt)
	}

	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	if input == "" {
		return defaultValue
	}
	return input
}

// generateEd25519Certificate generates a self-signed Ed25519 certificate with SANs
func generateEd25519Certificate(certFile, keyFile string) error {
	log.Println("BRK: Generating Ed25519 certificate with SANs...")

	// Generate Ed25519 key pair
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("failed to generate Ed25519 key: %w", err)
	}

	// Create certificate template
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("failed to generate serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"TunnelFox"},
			CommonName:   "localhost",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour), // 1 year
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost", "*.localhost", "tunnel-fox-broker"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}

	// Create self-signed certificate
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, publicKey, privateKey)
	if err != nil {
		return fmt.Errorf("failed to create certificate: %w", err)
	}

	// Write certificate file
	certOut, err := os.Create(certFile)
	if err != nil {
		return fmt.Errorf("failed to create cert file: %w", err)
	}
	defer certOut.Close()

	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: certDER}); err != nil {
		return fmt.Errorf("failed to write cert file: %w", err)
	}

	// Write private key file
	keyOut, err := os.Create(keyFile)
	if err != nil {
		return fmt.Errorf("failed to create key file: %w", err)
	}
	defer keyOut.Close()

	privBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("failed to marshal private key: %w", err)
	}

	if err := pem.Encode(keyOut, &pem.Block{Type: "PRIVATE KEY", Bytes: privBytes}); err != nil {
		return fmt.Errorf("failed to write key file: %w", err)
	}

	log.Printf("BRK: ✓ Generated Ed25519 certificate: %s", certFile)
	log.Printf("BRK: ✓ Generated private key: %s", keyFile)
	log.Println("BRK: Certificate includes SANs: localhost, *.localhost, 127.0.0.1, ::1")

	return nil
}

// saveConfig saves the configuration to file
func saveConfig(filename string) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// --- Config Loading ---
func loadConfig(filename string) error {
	configDir := filepath.Dir(filename)
	configModified := false
	configExists := true

	// Try to load existing config
	data, err := os.ReadFile(filename)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// Check if config file exists
	if os.IsNotExist(err) {
		log.Printf("BRK: Config file not found: %s", filename)
		log.Println("BRK: Creating new configuration...")
		configExists = false
		configModified = true
	}

	// If config exists, parse it
	if configExists {
		if err := json.Unmarshal(data, &config); err != nil {
			return fmt.Errorf("failed to parse config file: %w", err)
		}
	}

	// Prompt for missing fields
	if config.ListenAddr == "" {
		// Check environment variable first
		if envAddr := os.Getenv("BROKER_LISTEN_ADDR"); envAddr != "" {
			config.ListenAddr = envAddr
			configModified = true
		} else {
			config.ListenAddr = promptForInput("Enter public API listen address (agent connections)", "0.0.0.0:8443")
			configModified = true
		}
	}

	if config.AdminListenAddr == "" {
		// Check environment variable first
		if envAddr := os.Getenv("BROKER_ADMIN_LISTEN_ADDR"); envAddr != "" {
			config.AdminListenAddr = envAddr
			configModified = true
		} else {
			config.AdminListenAddr = promptForInput("Enter admin API listen address (management)", "127.0.0.1:8444")
			configModified = true
		}
	}

	if config.APIToken == "" {
		// Check environment variable first (recommended for secrets)
		if envToken := os.Getenv("BROKER_API_TOKEN"); envToken != "" {
			config.APIToken = envToken
			log.Println("BRK: Using API token from BROKER_API_TOKEN environment variable")
			// Don't save env var to config file
		} else {
			config.APIToken = promptForInput("Enter API token", "my-secret-token")
			configModified = true
			log.Println("BRK: WARNING - Consider using BROKER_API_TOKEN environment variable instead")
		}
	}

	if config.CertFile == "" {
		config.CertFile = promptForInput("Enter certificate file path", "server.crt")
		configModified = true
	}

	if config.KeyFile == "" {
		config.KeyFile = promptForInput("Enter private key file path", "server.key")
		configModified = true
	}

	// Resolve relative paths relative to config file directory
	var certFilePath, keyFilePath string
	if !filepath.IsAbs(config.CertFile) {
		certFilePath = filepath.Join(configDir, config.CertFile)
	} else {
		certFilePath = config.CertFile
	}

	if !filepath.IsAbs(config.KeyFile) {
		keyFilePath = filepath.Join(configDir, config.KeyFile)
	} else {
		keyFilePath = config.KeyFile
	}

	// Check if cert and key files exist
	certExists := true
	keyExists := true

	if _, err := os.Stat(certFilePath); os.IsNotExist(err) {
		certExists = false
	}

	if _, err := os.Stat(keyFilePath); os.IsNotExist(err) {
		keyExists = false
	}

	// If either cert or key is missing, prompt to generate
	if !certExists || !keyExists {
		fmt.Println("BRK: Certificate or key file not found.")
		response := promptForInput("Generate new Ed25519 certificate? (yes/no)", "yes")

		if strings.ToLower(response) == "yes" || strings.ToLower(response) == "y" {
			if err := generateEd25519Certificate(certFilePath, keyFilePath); err != nil {
				return fmt.Errorf("failed to generate certificate: %w", err)
			}
		} else {
			return fmt.Errorf("certificate files required but not found")
		}
	}

	// Update config with resolved paths for validation
	config.CertFile = certFilePath
	config.KeyFile = keyFilePath

	// Validate that cert and key files can be loaded
	if _, err := os.ReadFile(config.CertFile); err != nil {
		return fmt.Errorf("cannot read certFile: %w", err)
	}

	if _, err := os.ReadFile(config.KeyFile); err != nil {
		return fmt.Errorf("cannot read keyFile: %w", err)
	}

	// Save config if it was modified
	if configModified {
		log.Printf("BRK: Saving configuration to %s", filename)
		if err := saveConfig(filename); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}
	}

	return nil
}

// --- Middleware ---
func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		if token != "Bearer "+config.APIToken {
			log.Printf("Unauthorized access attempt")
			if token == "" || token == "Bearer" || token == "Bearer " {
				log.Printf("No Authorization header provided or token is blank")
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sendShutdownCommand sends a shutdown request to a running broker
func sendShutdownCommand(configFile string) error {
	// Load config to get listen address and API token
	data, err := os.ReadFile(configFile)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	// Check if API token is set (try env var first)
	apiToken := os.Getenv("BROKER_API_TOKEN")
	if apiToken == "" {
		apiToken = cfg.APIToken
	}

	if apiToken == "" {
		return fmt.Errorf("no API token found in config or BROKER_API_TOKEN environment variable")
	}

	// Load the certificate to verify the server
	certPEM, err := os.ReadFile(cfg.CertFile)
	if err != nil {
		return fmt.Errorf("failed to read certificate file: %w", err)
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(certPEM) {
		return fmt.Errorf("failed to parse certificate")
	}

	// Create HTTP client with TLS config that verifies using our cert
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs: certPool,
			},
		},
		Timeout: 10 * time.Second,
	}

	// Build shutdown URL (use admin address if available, fallback to public)
	adminAddr := cfg.AdminListenAddr
	if adminAddr == "" {
		adminAddr = cfg.ListenAddr
	}
	url := fmt.Sprintf("https://%s/shutdown", adminAddr)
	log.Printf("BRK: Sending shutdown request to %s", url)

	// Create request
	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+apiToken)

	// Send request
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send shutdown request: %w (is the broker running?)", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("shutdown request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Read response
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	log.Printf("BRK: Response: %v", result)
	return nil
}

// --- Main ---
func main() {
	configFile := flag.String("config", "broker-config.json", "Path to configuration file")
	shutdownMode := flag.Bool("shutdown", false, "Send shutdown command to running broker instead of starting")
	flag.Parse()

	// If shutdown mode, send shutdown command and exit
	if *shutdownMode {
		if err := sendShutdownCommand(*configFile); err != nil {
			log.Fatalf("BRK: Shutdown failed: %v", err)
		}
		log.Println("BRK: Shutdown command sent successfully")
		return
	}

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Monitor for shutdown signal in separate goroutine
	go func() {
		<-sigChan
		log.Println("BRK: Shutting down...")
		os.Exit(0)
	}()

	// Load configuration
	if err := loadConfig(*configFile); err != nil {
		log.Fatalf("BRK: Failed to load config: %v", err)
	}

	// Initialize tracing
	shutdownTracing, err := tracing.InitTracing("tunnel-fox-broker")
	if err != nil {
		log.Printf("BRK: Warning - Failed to initialize tracing: %v", err)
	} else {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownTracing(ctx); err != nil {
				log.Printf("BRK: Error shutting down tracing: %v", err)
			}
		}()
	}

	// Initialize empty agent list - agents will register dynamically
	agents = make([]*handlers.Agent, 0)

	// Initialize tunnel store
	tunnelStore = storage.NewMemoryStore()

	// Initialize handlers
	agentHandler := handlers.NewAgentHandler(agents, &agentsMutex, config.AllowedOrigins)
	tunnelHandler := handlers.NewTunnelHandler(tunnelStore, agentHandler)
	healthHandler := handlers.NewHealthHandler(agents, &agentsMutex)
	configHandler := handlers.NewConfigHandler(config.CertFile)

	// Start TTL checker goroutine
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			expired := tunnelStore.GetExpired()
			for _, tunnel := range expired {
				// Send delete command to agent
				_, err := agentHandler.SendCommand(tunnel.AgentID, "tunnel.delete", map[string]interface{}{
					"tunnel_id": tunnel.ID,
				})
				if err != nil {
					log.Printf("Failed to send TTL delete command to agent %s: %v", tunnel.AgentID, err)
				}

				// Delete from store
				if err := tunnelStore.Delete(tunnel.ID); err != nil {
					log.Printf("Failed to delete expired tunnel %s: %v", tunnel.ID, err)
				} else {
					log.Printf("Deleted expired tunnel %s (age: %v, TTL: %ds)", tunnel.ID, time.Since(tunnel.CreatedAt), tunnel.TTL)
				}
			}
		}
	}()

	log.Println("BRK: Broker initialized, waiting for agent connections...")

	// Create shutdown channel
	shutdownChan := make(chan struct{})
	shutdownFunc := func() {
		close(shutdownChan)
	}

	// ===== PUBLIC API (Agent Connections) =====
	publicRouter := chi.NewRouter()

	publicRouter.Group(func(r chi.Router) {
		// Agent connection endpoint - protected by auth
		r.Use(authMiddleware)
		r.Get("/agents/connect", agentHandler.Connect)
	})

	log.Printf("BRK: Starting Public API (agent connections) on https://%s", config.ListenAddr)

	// Wrap public router with OpenTelemetry instrumentation
	publicHandler := otelhttp.NewHandler(publicRouter, "tunnel-fox-broker-public")

	// Create public HTTP server
	publicServer := &http.Server{
		Addr:    config.ListenAddr,
		Handler: publicHandler,
	}

	// Start public server in goroutine
	go func() {
		if err := publicServer.ListenAndServeTLS(config.CertFile, config.KeyFile); err != nil && err != http.ErrServerClosed {
			log.Fatalf("BRK: Public API error: %v", err)
		}
	}()

	// ===== ADMIN API (Management) =====
	adminRouter := chi.NewRouter()

	adminRouter.Group(func(r chi.Router) {
		// Public endpoints (no auth)
		r.Get("/health", healthHandler.Check)
		r.Get("/metrics", promhttp.Handler().ServeHTTP)
	})

	adminRouter.Group(func(r chi.Router) {
		// Protected management endpoints
		r.Use(authMiddleware)

		r.Get("/config/auto", configHandler.AutoConfig)

		r.Route("/agents", func(r chi.Router) {
			r.Get("/", agentHandler.List)
		})

		r.Route("/tunnels", func(r chi.Router) {
			r.Get("/", tunnelHandler.List)
			r.Post("/", tunnelHandler.Create)
			r.Get("/{id}", tunnelHandler.Get)
			r.Delete("/{id}", tunnelHandler.Delete)
		})

		// Shutdown endpoint
		shutdownHandler := handlers.NewShutdownHandler(agents, &agentsMutex, shutdownFunc)
		r.Post("/shutdown", shutdownHandler.Shutdown)
	})

	log.Printf("BRK: Starting Admin API (management) on https://%s", config.AdminListenAddr)

	// Wrap admin router with OpenTelemetry instrumentation
	adminHandler := otelhttp.NewHandler(adminRouter, "tunnel-fox-broker-admin")

	// Create admin HTTP server
	adminServer := &http.Server{
		Addr:    config.AdminListenAddr,
		Handler: adminHandler,
	}

	// Start admin server in goroutine
	go func() {
		if err := adminServer.ListenAndServeTLS(config.CertFile, config.KeyFile); err != nil && err != http.ErrServerClosed {
			log.Fatalf("BRK: Admin API error: %v", err)
		}
	}()

	// Wait for shutdown signal (either from API or OS)
	brokerSigChan := make(chan os.Signal, 1)
	signal.Notify(brokerSigChan, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-brokerSigChan:
		log.Printf("BRK: Received signal: %v", sig)
	case <-shutdownChan:
		log.Println("BRK: Shutdown requested via API")
	}

	// Graceful shutdown
	log.Println("BRK: Shutting down servers...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Shutdown both servers
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		if err := publicServer.Shutdown(ctx); err != nil {
			log.Printf("BRK: Error shutting down public API: %v", err)
		}
		log.Println("BRK: Public API stopped")
	}()

	go func() {
		defer wg.Done()
		if err := adminServer.Shutdown(ctx); err != nil {
			log.Printf("BRK: Error shutting down admin API: %v", err)
		}
		log.Println("BRK: Admin API stopped")
	}()

	wg.Wait()
	log.Println("BRK: All servers stopped")
}
