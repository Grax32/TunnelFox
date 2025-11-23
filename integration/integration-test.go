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
	"strings"
	"testing"
	"time"
)

// BrokerConfig holds the broker configuration for testing
type BrokerConfig struct {
	ListenAddr      string `json:"listenAddr"`      // Public API (agent connections)
	AdminListenAddr string `json:"adminListenAddr"` // Admin API (management)
	APIToken        string `json:"apiToken"`
}

// TestEnvironment holds all test resources
type TestEnvironment struct {
	Config       BrokerConfig
	EchoListener net.Listener
	HTTPClient   *http.Client
}

// Setup creates HTTP client and starts echo server
func Setup(t *testing.T) *TestEnvironment {
	env := &TestEnvironment{}

	// Load configuration
	env.loadConfig(t)

	// Create HTTP client
	env.HTTPClient = &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
	}

	// Start echo server
	env.startEchoServer(t)

	return env
}

// Teardown cleans up resources
func (env *TestEnvironment) Teardown() {
	log.Println("Cleaning up test resources...")

	// Stop echo server
	if env.EchoListener != nil {
		env.EchoListener.Close()
	}
}

// loadConfig loads the broker configuration
func (env *TestEnvironment) loadConfig(t *testing.T) {
	_, filename, _, _ := runtime.Caller(0)
	scriptDir := filepath.Dir(filename)
	configPath := filepath.Join(scriptDir, "test-broker-config.json")

	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read broker config: %v", err)
	}

	if err := json.Unmarshal(configData, &env.Config); err != nil {
		t.Fatalf("Failed to parse broker config: %v", err)
	}
}

// startEchoServer starts a simple TCP echo server for testing
func (env *TestEnvironment) startEchoServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:59999")
	if err != nil {
		t.Fatalf("Failed to start echo server: %v", err)
	}

	env.EchoListener = listener

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // Listener closed
			}
			go func(c net.Conn) {
				defer c.Close()
				io.Copy(c, c) // Echo everything back
			}(conn)
		}
	}()

	log.Println("✓ Echo server started on :59999")
}

// CreateTunnel creates a tunnel via the REST API
func (env *TestEnvironment) CreateTunnel(t *testing.T, agentID string, localPort, remotePort int, remoteHost string) string {
	createTunnelReq := map[string]any{
		"agent_id":    agentID,
		"local_port":  localPort,
		"remote_host": remoteHost,
		"remote_port": remotePort,
		"ttl":         3600,
	}

	reqBody, _ := json.Marshal(createTunnelReq)
	// Use admin API for tunnel management
	adminAddr := env.Config.AdminListenAddr
	if adminAddr == "" {
		adminAddr = env.Config.ListenAddr // Fallback for backward compatibility
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("https://%s/tunnels", adminAddr), bytes.NewBuffer(reqBody))
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", env.Config.APIToken))
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.HTTPClient.Do(req)
	if err != nil {
		t.Fatalf("Failed to create tunnel: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("Failed to create tunnel: %s - %s", resp.Status, string(body))
	}

	var tunnel struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&tunnel)
	log.Printf("✓ Tunnel created: %s", tunnel.ID)

	return tunnel.ID
}

// DeleteTunnel deletes a tunnel via the REST API
func (env *TestEnvironment) DeleteTunnel(t *testing.T, tunnelID string) {
	// Use admin API for tunnel management
	adminAddr := env.Config.AdminListenAddr
	if adminAddr == "" {
		adminAddr = env.Config.ListenAddr // Fallback for backward compatibility
	}
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("https://%s/tunnels/%s", adminAddr, tunnelID), nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", env.Config.APIToken))

	resp, err := env.HTTPClient.Do(req)
	if err != nil {
		t.Fatalf("Failed to delete tunnel: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("Failed to delete tunnel: %s - %s", resp.Status, string(body))
	}

	log.Println("✓ Tunnel deleted successfully")
}

// TestTunnelData tests sending data through a tunnel
func (env *TestEnvironment) TestTunnelData(t *testing.T, localPort int) {
	log.Println("Testing tunnel by sending data...")

	testConn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", localPort))
	if err != nil {
		t.Fatalf("Failed to connect to tunnel local port: %v", err)
	}
	defer testConn.Close()

	// Send test message
	testMsg := "Hello through tunnel!\n"
	if _, err := testConn.Write([]byte(testMsg)); err != nil {
		t.Fatalf("Failed to write to tunnel: %v", err)
	}

	// Read echoed response
	buf := make([]byte, len(testMsg))
	n, err := testConn.Read(buf)
	if err != nil {
		t.Fatalf("Failed to read from tunnel: %v", err)
	}

	received := string(buf[:n])
	if received != testMsg {
		t.Fatalf("Expected %q, got %q", testMsg, received)
	}

	log.Printf("✓ Tunnel working! Sent and received: %q", received)
}

// testMetricsEndpoint tests the metrics endpoint
func testMetricsEndpoint(t *testing.T, env *TestEnvironment) {
	adminAddr := env.Config.AdminListenAddr
	if adminAddr == "" {
		adminAddr = env.Config.ListenAddr
	}
	metricsURL := fmt.Sprintf("https://%s/metrics", adminAddr)
	resp, err := env.HTTPClient.Get(metricsURL)
	if err != nil {
		t.Fatalf("Failed to get metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("Metrics endpoint failed: %s - %s", resp.Status, string(body))
	}
	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)
	log.Println(bodyStr)
	expectedMetrics := []string{
		"tunnelfox_active_agents",
		"tunnelfox_active_tunnels",
		"tunnelfox_commands_issued_total",
	}
	missing := []string{}
	found := []string{}
	for _, metric := range expectedMetrics {
		if strings.Contains(bodyStr, metric) {
			found = append(found, metric)
		} else {
			missing = append(missing, metric)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("Metrics endpoint missing expected metrics: %v (found: %v)", missing, found)
	}
	log.Printf("✓ Metrics endpoint working. Found metrics: %v", found)
}

// TestEndToEndTunnel tests the complete tunnel flow
func TestEndToEndTunnel(t *testing.T) {
	// Setup: create HTTP client and start echo server
	log.Println("Assuming broker and agent are already running...")
	env := Setup(t)
	defer env.Teardown()

	// Test: Create tunnel
	tunnelID := env.CreateTunnel(t, "test-agent-1", 58888, 59999, "127.0.0.1")

	// Give the agent time to set up the tunnel
	time.Sleep(2 * time.Second)

	// Test: Send data through tunnel
	env.TestTunnelData(t, 58888)

	// Test: Delete tunnel
	env.DeleteTunnel(t, tunnelID)

	// Test: Metrics endpoint (Admin API)
	testMetricsEndpoint(t, env)

	fmt.Println("\n=== Integration Test Passed ===")
}

func main() {
	// Run the test using the testing package
	testing.Main(func(pat, str string) (bool, error) { return true, nil },
		[]testing.InternalTest{{Name: "TestEndToEndTunnel", F: TestEndToEndTunnel}},
		nil,
		nil,
	)
}
