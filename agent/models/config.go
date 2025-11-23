package models

// Config holds agent configuration
type Config struct {
	BrokerURL      string   `json:"brokerUrl"`
	AgentID        string   `json:"agentId"`
	APIToken       string   `json:"apiToken"`
	ServerCertFile string   `json:"serverCertFile"` // Path to broker's server certificate
	AllowedTargets []string `json:"allowedTargets"` // List of allowed remote hosts
	ReconnectDelay int      `json:"reconnectDelay"` // Seconds between reconnect attempts
}
