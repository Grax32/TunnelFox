package tunnel

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"

	"tunnel-broker/agent/models"
)

// Manager handles tunnel creation, deletion, and lifecycle
type Manager struct {
	activeTunnels map[string]*models.ActiveTunnel
	mutex         sync.RWMutex
}

// NewManager creates a new tunnel manager
func NewManager() *Manager {
	return &Manager{
		activeTunnels: make(map[string]*models.ActiveTunnel),
	}
}

// Create creates a local TCP listener and forwards connections to remote target
func (m *Manager) Create(tunnelID string, localPort int, remoteHost string, remotePort int) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	// Check if tunnel already exists
	if _, exists := m.activeTunnels[tunnelID]; exists {
		return fmt.Errorf("tunnel %s already exists", tunnelID)
	}

	// Create TCP listener on local port
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", localPort))
	if err != nil {
		return fmt.Errorf("failed to listen on port %d: %w", localPort, err)
	}

	// Create context for cancellation
	ctx, cancel := context.WithCancel(context.Background())

	// Store tunnel info
	m.activeTunnels[tunnelID] = &models.ActiveTunnel{
		Listener:   listener,
		Cancel:     cancel,
		LocalPort:  localPort,
		RemoteHost: remoteHost,
		RemotePort: remotePort,
	}

	// Start accepting connections in background
	go func() {
		defer listener.Close()
		log.Printf("AGT: Tunnel %s listening on 127.0.0.1:%d", tunnelID, localPort)

		for {
			select {
			case <-ctx.Done():
				log.Printf("AGT: Tunnel %s stopped", tunnelID)
				return
			default:
				// Set accept deadline to check context periodically
				listener.(*net.TCPListener).SetDeadline(time.Now().Add(1 * time.Second))

				conn, err := listener.Accept()
				if err != nil {
					// Check if it's a timeout (expected) or context done
					if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
						continue // Normal timeout, check context again
					}
					if ctx.Err() != nil {
						return // Context cancelled
					}
					log.Printf("AGT: Error accepting connection on tunnel %s: %v", tunnelID, err)
					continue
				}

				// Handle connection in separate goroutine
				go m.handleConnection(ctx, tunnelID, conn, remoteHost, remotePort)
			}
		}
	}()

	return nil
}

// handleConnection forwards a single connection through the tunnel
func (m *Manager) handleConnection(ctx context.Context, tunnelID string, localConn net.Conn, remoteHost string, remotePort int) {
	defer localConn.Close()

	// Connect to remote target
	dialer := net.Dialer{Timeout: 10 * time.Second}
	remoteConn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", remoteHost, remotePort))
	if err != nil {
		log.Printf("AGT: Tunnel %s failed to connect to %s:%d: %v", tunnelID, remoteHost, remotePort, err)
		return
	}
	defer remoteConn.Close()

	log.Printf("AGT: Tunnel %s forwarding connection to %s:%d", tunnelID, remoteHost, remotePort)

	// Bidirectional copy
	done := make(chan error, 2)

	go func() {
		_, err := io.Copy(remoteConn, localConn)
		done <- err
	}()

	go func() {
		_, err := io.Copy(localConn, remoteConn)
		done <- err
	}()

	// Wait for either direction to finish or context cancellation
	select {
	case <-ctx.Done():
		log.Printf("AGT: Tunnel %s connection cancelled", tunnelID)
	case err := <-done:
		if err != nil && err != io.EOF {
			log.Printf("AGT: Tunnel %s connection error: %v", tunnelID, err)
		}
	}
}

// Delete stops and removes a tunnel
func (m *Manager) Delete(tunnelID string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	tunnel, exists := m.activeTunnels[tunnelID]
	if !exists {
		return fmt.Errorf("tunnel %s not found", tunnelID)
	}

	// Cancel context to stop accepting new connections
	tunnel.Cancel()

	// Close listener
	if err := tunnel.Listener.Close(); err != nil {
		log.Printf("AGT: Warning - error closing tunnel %s listener: %v", tunnelID, err)
	}

	// Remove from active tunnels
	delete(m.activeTunnels, tunnelID)

	return nil
}
