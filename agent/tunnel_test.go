package main

import (
	"testing"

	"tunnel-broker/agent/config"
	"tunnel-broker/agent/models"
)

func TestIsTargetAllowed(t *testing.T) {
	tests := []struct {
		name           string
		allowedTargets []string
		host           string
		port           int
		expected       bool
	}{
		{
			name:           "Exact match",
			allowedTargets: []string{"example.com:443", "localhost:8080"},
			host:           "example.com",
			port:           443,
			expected:       true,
		},
		{
			name:           "No match",
			allowedTargets: []string{"example.com:443"},
			host:           "badsite.com",
			port:           443,
			expected:       false,
		},
		{
			name:           "Wildcard port match",
			allowedTargets: []string{"127.0.0.1:*"},
			host:           "127.0.0.1",
			port:           9999,
			expected:       true,
		},
		{
			name:           "Wildcard port no match",
			allowedTargets: []string{"127.0.0.1:*"},
			host:           "192.168.1.1",
			port:           9999,
			expected:       false,
		},
		{
			name:           "Port range match - lower bound",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "example.com",
			port:           5000,
			expected:       true,
		},
		{
			name:           "Port range match - upper bound",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "example.com",
			port:           6000,
			expected:       true,
		},
		{
			name:           "Port range match - middle",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "example.com",
			port:           5500,
			expected:       true,
		},
		{
			name:           "Port range no match - below range",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "example.com",
			port:           4999,
			expected:       false,
		},
		{
			name:           "Port range no match - above range",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "example.com",
			port:           6001,
			expected:       false,
		},
		{
			name:           "Port range wrong host",
			allowedTargets: []string{"example.com:5000-6000"},
			host:           "other.com",
			port:           5500,
			expected:       false,
		},
		{
			name:           "Empty allowed targets",
			allowedTargets: []string{},
			host:           "example.com",
			port:           443,
			expected:       false,
		},
		{
			name:           "Multiple rules - first matches",
			allowedTargets: []string{"127.0.0.1:*", "example.com:443", "internal.net:5000-6000"},
			host:           "127.0.0.1",
			port:           8080,
			expected:       true,
		},
		{
			name:           "Multiple rules - second matches",
			allowedTargets: []string{"127.0.0.1:*", "example.com:443", "internal.net:5000-6000"},
			host:           "example.com",
			port:           443,
			expected:       true,
		},
		{
			name:           "Multiple rules - third matches",
			allowedTargets: []string{"127.0.0.1:*", "example.com:443", "internal.net:5000-6000"},
			host:           "internal.net",
			port:           5500,
			expected:       true,
		},
		{
			name:           "Multiple rules - no match",
			allowedTargets: []string{"127.0.0.1:*", "example.com:443", "internal.net:5000-6000"},
			host:           "badsite.com",
			port:           80,
			expected:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a test config
			testCfg := &models.Config{
				AllowedTargets: tt.allowedTargets,
			}

			result := config.IsTargetAllowed(testCfg, tt.host, tt.port)
			if result != tt.expected {
				t.Errorf("IsTargetAllowed(%q, %d) = %v, expected %v",
					tt.host, tt.port, result, tt.expected)
			}
		})
	}
}
