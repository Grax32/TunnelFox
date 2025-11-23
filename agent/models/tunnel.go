package models

import (
	"context"
	"net"
)

// ActiveTunnel represents a running tunnel
type ActiveTunnel struct {
	Listener   net.Listener
	Cancel     context.CancelFunc
	LocalPort  int
	RemoteHost string
	RemotePort int
}
