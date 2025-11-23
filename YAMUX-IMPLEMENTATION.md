<!-- markdownlint-disable -->

# Yamux Multiplexing Implementation

## Overview

Implemented yamux stream multiplexing over the WebSocket connection between broker and agent. This provides:

1. **Control Channel** (Stream 0): For JSON-RPC 2.0 commands (tunnel.create, tunnel.delete, ping)
2. **Tunnel Streams**: Additional streams can be opened for actual TCP tunnel data

## Architecture

```
┌──────────────┐                    ┌──────────────┐
│    Broker    │                    │    Agent     │
│              │                    │              │
│  REST API    │                    │  Tunnels     │
│     ↓        │                    │     ↑        │
│  handlers/   │◄──WebSocket/TLS──►│  websocket   │
│  tunnel.go   │                    │  adapter     │
│     ↓        │                    │     ↑        │
│  handlers/   │◄─────Yamux────────►│  yamux       │
│  agent.go    │                    │  session     │
│     ↓        │                    │     ↑        │
│  Control     │◄───Stream 0───────►│  Control     │
│  Stream      │   (JSON-RPC)       │  Stream      │
│              │                    │              │
│  (Future)    │◄───Stream N───────►│  TCP Tunnel  │
│  TCP Proxy   │   (TCP data)       │  Forwarder   │
└──────────────┘                    └──────────────┘
```

## Key Components

### Broker Side (`broker/handlers/agent.go`)

- **Agent struct**: Added `Session *yamux.Session` and `control *yamux.Stream` fields
- **websocketAdapter**: Wraps `websocket.Conn` as `io.ReadWriteCloser` for yamux
  - Read: Uses `conn.NextReader()` for binary messages
  - Write: Uses `conn.NextWriter()` for binary messages
- **Connect handler**: 
  - Creates yamux server session over WebSocket
  - Accepts control stream (stream 0)
  - Uses JSON encoder/decoder on control stream for JSON-RPC
- **SendCommand**: Uses control stream instead of WebSocket for commands

### Agent Side (`agent/tunnel-fox-agent.go`)

- **websocketAdapter**: Same implementation as broker
- **Connection flow**:
  - Establishes WebSocket connection
  - Creates yamux client session
  - Opens control stream (stream 0)
  - Uses JSON encoder/decoder for JSON-RPC messages
  - Handles ping/tunnel.create/tunnel.delete on control stream
- **Cleanup**: Properly closes control stream, session, and WebSocket on disconnect

## Benefits

1. **Multiplexing**: Single WebSocket connection can carry control commands + multiple TCP tunnels
2. **Flow Control**: Yamux provides per-stream flow control
3. **Clean Separation**: Control plane (JSON-RPC) separate from data plane (TCP tunnels)
4. **Scalability**: Can create many concurrent tunnels without opening new WebSocket connections
5. **Reliability**: Yamux handles stream management, backpressure, and error isolation

## Next Steps

To implement actual TCP tunnel forwarding:

1. When `tunnel.create` is received on agent:
   - Open a new yamux stream (e.g., stream 1, 2, 3...)
   - Create TCP listener on `LocalPort`
   - When TCP connection arrives, dial `RemoteHost:RemotePort`
   - Bidirectional copy between yamux stream and TCP connection

2. On broker side:
   - Accept new yamux streams from agent
   - Connect incoming HTTP/TCP client requests to these streams
   - Bidirectional proxy between client and yamux stream

## Configuration

No configuration changes needed. The yamux multiplexing is transparent to users and happens automatically when the WebSocket connection is established.

## Dependencies

- `github.com/hashicorp/yamux v0.1.2` - Stream multiplexing
- `github.com/gorilla/websocket v1.5.3` - WebSocket transport
