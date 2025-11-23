package main

import (
	"flag"
	"fmt"
	"log"
	"time"
)

func main() {
	// Parse flags
	mode := flag.String("mode", "direct", "Benchmark mode: 'direct' or 'tunnel'")
	serverMode := flag.Bool("server", false, "Run in server mode")
	jsonOutput := flag.Bool("json", false, "Include raw JSON output")
	flag.Parse()

	// Server mode
	if *serverMode {
		log.Println("Starting server on :9000...")
		runServer(":9000")
		return
	}

	// Start server in background
	log.Println("Starting test server on :9000...")
	serverReady := make(chan error, 1)
	go func() {
		if err := runServerWithError(":9000"); err != nil {
			serverReady <- err
		} else {
			close(serverReady)
		}
	}()

	// Wait for server to start or fail
	select {
	case err := <-serverReady:
		if err != nil {
			log.Fatalf("Server failed to start: %v", err)
		}
	case <-time.After(2 * time.Second):
		log.Println("✓ Server started")
	}

	// Direct mode - no tunnel
	if *mode == "direct" {
		log.Println("Running benchmarks in DIRECT mode (no tunnel)...")
		runController("127.0.0.1:9000", *jsonOutput)
		return
	}

	// Tunnel mode - route through broker/agent
	if *mode == "tunnel" {
		log.Println("Setting up tunnel infrastructure...")
		env, err := Setup()
		if err != nil {
			log.Fatalf("Setup failed: %v", err)
		}
		defer env.Teardown()

		serverAddr := fmt.Sprintf("127.0.0.1:%d", env.TunnelPort)
		log.Printf("Running benchmarks in TUNNEL mode (via %s -> 127.0.0.1:9000)...", serverAddr)
		runController(serverAddr, *jsonOutput)
		return
	}

	log.Fatalf("Unknown mode: %s (use 'direct' or 'tunnel')", *mode)
}
