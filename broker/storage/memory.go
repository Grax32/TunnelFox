package storage

import (
	"fmt"
	"sync"
	"time"
)

// Tunnel represents a tunnel configuration
type Tunnel struct {
	ID         string    `json:"id"`
	AgentID    string    `json:"agent_id"`
	LocalPort  int       `json:"local_port"`
	RemoteHost string    `json:"remote_host"`
	RemotePort int       `json:"remote_port"`
	TTL        int       `json:"ttl"` // seconds
	CreatedAt  time.Time `json:"created_at"`
}

// TunnelStore defines the interface for tunnel storage operations
type TunnelStore interface {
	Create(tunnel *Tunnel) error
	Get(id string) (*Tunnel, error)
	List() []*Tunnel
	GetExpired() []*Tunnel
	Delete(id string) error
}

// MemoryStore implements TunnelStore using in-memory storage
type MemoryStore struct {
	tunnels map[string]*Tunnel
	mutex   sync.RWMutex
}

// NewMemoryStore creates a new in-memory tunnel store
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tunnels: make(map[string]*Tunnel),
	}
}

// Create adds a new tunnel to the store
func (s *MemoryStore) Create(tunnel *Tunnel) error {
	if tunnel == nil {
		return fmt.Errorf("tunnel cannot be nil")
	}
	if tunnel.ID == "" {
		return fmt.Errorf("tunnel ID cannot be empty")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	if _, exists := s.tunnels[tunnel.ID]; exists {
		return fmt.Errorf("tunnel with ID %s already exists", tunnel.ID)
	}

	s.tunnels[tunnel.ID] = tunnel
	return nil
}

// Get retrieves a tunnel by ID
func (s *MemoryStore) Get(id string) (*Tunnel, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	tunnel, exists := s.tunnels[id]
	if !exists {
		return nil, fmt.Errorf("tunnel not found")
	}

	return tunnel, nil
}

// List returns all tunnels
func (s *MemoryStore) List() []*Tunnel {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	list := make([]*Tunnel, 0, len(s.tunnels))
	for _, tunnel := range s.tunnels {
		list = append(list, tunnel)
	}

	return list
}

// GetExpired returns all tunnels that have exceeded their TTL
func (s *MemoryStore) GetExpired() []*Tunnel {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	expired := make([]*Tunnel, 0)
	now := time.Now()

	for _, tunnel := range s.tunnels {
		if tunnel.TTL > 0 {
			expiry := tunnel.CreatedAt.Add(time.Duration(tunnel.TTL) * time.Second)
			if now.After(expiry) {
				expired = append(expired, tunnel)
			}
		}
	}

	return expired
}

// Delete removes a tunnel by ID
func (s *MemoryStore) Delete(id string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if _, exists := s.tunnels[id]; !exists {
		return fmt.Errorf("tunnel not found")
	}

	delete(s.tunnels, id)
	return nil
}
