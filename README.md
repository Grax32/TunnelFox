# Tunnel Fox

A high-performance, secure tunneling system that enables remote access to services behind firewalls and NATs without requiring port forwarding or VPN configuration.

## Executive Summary

Tunnel Fox is a production-ready tunneling broker that provides secure, multiplexed connections between agents (running behind firewalls) and clients (accessing services). Built with Go and leveraging the Yamux multiplexing protocol, it delivers enterprise-grade features including:

- **Zero Configuration Remote Access**: Agents connect outbound to the broker, eliminating the need for inbound firewall rules or port forwarding
- **Secure by Default**: TLS encryption with Ed25519 certificates, mutual authentication, and certificate validation
- **High Performance**: Yamux stream multiplexing enables thousands of concurrent tunnels over a single connection
- **Graceful Operations**: Health checks, metrics collection, distributed tracing (OpenTelemetry), and coordinated shutdown
- **Container Ready**: Docker and docker-compose support with production-grade configurations
- **Observable**: Comprehensive logging, Prometheus metrics, and OpenTelemetry tracing integration

### Architecture

```
┌─────────────────┐
│   HTTP Client   │
└────────┬────────┘
         │ HTTPS (Admin API)
         ▼
┌─────────────────────────────────┐
│      Tunnel Broker              │
│  Public API:  0.0.0.0:8443      │ ← Agent Connections
│  Admin API:   0.0.0.0:8444      │ ← Management/Tunnels
└────────┬────────────────────────┘
         │ WSS + Yamux (Public API)
         ▼
┌─────────────────┐
│  Tunnel Agent   │ ← Behind Firewall
│  (agent-1)      │
└────────┬────────┘
         │ TCP
         ▼
┌─────────────────┐
│  Target Service │
│  (localhost:X)  │
└─────────────────┘
```

**Key Components:**

1. **Broker**: Central HTTPS server with two APIs:
   - **Public API (8443)**: Agent WebSocket connections only
   - **Admin API (8444)**: Management, health, metrics, tunnel operations
2. **Agent**: Lightweight daemon that connects to the broker and proxies traffic to local services
3. **Client**: Any HTTP client that sends tunnel requests to the broker

**Flow:**
1. Agent establishes persistent WebSocket connection to broker (outbound, through firewall)
2. Yamux multiplexes this single connection into multiple streams
3. Client sends tunnel request to broker with agent ID and target
4. Broker opens command stream to agent over existing Yamux session
5. Agent proxies traffic between Yamux stream and local target service

## Getting Started

### Prerequisites

- Go 1.23 or later (for local development)
- Docker and docker-compose (for containerized deployment)
- PowerShell (for Makefile commands on Windows)

### Quick Start with Docker

The fastest way to get started is using Docker Compose:

```bash
# Start broker and agent
docker compose up -d

# View logs
docker compose logs -f

# Stop services
docker compose down
```

The broker APIs will be available at:
- **Public API** (agent connections): `https://localhost:8443`
- **Admin API** (management): `https://localhost:8444`

### Quick Start with Local Binaries

```bash
# Build binaries
make build

# Generate TLS certificates (first time only)
# The broker will generate self-signed certificates automatically on first run

# Start broker (in one terminal)
.\bin\tunnel-fox-broker.exe -config broker\broker-config.json

# Start agent (in another terminal)
.\bin\tunnel-fox-agent.exe -config agent\agent-config.json
```

## Usage

### Creating a Tunnel

To access a service running on an agent's network:

```bash
# Example: Access a web server on agent-1 at localhost:8080
# Note: Tunnel management uses the Admin API (port 8444)
curl -k https://localhost:8444/tunnels \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer my-secret-token" \
  -d '{
    "agent_id": "agent-1",
    "target_host": "localhost",
    "target_port": 8080
  }'
```

The response includes a `tunnel_id` and WebSocket URL to connect to the tunnel.

### Health Check

```bash
# Health check is available on the Admin API
curl -k https://localhost:8444/health
```

Returns broker status, uptime, and connected agent count.

### Graceful Shutdown

Shutdown the broker and all connected agents gracefully:

```bash
# Using the broker's shutdown API
.\bin\tunnel-fox-broker.exe -shutdown

# The broker will:
# 1. Send shutdown commands to all agents
# 2. Wait for graceful disconnection
# 3. Close all connections
# 4. Exit cleanly
```

### Agent Commands

The agent responds to commands from the broker via the control stream:

- **ping/pong**: Heartbeat to verify connectivity (automatic, every 60s)
- **shutdown**: Graceful shutdown command from broker
- **tunnel**: Create new tunnel to local service

### API Endpoints

#### Public API (Port 8443)

Agent connections only - requires authentication:

- `GET /agents/connect` - WebSocket endpoint for agent connections

#### Admin API (Port 8444)

Management and monitoring endpoints:

**Public (no auth required):**
- `GET /health` - Health check and status
- `GET /metrics` - Prometheus metrics

**Protected (requires `Authorization: Bearer <token>`):**
- `GET /agents` - List connected agents
- `GET /config/auto` - Get auto-configuration
- `POST /tunnels` - Create a new tunnel
- `GET /tunnels` - List all tunnels
- `GET /tunnels/{id}` - Get tunnel details
- `DELETE /tunnels/{id}` - Delete a tunnel
- `POST /shutdown` - Graceful shutdown broker and agents

## Configuration

### Broker Configuration

Edit `broker/broker-config.json`:

```json
{
  "listenAddr": "0.0.0.0:8443",
  "adminListenAddr": "0.0.0.0:8444",
  "apiToken": "my-secret-token",
  "certFile": "server.crt",
  "keyFile": "server.key"
}
```

**Options:**

- `listenAddr`: Public API address for agent connections (default: `0.0.0.0:8443`)
- `adminListenAddr`: Admin API address for management (default: `0.0.0.0:8444`)
- `apiToken`: Bearer token for API authentication (use `BROKER_API_TOKEN` env var in production)
- `certFile`: Path to TLS certificate (auto-generated if missing)
- `keyFile`: Path to TLS private key

### Agent Configuration

Edit `agent/agent-config.json`:

```json
{
  "agentID": "agent-1",
  "brokerURL": "wss://tunnel-fox-broker:8443/agents/connect",
  "reconnectDelay": 5,
  "insecureSkipVerify": true,
  "tunnels": [
    {
      "name": "web-server",
      "targetHost": "localhost",
      "targetPort": 8080
    }
  ]
}
```

**Options:**
- `agentID`: Unique identifier for this agent
- `brokerURL`: WebSocket URL of the broker
- `reconnectDelay`: Seconds to wait before reconnecting after disconnect
- `insecureSkipVerify`: Skip TLS certificate verification (dev only)
- `tunnels`: Pre-configured tunnel targets

## Development

### Building

```bash
# Build all binaries
make build

# Build specific components
go build -o bin/tunnel-fox-broker.exe ./broker/tunnel-fox-broker.go
go build -o bin/tunnel-fox-agent.exe ./agent/tunnel-fox-agent.go
```

### Testing

```bash
# Run integration tests (requires broker and agent running)
go test ./integration/... -v

# Run TCP benchmarks
cd tcpbench
go run . -mode echo -config bench-broker-config.json
```

### Docker Development

```bash
# Build images
docker compose build

# Start with rebuild
docker compose up --build

# View agent logs only
docker compose logs -f tunnel-fox-agent

# Rebuild specific service
docker compose build broker
```

## Architecture Details

### Yamux Multiplexing

Tunnel Fox uses [Yamux](https://github.com/hashicorp/yamux) for stream multiplexing:

- **Control Stream (Stream 0)**: Persistent stream for pings, shutdown commands, and control messages
- **Command Streams**: Ephemeral streams opened by broker for each tunnel request
- **Benefits**: Single TCP/WebSocket connection supports unlimited concurrent tunnels with minimal overhead

### Security

- **TLS Everywhere**: All connections use TLS 1.3
- **Certificate Validation**: Agents verify broker certificates (disable only in dev)
- **Outbound Only**: Agents initiate connections to broker (firewall-friendly)
- **No Credentials in Transit**: Agent ID is the only identifier, no passwords

### Observability

- **Structured Logging**: JSON logs with correlation IDs
- **Prometheus Metrics**: Request counts, latencies, active connections
- **OpenTelemetry Tracing**: Distributed traces for tunnel creation and data flow
- **Health Endpoints**: `/health` for readiness and liveness probes

## Production Deployment

### Kubernetes

Deploy as separate broker and agent deployments:

```yaml
# Broker: LoadBalancer service with TLS termination
# Agents: DaemonSet or Deployment in target namespaces
```

### Certificate Management

For production, use proper certificates:

1. Generate certificates with Let's Encrypt or your CA
2. Ensure broker certificate includes all DNS names (including service names)
3. Set `insecureSkipVerify: false` on agents
4. Mount certificates as volumes in containers

### Scaling

- **Broker**: Stateless, can run multiple instances behind load balancer
- **Agents**: One per network/location, lightweight resource usage
- **Storage**: In-memory by default, implement persistent storage interface for multi-broker setup

## Troubleshooting

### Agent Can't Connect

- Verify broker is running and accessible
- Check firewall rules allow outbound WSS (443/8443)
- Verify certificate SANs include broker hostname
- Check agent logs for TLS errors

### Tunnel Creation Fails

- Verify agent is connected: `curl https://localhost:8443/health`
- Check agent ID matches configuration
- Verify target service is accessible from agent
- Review broker logs for error details

### Performance Issues

- Monitor Yamux stream count (should be bounded)
- Check for connection leaks in agent/broker logs
- Review metrics for high latency operations
- Consider increasing buffer sizes for high-throughput tunnels

## Makefile Commands

```bash
make help          # Show available commands
make build         # Build broker and agent binaries
make clean         # Remove built binaries
make test          # Run integration tests
make bench         # Run TCP benchmarks
make docker-build  # Build Docker images
make docker-up     # Start containers
make docker-down   # Stop containers
```

## License

Copyright © 2025. All rights reserved.

## Support

For issues, questions, or contributions, please review the following documentation:

- `ARCHITECTURE.md` - Detailed system architecture
- `YAMUX-IMPLEMENTATION.md` - Yamux integration details
- `APP-REVIEW.md` - Code quality and improvement areas
- `PRIORITY1-FIXES.md` - Known issues and planned fixes
