package connection

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"tunnel-broker/agent/models"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

// Manager handles broker connections and yamux sessions
type Manager struct {
	cfg *models.Config
}

// NewManager creates a new connection manager
func NewManager(cfg *models.Config) *Manager {
	return &Manager{cfg: cfg}
}

// Connect establishes a WebSocket connection to the broker
func (m *Manager) Connect() (*websocket.Conn, error) {
	// Load server certificate
	certPEM, err := os.ReadFile(m.cfg.ServerCertFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read server certificate: %w", err)
	}

	// Create certificate pool and add server cert
	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(certPEM) {
		return nil, fmt.Errorf("failed to parse server certificate")
	}

	dialer := websocket.Dialer{
		TLSClientConfig: &tls.Config{
			RootCAs: certPool,
		},
	}

	header := http.Header{}
	header.Set("Authorization", "Bearer "+m.cfg.APIToken)
	header.Set("Agent-ID", m.cfg.AgentID)

	conn, _, err := dialer.Dial(m.cfg.BrokerURL, header)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to broker: %w", err)
	}

	return conn, nil
}

// CreateSession creates a yamux session from a WebSocket connection
func (m *Manager) CreateSession(conn *websocket.Conn) (*yamux.Session, error) {
	// Wrap WebSocket in adapter for yamux
	wsAdapter := &websocketAdapter{conn: conn}

	// Create yamux session (client side)
	yamuxConfig := yamux.DefaultConfig()
	yamuxConfig.LogOutput = io.Discard // Suppress yamux debug logs
	session, err := yamux.Client(wsAdapter, yamuxConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create yamux session: %w", err)
	}

	return session, nil
}

// OpenControlStream opens the control stream (stream 0) from the session
func (m *Manager) OpenControlStream(session *yamux.Session) (*yamux.Stream, error) {
	controlStream, err := session.OpenStream()
	if err != nil {
		return nil, fmt.Errorf("failed to open control stream: %w", err)
	}
	return controlStream, nil
}

// StartPingLoop sends periodic ping messages on the control stream
func (m *Manager) StartPingLoop(controlStream *yamux.Stream, done <-chan struct{}) chan struct{} {
	stopPing := make(chan struct{})

	go func() {
		var requestID int64
		encoder := json.NewEncoder(controlStream)

		// Send initial ping immediately
		requestID++
		ping := models.JSONRPCRequest{
			JSONRPC: "2.0",
			Method:  "ping",
			ID:      requestID,
		}
		if err := encoder.Encode(ping); err != nil {
			log.Printf("AGT: Error sending initial ping: %v", err)
			return
		}
		log.Println("AGT: → Sent initial ping to broker")

		// Continue with periodic pings
		pingTicker := time.NewTicker(1 * time.Minute)
		defer pingTicker.Stop()

		for {
			select {
			case <-pingTicker.C:
				requestID++
				ping := models.JSONRPCRequest{
					JSONRPC: "2.0",
					Method:  "ping",
					ID:      requestID,
				}
				if err := encoder.Encode(ping); err != nil {
					log.Printf("AGT: Error sending ping: %v", err)
					return
				}
				log.Println("AGT: → Sent ping to broker")
			case <-stopPing:
				return
			case <-done:
				return
			}
		}
	}()

	return stopPing
}

// websocketAdapter adapts websocket.Conn to io.ReadWriteCloser for yamux
type websocketAdapter struct {
	conn *websocket.Conn
}

func (w *websocketAdapter) Read(p []byte) (n int, err error) {
	msgType, reader, err := w.conn.NextReader()
	if err != nil {
		return 0, err
	}
	if msgType != websocket.BinaryMessage {
		return 0, fmt.Errorf("expected binary message, got %d", msgType)
	}
	return reader.Read(p)
}

func (w *websocketAdapter) Write(p []byte) (n int, err error) {
	writer, err := w.conn.NextWriter(websocket.BinaryMessage)
	if err != nil {
		return 0, err
	}
	n, err = writer.Write(p)
	if err != nil {
		return n, err
	}
	return n, writer.Close()
}

func (w *websocketAdapter) Close() error {
	return w.conn.Close()
}
