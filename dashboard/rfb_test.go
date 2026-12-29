package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestKeepaliveHandshakeAndUpdateRequests(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	gotUpdate := make(chan struct{}, 1)
	serverErr := make(chan error, 1)

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)

		if _, err := conn.Write([]byte(rfbVersion)); err != nil {
			serverErr <- err
			return
		}
		ver, err := r.ReadString('\n')
		if err != nil || ver != rfbVersion {
			serverErr <- errBadHash
			return
		}
		if _, err := conn.Write([]byte{1, 1}); err != nil { // 1 type, None
			serverErr <- err
			return
		}
		if b, err := r.ReadByte(); err != nil || b != 1 {
			serverErr <- errBadHash
			return
		}
		if b, err := r.ReadByte(); err != nil || b != 1 { // ClientInit shared
			serverErr <- errBadHash
			return
		}
		// ServerInit: width 640, height 480, pixel-format(16 bytes), name-len 0
		hdr := make([]byte, 24)
		binary.BigEndian.PutUint16(hdr[0:2], 640)
		binary.BigEndian.PutUint16(hdr[2:4], 480)
		if _, err := conn.Write(hdr); err != nil {
			serverErr <- err
			return
		}

		for {
			typ, err := r.ReadByte()
			if err != nil {
				return
			}
			switch typ {
			case 2: // SetEncodings
				var pad [1]byte
				io.ReadFull(r, pad[:])
				var n uint16
				binary.Read(r, binary.BigEndian, &n)
				io.CopyN(io.Discard, r, int64(n)*4)
			case 3: // FramebufferUpdateRequest
				rest := make([]byte, 9)
				if _, err := io.ReadFull(r, rest); err != nil {
					serverErr <- err
					return
				}
				if rest[0] != 1 { // incremental
					serverErr <- errBadHash
					return
				}
				select {
				case gotUpdate <- struct{}{}:
				default:
				}
				return // enough for the test
			default:
				serverErr <- errBadHash
				return
			}
		}
	}()

	k := &keepaliveClient{addr: ln.Addr().String()}
	done := make(chan error, 1)
	go func() { done <- k.serveOnce() }()

	select {
	case <-gotUpdate:
		// success
	case err := <-serverErr:
		t.Fatalf("fake server: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for keepalive update request")
	}
}
