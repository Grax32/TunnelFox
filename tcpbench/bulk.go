package main

import (
	"log"
	"math/rand"
	"net"
	"time"
)

func runBulkClient(addr string, duration time.Duration, payloadSize int) Result {
	log.Println("[BULK] Starting bulk transfer test...")
	defer log.Println("[BULK] Completed")

	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	conn.SetDeadline(time.Now().Add(30 * time.Second))

	stop := time.Now().Add(duration)
	var sent uint64
	var recv uint64
	seq := uint64(1)

	payload := make([]byte, payloadSize)
	rand.Read(payload)

	for time.Now().Before(stop) {
		f := &Frame{Type: FrameBulk, Seq: seq, Data: payload}
		if err := writeFrame(conn, f); err != nil {
			break
		}
		sent += uint64(len(payload))

		ack, err := readFrame(conn)
		if err != nil {
			break
		}
		recv += uint64(len(ack.Data))

		seq++
	}

	return Result{BytesSent: sent, BytesReceived: recv}
}
