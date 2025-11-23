# Prerequisites for the project include the go language command, make, and pwsh (Powershell Core)

$Env:ErrorActionPreference = "Stop"

ifeq ($(OS),Windows_NT)
    SHELL := pwsh.exe
else
    SHELL := pwsh
endif

.SHELLFLAGS := -NoProfile -Command

.PHONY: agent broker executor test test-integration watch clean help

build:
	@Write-Output "build"
	@New-Item -ItemType Directory -Force -Path "bin"
	Set-Location bin; go build ../agent/tunnel-fox-agent.go
	Set-Location bin; go build ../broker/tunnel-fox-broker.go

# Run the agent
agent: build
	Set-Location agent; ../bin/tunnel-fox-agent

# Run the broker
broker: build
	Set-Location broker; ../bin/tunnel-fox-broker

# Run end-to-end test with executor
test: build
# Build the integration test
	Set-Location bin; go build ../test/test-endpoints.go

# start the broker
	Start-Process -RedirectStandardOutput "broker.log" -RedirectStandardError "broker.err.log" -WorkingDirectory test -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "broker-config.json"
	Start-Process -RedirectStandardOutput "agent.log" -RedirectStandardError "agent.err.log" -WorkingDirectory test -NoNewWindow -FilePath bin/tunnel-fox-agent -ArgumentList "-config", "agent-config.json"

# Execute the test
	Set-Location test; ../bin/test-endpoints

# Tell broker / agent to shutdown
	Start-Process -WorkingDirectory test -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "broker-config.json", "-shutdown"
	-Stop-Process -Name "tunnel-fox-broker" -ErrorAction SilentlyContinue
	-Stop-Process -Name "tunnel-fox-agent" -ErrorAction SilentlyContinue

# Run integration tests
test-integration: build

# Build the integration test
	Set-Location bin; go build ../integration/integration-test.go

# start the broker and agent
	Start-Process -WorkingDirectory integration -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "test-broker-config.json"
	Start-Process -WorkingDirectory integration -NoNewWindow -FilePath bin/tunnel-fox-agent -ArgumentList "-config", "test-agent-config.json"

# Execute the test
	Set-Location integration; ../bin/integration-test

# Tell broker / agent to shutdown
	Start-Process -WorkingDirectory integration -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "test-broker-config.json", "-shutdown"

	-Stop-Process -Name "tunnel-fox-broker" -ErrorAction SilentlyContinue
	-Stop-Process -Name "tunnel-fox-agent" -ErrorAction SilentlyContinue

# Run integration tests
tcpbench: build

# Build the integration test
	Set-Location bin; go build ../tcpbench

# start the broker and agent
	Start-Process -WorkingDirectory tcpbench -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "bench-broker-config.json"
	Start-Process -WorkingDirectory tcpbench -NoNewWindow -FilePath bin/tunnel-fox-agent -ArgumentList "-config", "bench-agent-config.json"
# Execute the test
	Set-Location tcpbench; Remove-Item "*.log" -ErrorAction SilentlyContinue
	Set-Location tcpbench; ../bin/tcpbench -mode direct; ../bin/tcpbench -mode tunnel

# Tell broker / agent to shutdown
	Start-Process -WorkingDirectory tcpbench -NoNewWindow -FilePath bin/tunnel-fox-broker -ArgumentList "-config", "bench-broker-config.json", "-shutdown"

	-Stop-Process -Name "tunnel-fox-broker" -ErrorAction SilentlyContinue
	-Stop-Process -Name "tunnel-fox-agent" -ErrorAction SilentlyContinue

# Run broker with air for hot reload
watch:
	cd broker && air

# Clean build artifacts
clean:
	Remove-Item -Recurse "bin/*" -ErrorAction SilentlyContinue

stop:

	-Stop-Process -Name "tunnel-fox-broker" -ErrorAction SilentlyContinue
	-Stop-Process -Name "tunnel-fox-agent" -ErrorAction SilentlyContinue
	-Stop-Process -Name "tcpbench" -ErrorAction SilentlyContinue
	-Stop-Process -Name "test-endpoints" -ErrorAction SilentlyContinue
	-Stop-Process -Name "integration-test" -ErrorAction SilentlyContinue

# Show available commands
help:
	@echo "Available targets:"
	@echo "  make build             - Build all binaries (agent, broker)"
	@echo "  make agent             - Build and run the agent"
	@echo "  make broker            - Build and run the broker"
	@echo "  make test              - Build and run end-to-end tests"
	@echo "  make test-integration  - Build and run integration tests"
	@echo "  make watch             - Run broker with hot reload (requires air)"
	@echo "  make clean             - Remove build artifacts"
	@echo "  make help              - Show this help message"
