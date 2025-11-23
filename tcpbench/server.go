package main

import (
	"crypto/sha256"
	"log"
	"net"
)

func runServer(addr string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("server listening on", addr)

	for {
		conn, err := ln.Accept()
		if err != nil {
			continue
		}
		go handleConn(conn)
	}
}

func runServerWithError(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Println("server listening on", addr)

	for {
		conn, err := ln.Accept()
		if err != nil {
			continue
		}
		go handleConn(conn)
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	for {
		f, err := readFrame(conn)
		if err != nil {
			return
		}

		switch f.Type {
		case FrameBulk:
			h := sha256.Sum256(f.Data)
			ack := &Frame{
				Type: FrameBulk,
				Seq:  f.Seq,
				Data: h[:],
			}
			writeFrame(conn, ack)

		case FrameEcho:
			reply := &Frame{
				Type: FrameEchoReply,
				Seq:  f.Seq,
				Data: f.Data,
			}
			writeFrame(conn, reply)
		}
	}
}
