package config

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"tunnel-broker/agent/models"
)

// fetchServerCert fetches the server certificate from the broker's auto-config endpoint
func fetchServerCert(brokerURL, apiToken, certPath string) error {
	// Construct auto-config URL from broker WebSocket URL
	// Convert wss://host:port/agents/connect to https://host:port/config/auto
	autoConfigURL := strings.Replace(brokerURL, "wss://", "https://", 1)
	autoConfigURL = strings.Replace(autoConfigURL, "ws://", "http://", 1)
	autoConfigURL = strings.TrimSuffix(autoConfigURL, "/agents/connect")
	autoConfigURL = autoConfigURL + "/models.Config/auto"

	fmt.Printf("AGT: Fetching server certificate from %s\n", autoConfigURL)
	fmt.Printf("AGT: Using available API token, but not verifying the SSL cert since we haven't acquired it yet.")

	// Create HTTP client with insecure TLS (since we don't have the cert yet)
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
	}

	// Create request with API token
	req, err := http.NewRequest("GET", autoConfigURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)

	// Make request
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch auto-models.Config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("auto-models.Config request failed with status: %d", resp.StatusCode)
	}

	// Parse response
	var autoConfig struct {
		ServerCert string `json:"serverCert"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&autoConfig); err != nil {
		return fmt.Errorf("failed to decode auto-models.Config response: %w", err)
	}

	// Write certificate to file
	if err := os.WriteFile(certPath, []byte(autoConfig.ServerCert), 0644); err != nil {
		return fmt.Errorf("failed to write certificate file: %w", err)
	}

	fmt.Printf("AGT: ✓ Server certificate saved to %s\n", certPath)
	return nil
}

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

// saveConfig saves the configuration to file
func saveConfig(cfg *models.Config, filename string) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal models.Config: %w", err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("failed to write models.Config file: %w", err)
	}

	return nil
}

// Load loads the configuration from file and returns it
func Load(filename string) (*models.Config, error) {
	cfg := &models.Config{}
	configDir := filepath.Dir(filename)
	configModified := false
	configExists := true

	// Try to load existing models.Config
	data, err := os.ReadFile(filename)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to read models.Config file: %w", err)
	}

	// Check if models.Config file exists
	if os.IsNotExist(err) {
		fmt.Printf("AGT: models.Config file not found: %s\n", filename)
		fmt.Println("AGT: Creating new configuration...")
		configExists = false
		configModified = true
	}

	// If models.Config exists, parse it
	if configExists {
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse models.Config file: %w", err)
		}
	}

	// Prompt for missing fields
	if cfg.BrokerURL == "" {
		if envURL := os.Getenv("AGENT_BROKER_URL"); envURL != "" {
			cfg.BrokerURL = envURL
			configModified = true
		} else {
			cfg.BrokerURL = promptForInput("Enter broker URL", "wss://localhost:8443/agents/connect")
			configModified = true
		}
	}

	if cfg.AgentID == "" {
		if envID := os.Getenv("AGENT_ID"); envID != "" {
			cfg.AgentID = envID
			configModified = true
		} else {
			cfg.AgentID = promptForInput("Enter agent ID", "agent-1")
			configModified = true
		}
	}

	if cfg.APIToken == "" {
		// Check environment variable first (recommended for secrets)
		if envToken := os.Getenv("AGENT_API_TOKEN"); envToken != "" {
			cfg.APIToken = envToken
			fmt.Println("AGT: Using API token from AGENT_API_TOKEN environment variable")
			// Don't save env var to models.Config file
		} else {
			cfg.APIToken = promptForInput("Enter API token", "my-secret-token")
			configModified = true
			fmt.Println("AGT: WARNING - Consider using AGENT_API_TOKEN environment variable instead")
		}
	}

	if cfg.ServerCertFile == "" {
		cfg.ServerCertFile = promptForInput("Enter server certificate file path", "../broker/server.crt")
		configModified = true
	}

	if len(cfg.AllowedTargets) == 0 {
		fmt.Println("AGT: No allowed targets configured. Using default: 127.0.0.1:*")
		cfg.AllowedTargets = []string{"127.0.0.1:*", "localhost:*"}
		configModified = true
	}

	if cfg.ReconnectDelay == 0 {
		cfg.ReconnectDelay = 5
		configModified = true
	}

	// Resolve relative path relative to models.Config file directory
	var serverCertPath string
	if !filepath.IsAbs(cfg.ServerCertFile) {
		serverCertPath = filepath.Join(configDir, cfg.ServerCertFile)
	} else {
		serverCertPath = cfg.ServerCertFile
	}

	// Check if server cert file exists
	if _, err := os.Stat(serverCertPath); os.IsNotExist(err) {
		// Certificate doesn't exist - try auto-models.Config
		fmt.Println("AGT: Server certificate not found")
		response := promptForInput("Fetch certificate from broker using auto-models.Config? (yes/no)", "yes")

		if strings.ToLower(response) == "yes" || strings.ToLower(response) == "y" {
			// Ensure directory exists
			certDir := filepath.Dir(serverCertPath)
			if err := os.MkdirAll(certDir, 0755); err != nil {
				return nil, fmt.Errorf("failed to create certificate directory: %w", err)
			}

			// Fetch certificate from broker
			if err := fetchServerCert(cfg.BrokerURL, cfg.APIToken, serverCertPath); err != nil {
				return nil, fmt.Errorf("failed to fetch server certificate: %w", err)
			}
		} else {
			return nil, fmt.Errorf("serverCertFile does not exist: %s\nRun broker first to generate certificates, or enable auto-models.Config", serverCertPath)
		}
	} else if err != nil {
		return nil, fmt.Errorf("cannot access serverCertFile: %w", err)
	}

	// Update models.Config with resolved path
	cfg.ServerCertFile = serverCertPath

	// Save models.Config if it was modified
	if configModified {
		fmt.Printf("AGT: Saving configuration to %s\n", filename)
		if err := saveConfig(cfg, filename); err != nil {
			return nil, fmt.Errorf("failed to save models.Config: %w", err)
		}
	}

	return cfg, nil
}

// IsTargetAllowed checks if the remote target is in the allowed targets list
func IsTargetAllowed(cfg *models.Config, host string, port int) bool {
	if len(cfg.AllowedTargets) == 0 {
		return false // Deny by default if no targets configured
	}

	target := fmt.Sprintf("%s:%d", host, port)
	for _, allowed := range cfg.AllowedTargets {
		// Check for exact match
		if allowed == target {
			return true
		}
		// Check for wildcard port (e.g., "127.0.0.1:*")
		if strings.HasSuffix(allowed, ":*") {
			allowedHost := strings.TrimSuffix(allowed, ":*")
			if allowedHost == host {
				return true
			}
		}
		// Check for port range (e.g., "example.com:5000-6000")
		if strings.Contains(allowed, "-") {
			parts := strings.Split(allowed, ":")
			if len(parts) == 2 && parts[0] == host {
				rangeParts := strings.Split(parts[1], "-")
				if len(rangeParts) == 2 {
					var start, end int
					fmt.Sscanf(rangeParts[0], "%d", &start)
					fmt.Sscanf(rangeParts[1], "%d", &end)
					if port >= start && port <= end {
						return true
					}
				}
			}
		}
	}
	return false
}
