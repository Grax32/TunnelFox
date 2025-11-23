package main

import "time"

type Result struct {
	BytesSent     uint64
	BytesReceived uint64
	RTTs          []time.Duration
}
