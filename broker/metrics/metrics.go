package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Agent metrics
	ActiveAgents = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "tunnelfox_active_agents",
		Help: "Number of currently connected agents",
	})

	AgentConnections = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_agent_connections_total",
		Help: "Total number of agent connections",
	}, []string{"agent_id"})

	AgentDisconnections = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_agent_disconnections_total",
		Help: "Total number of agent disconnections",
	}, []string{"agent_id", "reason"})

	// Tunnel metrics
	ActiveTunnels = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "tunnelfox_active_tunnels",
		Help: "Number of currently active tunnels",
	})

	TunnelsCreated = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_tunnels_created_total",
		Help: "Total number of tunnels created",
	}, []string{"agent_id"})

	TunnelsDeleted = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_tunnels_deleted_total",
		Help: "Total number of tunnels deleted",
	}, []string{"agent_id", "reason"})

	// Connection metrics
	TunnelConnections = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_tunnel_connections_total",
		Help: "Total number of connections through tunnels",
	}, []string{"tunnel_id", "agent_id"})

	TunnelBytesTransferred = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_tunnel_bytes_total",
		Help: "Total bytes transferred through tunnels",
	}, []string{"tunnel_id", "agent_id", "direction"})

	// Command metrics
	CommandsIssued = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_commands_issued_total",
		Help: "Total number of commands issued to agents",
	}, []string{"agent_id", "method"})

	CommandLatency = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "tunnelfox_command_duration_seconds",
		Help:    "Command execution duration in seconds",
		Buckets: prometheus.DefBuckets, // [0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10]
	}, []string{"agent_id", "method", "status"})

	CommandErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tunnelfox_command_errors_total",
		Help: "Total number of command errors",
	}, []string{"agent_id", "method", "error_type"})

	// HTTP API metrics (automatically collected by promhttp middleware)
	HTTPRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "tunnelfox_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path", "status"})
)
