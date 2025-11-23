package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tunnel-broker/agent/config"
	"tunnel-broker/agent/connection"
	"tunnel-broker/agent/logger"
	"tunnel-broker/agent/models"
	"tunnel-broker/agent/rpc"
	"tunnel-broker/agent/tracing"
	"tunnel-broker/agent/tunnel"
)

var cfg *models.Config
var tunnelMgr *tunnel.Manager
var rpcHandler *rpc.Handler
var connMgr *connection.Manager

func main() {
	configFile := flag.String("config", "agent-config.json", "Path to configuration file")
	flag.Parse()

	// Load configuration
	var err error
	cfg, err = config.Load(*configFile)
	if err != nil {
		logger.Log.Error("Failed to load config", "error", err)
		os.Exit(1)
	}

	// Initialize tunnel manager
	tunnelMgr = tunnel.NewManager()

	// Initialize connection manager
	connMgr = connection.NewManager(cfg)

	// Initialize RPC handler
	rpcHandler = rpc.NewHandler(cfg, tunnelMgr)

	// Setup shutdown channel
	shutdownChan := make(chan struct{})
	rpcHandler.SetShutdownFunc(func() {
		close(shutdownChan)
	})

	// Initialize tracing
	shutdownTracing, err := tracing.InitTracing(fmt.Sprintf("tunnel-fox-agent-%s", cfg.AgentID))
	if err != nil {
		logger.Log.Warn("Failed to initialize tracing", "error", err)
	} else {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownTracing(ctx); err != nil {
				logger.Log.Error("Error shutting down tracing", "error", err)
			}
		}()
	}

	logger.Log.Info("Starting Tunnel Fox Agent", "agent_id", cfg.AgentID)
	logger.Log.Info("Connecting to broker", "broker", cfg.BrokerURL)

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Monitor for shutdown signal in separate goroutine
	go func() {
		select {
		case <-sigChan:
			logger.Log.Info("Shutting down", "reason", "signal")
		case <-shutdownChan:
			logger.Log.Info("Shutting down", "reason", "broker_command")
		}
		os.Exit(0)
	}()

	// Connection loop with auto-reconnect
	for {
		conn, err := connMgr.Connect()
		if err != nil {
			logger.Log.Error("Connection failed", "error", err)
			logger.Log.Info("Retrying connection", "delay_seconds", cfg.ReconnectDelay)
			time.Sleep(time.Duration(cfg.ReconnectDelay) * time.Second)
			continue
		}

		logger.Log.Info("Connected to broker")

		// Create yamux session
		session, err := connMgr.CreateSession(conn)
		if err != nil {
			logger.Log.Error("Failed to create yamux session", "error", err)
			conn.Close()
			time.Sleep(time.Duration(cfg.ReconnectDelay) * time.Second)
			continue
		}

		logger.Log.Info("Yamux session established")

		// Open control stream (stream 0)
		controlStream, err := connMgr.OpenControlStream(session)
		if err != nil {
			logger.Log.Error("Failed to open control stream", "error", err)
			session.Close()
			conn.Close()
			time.Sleep(time.Duration(cfg.ReconnectDelay) * time.Second)
			continue
		}

		logger.Log.Info("Control stream established")

		// Handle messages
		rpcHandler.HandleMessages(controlStream, session)

		// Connection closed, clean up
		controlStream.Close()
		session.Close()
		conn.Close()

		// Check if we're shutting down
		select {
		case <-sigChan:
			logger.Log.Info("Shutting down")
			return
		default:
			logger.Log.Warn("Connection lost, reconnecting")
			time.Sleep(time.Duration(cfg.ReconnectDelay) * time.Second)
		}
	}
}
