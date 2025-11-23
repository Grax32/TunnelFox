# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY agent/ ./agent/

# Build the agent binary
RUN go build -o tunnel-fox-agent ./agent/tunnel-fox-agent.go

# Runtime stage
FROM alpine:latest

WORKDIR /app

# Install ca-certificates for HTTPS
RUN apk --no-cache add ca-certificates

# Copy binary from builder
COPY --from=builder /app/tunnel-fox-agent .

# Run the agent
ENTRYPOINT ["./tunnel-fox-agent"]
CMD ["-config", "/app/config/agent-config.json"]
