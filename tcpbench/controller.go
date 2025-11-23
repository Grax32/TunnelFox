package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"time"
)

func runController(serverAddr string, showJSON bool) {
	log.Printf("Starting benchmarks against %s\n", serverAddr)
	bulk := runBulkClient(serverAddr, 5*time.Second, 64*1024)
	echo := runEchoClient(serverAddr, 200, 32)
	flood := runFloodClient(serverAddr, 200, 3*time.Second)

	// Determine mode based on address
	mode := "direct"
	if serverAddr != "127.0.0.1:9000" {
		mode = "tunnel"
	}

	// Print user-friendly summary
	fmt.Printf("\n=== BENCHMARK RESULTS (%s) ===\n", mode)
	fmt.Println()

	// Bulk Test
	bulkMBps := float64(bulk.BytesSent) / (5.0 * 1024 * 1024)
	fmt.Printf("BULK Transfer Test (5 seconds):\n")
	fmt.Printf("  Sent:       %d bytes (%.2f MB)\n", bulk.BytesSent, float64(bulk.BytesSent)/(1024*1024))
	fmt.Printf("  Received:   %d bytes (%.2f MB)\n", bulk.BytesReceived, float64(bulk.BytesReceived)/(1024*1024))
	fmt.Printf("  Throughput: %.2f MB/s\n\n", bulkMBps)

	// Echo Test
	if len(echo.RTTs) > 0 {
		sorted := make([]time.Duration, len(echo.RTTs))
		copy(sorted, echo.RTTs)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

		var sum time.Duration
		for _, rtt := range sorted {
			sum += rtt
		}
		avg := sum / time.Duration(len(sorted))
		p50 := sorted[len(sorted)/2]
		p95 := sorted[len(sorted)*95/100]
		p99 := sorted[len(sorted)*99/100]
		min := sorted[0]
		max := sorted[len(sorted)-1]

		fmt.Printf("ECHO Latency Test (%d requests):\n", len(echo.RTTs))
		fmt.Printf("  Average: %v\n", avg)
		fmt.Printf("  Min:     %v\n", min)
		fmt.Printf("  P50:     %v\n", p50)
		fmt.Printf("  P95:     %v\n", p95)
		fmt.Printf("  P99:     %v\n", p99)
		fmt.Printf("  Max:     %v\n\n", max)
	}

	// Flood Test
	floodMBps := float64(flood.BytesSent) / (3.0 * 1024 * 1024)
	fmt.Printf("FLOOD Stress Test (200 connections, 3 seconds):\n")
	fmt.Printf("  Sent:       %d bytes (%.2f MB)\n", flood.BytesSent, float64(flood.BytesSent)/(1024*1024))
	fmt.Printf("  Received:   %d bytes (%.2f MB)\n", flood.BytesReceived, float64(flood.BytesReceived)/(1024*1024))
	fmt.Printf("  Throughput: %.2f MB/s\n\n", floodMBps)

	// Append results to benchmarks.log
	logFile, err := os.OpenFile("benchmarks.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err == nil {
		defer logFile.Close()

		timestamp := time.Now().Format("2006-01-02 15:04:05")
		fmt.Fprintf(logFile, "\n=== %s - %s MODE ===\n", timestamp, mode)
		fmt.Fprintf(logFile, "BULK:  %.2f MB/s (%d bytes sent, %d received)\n", bulkMBps, bulk.BytesSent, bulk.BytesReceived)

		if len(echo.RTTs) > 0 {
			sorted := make([]time.Duration, len(echo.RTTs))
			copy(sorted, echo.RTTs)
			sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
			var sum time.Duration
			for _, rtt := range sorted {
				sum += rtt
			}
			avg := sum / time.Duration(len(sorted))
			p50 := sorted[len(sorted)/2]
			p95 := sorted[len(sorted)*95/100]
			fmt.Fprintf(logFile, "ECHO:  avg=%v p50=%v p95=%v (%d requests)\n", avg, p50, p95, len(echo.RTTs))
		}

		fmt.Fprintf(logFile, "FLOOD: %.2f MB/s (%d bytes sent, %d received)\n", floodMBps, flood.BytesSent, flood.BytesReceived)
	}

	// Print raw JSON only if requested
	if showJSON {
		fmt.Println("=== RAW JSON ===")
		out := map[string]any{
			"bulk":  bulk,
			"echo":  echo,
			"flood": flood,
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
	}
}
