# TCP Benchmark Tool

This tool benchmarks TCP performance with optional tunnel routing through the broker/agent infrastructure.

## Build

```bash
cd tcpbench
go build
```

## Usage

### 1. Start the Server

In one terminal:
```bash
./tcpbench -server
```

This starts a TCP server on port 9000 that handles bulk data and echo requests.

### 2. Run Benchmarks

#### Direct Mode (No Tunnel)
```bash
./tcpbench -mode direct
```

Connects directly to `127.0.0.1:9000` for baseline performance.

#### Tunnel Mode (Through Broker/Agent)
```bash
./tcpbench -mode tunnel
```

This will:
1. Build the broker and agent binaries (if needed)
2. Start the broker on `localhost:58444`
3. Start the agent connected to the broker
4. Create a tunnel from a dynamic local port → `127.0.0.1:9000`
5. Route all benchmark traffic through the tunnel
6. Display results
7. Clean up all processes

## Benchmark Tests

The tool runs three types of benchmarks:

1. **Bulk** - Large data transfers (64KB chunks for 5 seconds)
2. **Echo** - Small request/response round trips (200 requests, 32 bytes)
3. **Flood** - Connection stress test (200 connections for 3 seconds)

## Configuration Files

- `bench-broker-config.json` - Broker configuration (port, API token, TLS certs)
- `bench-agent-config.json` - Agent configuration (broker URL, allowed targets)

These use port 58444 to avoid conflicts with integration tests (which use 58443).

## Example Output

```json
{
  "bulk": {
    "duration": "5.003s",
    "bytes_sent": 327680000,
    "throughput_mbps": 524.3
  },
  "echo": {
    "duration": "0.123s",
    "requests": 200,
    "latency_avg_ms": 0.615
  },
  "flood": {
    "duration": "3.001s",
    "connections": 200,
    "conn_per_sec": 66.6
  }
}
```

## Comparing Performance

Run both modes to compare direct TCP vs tunneled performance:

```bash
# Terminal 1: Server
./tcpbench -server

# Terminal 2: Direct benchmark
./tcpbench -mode direct > direct-results.json

# Terminal 3: Tunnel benchmark
./tcpbench -mode tunnel > tunnel-results.json
```

Then compare the throughput and latency overhead introduced by the tunnel infrastructure.
