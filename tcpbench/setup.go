package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

// BrokerConfig holds the broker configuration
type BrokerConfig struct {
	ListenAddr string `json:"listenAddr"`
	APIToken   string `json:"apiToken"`
}

// BenchEnvironment holds all benchmark resources
type BenchEnvironment struct {
	Config     BrokerConfig
	HTTPClient *http.Client
	TunnelPort int
}

// Setup loads config and creates HTTP client
func Setup() (*BenchEnvironment, error) {
	env := &BenchEnvironment{}

	// Load configuration
	if err := env.loadConfig(); err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// Create HTTP client
	env.HTTPClient = &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
	}

	// Create tunnel to server port (9000)
	tunnelPort, err := env.createTunnel("127.0.0.1", 9000)
	if err != nil {
		return nil, fmt.Errorf("failed to create tunnel: %w", err)
	}
	env.TunnelPort = tunnelPort

	log.Printf("✓ Tunnel created: localhost:%d -> 127.0.0.1:9000", tunnelPort)

	return env, nil
}

// Teardown cleans up resources
func (env *BenchEnvironment) Teardown() {
	log.Println("Cleanup complete")
}

// loadConfig loads the broker configuration
func (env *BenchEnvironment) loadConfig() error {
	_, filename, _, _ := runtime.Caller(0)
	scriptDir := filepath.Dir(filename)
	configPath := filepath.Join(scriptDir, "bench-broker-config.json")

	configData, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read broker config: %w", err)
	}

	if err := json.Unmarshal(configData, &env.Config); err != nil {
		return fmt.Errorf("failed to parse broker config: %w", err)
	}

	return nil
}

// createTunnel creates a tunnel to the target host:port and returns the local port
func (env *BenchEnvironment) createTunnel(targetHost string, targetPort int) (int, error) {
	// Find a free local port
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("failed to find free port: %w", err)
	}
	localPort := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	apiURL := fmt.Sprintf("https://%s/tunnels", env.Config.ListenAddr)

	payload := map[string]interface{}{
		"agent_id":    "bench-agent-1",
		"local_port":  localPort,
		"remote_host": targetHost,
		"remote_port": targetPort,
		"ttl":         3600,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal tunnel request: %w", err)
	}

	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return 0, fmt.Errorf("failed to create tunnel request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", env.Config.APIToken))

	resp, err := env.HTTPClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to send tunnel request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("tunnel creation failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("failed to decode tunnel response: %w", err)
	}

	// Return the local port we requested
	return localPort, nil
}
