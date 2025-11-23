package main

import (
	"encoding/binary"
	"io"
)

type FrameType uint8

const (
	FrameBulk      FrameType = 1
	FrameEcho      FrameType = 2
	FrameEchoReply FrameType = 3
)

type Frame struct {
	Type FrameType
	Seq  uint64
	Data []byte
}

func writeFrame(w io.Writer, f *Frame) error {
	buf := make([]byte, 17+len(f.Data))
	binary.BigEndian.PutUint64(buf[0:], uint64(len(f.Data)))
	buf[8] = byte(f.Type)
	binary.BigEndian.PutUint64(buf[9:], f.Seq)
	copy(buf[17:], f.Data)
	_, err := w.Write(buf)
	return err
}

func readFrame(r io.Reader) (*Frame, error) {
	hdr := make([]byte, 17)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint64(hdr[0:])
	t := FrameType(hdr[8])
	seq := binary.BigEndian.Uint64(hdr[9:])
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	return &Frame{Type: t, Seq: seq, Data: data}, nil
}
