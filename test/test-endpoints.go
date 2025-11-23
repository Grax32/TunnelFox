package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	publicURL = "https://localhost:8443" // Public API (agent connections)
	adminURL  = "https://localhost:8444" // Admin API (management)
	token     = "my-secret-token"
)

// ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
)

var (
	passCount  = 0
	failCount  = 0
	totalCount = 0
)

type Tunnel struct {
	ID         string `json:"id"`
	AgentID    string `json:"agent_id"`
	LocalPort  int    `json:"local_port"`
	RemoteHost string `json:"remote_host"`
	RemotePort int    `json:"remote_port"`
	TTL        int    `json:"ttl"`
	CreatedAt  string `json:"created_at"`
}

type Agent struct {
	ID        string `json:"id"`
	Connected bool   `json:"connected"`
}

func main() {
	// Skip TLS verification for self-signed certificates
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	fmt.Println("\n=== Testing Tunnel Broker Endpoints ===")

	var body []byte

	// Test 1: GET /health
	fmt.Println("\n1. Testing GET /health (Admin API)")
	resp, _ := get(client, adminURL, "/health")
	if resp != nil && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusServiceUnavailable) {
		handleResult(true, "Health endpoint responded as expected")
	} else {
		handleResult(false, "Health endpoint did not respond as expected")
	}

	// Test 2: GET /agents
	fmt.Println("\n2. Testing GET /agents (Admin API)")
	resp, body = get(client, adminURL, "/agents")
	if resp != nil && resp.StatusCode == http.StatusOK {
		var agents []Agent
		if err := json.Unmarshal(body, &agents); err == nil {
			prettyPrint(agents)
			handleResult(true, "Successfully retrieved agents")
		} else {
			handleResult(false, "Failed to parse agents response")
		}
	} else {
		handleResult(false, "Failed to get agents")
	}

	// Test 3: POST /tunnels (Create tunnel)
	fmt.Println("\n3. Testing POST /tunnels (Create tunnel - Admin API)")
	createReq := map[string]any{
		"agent_id":    "agent-1",
		"local_port":  8080,
		"remote_host": "example.com",
		"remote_port": 443,
		"ttl":         3600,
	}
	resp, body = post(client, adminURL, "/tunnels", createReq)
	var tunnel Tunnel
	var tunnelID string
	if resp != nil && resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &tunnel); err == nil {
			prettyPrint(tunnel)
			tunnelID = tunnel.ID
			fmt.Printf("Created Tunnel ID: %s\n", tunnelID)
			handleResult(true, "Successfully created tunnel")
		} else {
			handleResult(false, "Failed to parse tunnel response")
		}
	} else {
		handleResult(false, "Failed to create tunnel")
	}

	// Test 4: GET /tunnels (List all tunnels)
	fmt.Println("\n4. Testing GET /tunnels (List all tunnels - Admin API)")
	resp, body = get(client, adminURL, "/tunnels")
	if resp != nil && resp.StatusCode == http.StatusOK {
		var tunnels []Tunnel
		if err := json.Unmarshal(body, &tunnels); err == nil {
			prettyPrint(tunnels)
			handleResult(true, "Successfully listed tunnels")
		} else {
			// Might be a single tunnel object
			var singleTunnel Tunnel
			if err := json.Unmarshal(body, &singleTunnel); err == nil {
				prettyPrint(singleTunnel)
				handleResult(true, "Successfully listed tunnels")
			} else {
				handleResult(false, "Failed to parse tunnels response")
			}
		}
	} else {
		handleResult(false, "Failed to list tunnels")
	}

	if tunnelID == "" {
		fmt.Println("\nTunnel ID not available, skipping subsequent tests.")
		handleResult(false, "Tunnel ID not available.  Skipping tunnel tests")
	}

	if tunnelID != "" {

		// Test 5: GET /tunnels/{id} (Get specific tunnel)
		fmt.Printf("\n5. Testing GET /tunnels/%s (Get specific tunnel - Admin API)\n", tunnelID)
		resp, body = get(client, adminURL, "/tunnels/"+tunnelID)
		if resp != nil && resp.StatusCode == http.StatusOK {
			var tunnel Tunnel
			if err := json.Unmarshal(body, &tunnel); err == nil {
				prettyPrint(tunnel)
				handleResult(true, "Successfully retrieved specific tunnel")
			} else {
				handleResult(false, "Failed to parse tunnel response")
			}
		} else {
			handleResult(false, "Failed to get specific tunnel")
		}

		// Test 6: GET /tunnels/nonexistent (Verify 404 for non-existent tunnel)
		fmt.Println("\n6. Testing GET /tunnels/nonexistent-id (Verify 404 - Admin API)")
		resp, _ = get(client, adminURL, "/tunnels/nonexistent-id")
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			handleResult(true, "Correctly returned 404 Not Found")
		} else {
			if resp != nil {
				handleResult(false, fmt.Sprintf("Expected 404, got %d", resp.StatusCode))
			} else {
				handleResult(false, "Request failed")
			}
		}

		// Test 7: DELETE /tunnels/{id} (Delete tunnel)
		fmt.Printf("\n7. Testing DELETE /tunnels/%s (Delete tunnel - Admin API)\n", tunnelID)
		resp, _ = delete(client, adminURL, "/tunnels/"+tunnelID)
		if resp != nil && resp.StatusCode == http.StatusNoContent {
			handleResult(true, "Successfully deleted tunnel")
		} else {
			handleResult(false, "Failed to delete tunnel")
		}

		// Test 8: Verify deletion - GET /tunnels
		fmt.Println("\n8. Testing GET /tunnels (Verify deletion - Admin API)")
		resp, body = get(client, adminURL, "/tunnels")
		if resp != nil && resp.StatusCode == http.StatusOK {
			trimmed := strings.TrimSpace(string(body))
			if trimmed == "null" || trimmed == "[]" {
				fmt.Println("Response: [] (empty)")
				handleResult(true, "Verified tunnel was deleted (list is empty)")
			} else {
				fmt.Printf("Response: '%s'\n", string(body))
				handleResult(false, "Tunnel list not empty after deletion")
			}
		} else {
			handleResult(false, "Failed to verify deletion")
		}
	}

	fmt.Println("\n=== Testing Complete ===")
	fmt.Printf("\n%sResults: %d total, %d passed, %d failed%s\n", colorCyan, totalCount, passCount, failCount, colorReset)
	if failCount > 0 {
		fmt.Printf("%s✗ Some tests failed%s\n", colorRed, colorReset)
	} else {
		fmt.Printf("%s✓ All tests passed%s\n", colorGreen, colorReset)
	}
}

func getMetrics(client *http.Client, baseURL string, endpoint string) (*http.Response, []byte) {
	req, err := http.NewRequest("GET", baseURL+endpoint, nil)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return nil, nil
	}
	// Metrics endpoint is public, no auth required

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return nil, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("Status: %d\n", resp.StatusCode)

	if resp.StatusCode >= 400 {
		fmt.Printf("Response: %s\n", string(body))
	}

	return resp, body
}

func get(client *http.Client, baseURL string, endpoint string) (*http.Response, []byte) {
	req, err := http.NewRequest("GET", baseURL+endpoint, nil)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return nil, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return nil, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("Status: %d\n", resp.StatusCode)

	if resp.StatusCode >= 400 {
		fmt.Printf("Response: %s\n", string(body))
	}

	return resp, body
}

func post(client *http.Client, baseURL string, endpoint string, data interface{}) (*http.Response, []byte) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		fmt.Printf("Error marshaling JSON: %v\n", err)
		return nil, nil
	}

	req, err := http.NewRequest("POST", baseURL+endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return nil, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return nil, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("Status: %d\n", resp.StatusCode)

	return resp, body
}

func delete(client *http.Client, baseURL string, endpoint string) (*http.Response, []byte) {
	req, err := http.NewRequest("DELETE", baseURL+endpoint, nil)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return nil, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return nil, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("Status: %d\n", resp.StatusCode)

	if resp.StatusCode == http.StatusNoContent {
		fmt.Println("Tunnel deleted successfully")
	}

	return resp, body
}

func prettyPrint(data interface{}) {
	output, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fmt.Printf("Response: %+v\n", data)
		return
	}
	fmt.Printf("Response: %s\n", string(output))
}

func handleResult(passed bool, message string) {
	totalCount++
	if passed {
		fmt.Printf("%s✓ %s%s\n", colorGreen, message, colorReset)
		passCount++
	} else {
		fmt.Printf("%s✗ %s%s\n", colorRed, message, colorReset)
		failCount++
	}
}
