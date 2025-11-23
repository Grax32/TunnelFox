# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY broker/ ./broker/
COPY agent/models/ ./agent/models/

# Build the broker binary
RUN go build -o tunnel-fox-broker ./broker/tunnel-fox-broker.go

# Runtime stage
FROM alpine:latest

WORKDIR /app

# Install ca-certificates for HTTPS
RUN apk --no-cache add ca-certificates

# Copy binary from builder
COPY --from=builder /app/tunnel-fox-broker .

# Expose ports
EXPOSE 8443 8444

# Run the broker
ENTRYPOINT ["./tunnel-fox-broker"]
CMD ["-config", "/app/config/broker-config.json"]
