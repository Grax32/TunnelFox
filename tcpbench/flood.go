package main

import (
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

func runFloodClient(addr string, connections int, duration time.Duration) Result {
	log.Println("[FLOOD] Starting connection stress test...")
	defer log.Println("[FLOOD] Completed")

	var wg sync.WaitGroup
	var sent uint64
	var recv uint64

	for i := 0; i < connections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			c, err := net.DialTimeout("tcp", addr, 30*time.Second)
			if err != nil {
				return
			}
			defer c.Close()

			c.SetDeadline(time.Now().Add(30 * time.Second))

			stop := time.Now().Add(duration)
			payload := []byte("hi")

			for time.Now().Before(stop) {
				f := &Frame{Type: FrameEcho, Seq: 1, Data: payload}
				if writeFrame(c, f) == nil {
					atomic.AddUint64(&sent, uint64(len(payload)))
				}
				if _, err := readFrame(c); err == nil {
					atomic.AddUint64(&recv, uint64(len(payload)))
				}
			}
		}()
	}

	wg.Wait()
	return Result{BytesSent: sent, BytesReceived: recv}
}
