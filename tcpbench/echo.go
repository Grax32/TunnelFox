package main

import (
	"log"
	"math/rand"
	"net"
	"time"
)

func runEchoClient(addr string, count int, size int) Result {
	log.Println("[ECHO] Starting echo latency test...")
	defer log.Println("[ECHO] Completed")

	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	conn.SetDeadline(time.Now().Add(30 * time.Second))

	rtts := make([]time.Duration, 0, count)
	payload := make([]byte, size)
	rand.Read(payload)

	for i := 0; i < count; i++ {
		start := time.Now()
		f := &Frame{Type: FrameEcho, Seq: uint64(i + 1), Data: payload}
		writeFrame(conn, f)

		_, err := readFrame(conn)
		if err != nil {
			break
		}

		rtts = append(rtts, time.Since(start))
	}

	return Result{RTTs: rtts}
}
