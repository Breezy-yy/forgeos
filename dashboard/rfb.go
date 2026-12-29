package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"log"
	"net"
	"time"
)

// RFB 3.8 keepalive client. TigerVNC Xvnc throttles its frame clock to ~1 FPS
// (or pauses) when no client requests updates. The macro reads the desktop
// through the X server regardless of VNC viewers, but Revolution's screen
// capture and Sober rendering benefit from a continuously refreshing virtual
// display, so the dashboard keeps one shared RFB connection alive at all
// times.
//
// This client only negotiates SecurityType None, requests incremental
// FramebufferUpdates, disables cursor updates, and drains server messages.

const (
	rfbVersion = "RFB 003.008\n"
)

type keepaliveClient struct {
	addr  string
	keyCh chan []keyEvent
}

func newKeepalive(addr string) *keepaliveClient {
	return &keepaliveClient{addr: addr, keyCh: make(chan []keyEvent, 32)}
}

// sendKeys queues a key sequence to be sent on the live RFB connection. If the
// connection is down or the queue is full, the sequence is dropped (the user
// simply clicks again).
func (k *keepaliveClient) sendKeys(events []keyEvent) {
	if k == nil || len(events) == 0 {
		return
	}
	select {
	case k.keyCh <- events:
	default:
	}
}

func (k *keepaliveClient) run(ctx context.Context) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := k.serveOnce()
		if err != nil {
			log.Printf("rfb keepalive: %v", err)
		}
		if ctx.Err() != nil {
			return
		}
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (k *keepaliveClient) serveOnce() error {
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.Dial("tcp", k.addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Time{})

	r := bufio.NewReader(conn)
	ver, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	if ver != rfbVersion {
		return io.ErrUnexpectedEOF
	}
	if _, err := conn.Write([]byte(rfbVersion)); err != nil {
		return err
	}

	nSec, err := r.ReadByte()
	if err != nil {
		return err
	}
	if nSec == 0 {
		// Server wants us to read a failure reason.
		ln, err := readU32(r)
		if err != nil {
			return err
		}
		buf := make([]byte, ln)
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		return errRFBSecurity(string(buf))
	}
	secTypes := make([]byte, int(nSec))
	if _, err := io.ReadFull(r, secTypes); err != nil {
		return err
	}
	if !containsByte(secTypes, 1) { // 1 == None
		return errRFBSecurity("server does not offer SecurityType None")
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}

	// ClientInit: shared-flag = 1
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}

	// ServerInit
	if err := readServerInit(r); err != nil {
		return err
	}

	// Request raw updates and disable cursor updates.
	if err := writeSetEncodings(conn); err != nil {
		return err
	}

	errc := make(chan error, 1)
	go func() { errc <- readLoop(r) }()

	// Xvnc only needs an occasional update request to keep its frame clock
	// running. Asking every 250 ms is enough (same interval ReRDP uses) and
	// avoids forcing Xvnc to encode ~33 updates/sec while nobody is watching.
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-errc:
			return err
		case events := <-k.keyCh:
			for _, ev := range events {
				if err := writeKeyEvent(conn, ev.down, ev.keysym); err != nil {
					return err
				}
			}
		case <-ticker.C:
			// Incremental FramebufferUpdateRequest for a 1x1 rect.
			msg := make([]byte, 10)
			msg[0] = 3
			msg[1] = 1 // incremental
			binary.BigEndian.PutUint16(msg[2:4], 0)
			binary.BigEndian.PutUint16(msg[4:6], 0)
			binary.BigEndian.PutUint16(msg[6:8], 1)
			binary.BigEndian.PutUint16(msg[8:10], 1)
			if _, err := conn.Write(msg); err != nil {
				return err
			}
		}
	}
}

type rfbSecurityError struct{ msg string }

func (e rfbSecurityError) Error() string { return "rfb security: " + e.msg }

func errRFBSecurity(msg string) error { return rfbSecurityError{msg: msg} }

// keyEvent is a single RFB KeyEvent: a key down or up for an X11 keysym.
type keyEvent struct {
	down   bool
	keysym uint32
}

// writeKeyEvent writes an RFB 3.8 KeyEvent message (type 4): down-flag + 2 pad
// bytes + 4-byte keysym.
func writeKeyEvent(w io.Writer, down bool, keysym uint32) error {
	msg := make([]byte, 8)
	msg[0] = 4
	if down {
		msg[1] = 1
	}
	binary.BigEndian.PutUint32(msg[4:8], keysym)
	_, err := w.Write(msg)
	return err
}

func containsByte(b []byte, v byte) bool {
	for _, c := range b {
		if c == v {
			return true
		}
	}
	return false
}

func readU32(r *bufio.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

func readServerInit(r *bufio.Reader) error {
	// width(2) height(2) pixel-format(16) name-len(4) name(n)
	var hdr [24]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	nameLen := binary.BigEndian.Uint32(hdr[20:24])
	if nameLen > 4096 {
		return io.ErrUnexpectedEOF
	}
	if _, err := io.CopyN(io.Discard, r, int64(nameLen)); err != nil {
		return err
	}
	return nil
}

func writeSetEncodings(w io.Writer) error {
	encs := []int32{0, -239} // Raw, NoCursorUpdates
	msg := make([]byte, 4+4*len(encs))
	msg[0] = 2
	msg[1] = 0
	binary.BigEndian.PutUint16(msg[2:4], uint16(len(encs)))
	for i, e := range encs {
		binary.BigEndian.PutUint32(msg[4+i*4:8+i*4], uint32(e))
	}
	_, err := w.Write(msg)
	return err
}

// readLoop drains server-to-client messages. It parses enough of each message
// to keep the stream in sync; unknown messages cause a reconnect.
func readLoop(r *bufio.Reader) error {
	for {
		typ, err := r.ReadByte()
		if err != nil {
			return err
		}
		switch typ {
		case 0: // FramebufferUpdate
			if err := readFramebufferUpdate(r); err != nil {
				return err
			}
		case 1: // SetColourMapEntries
			var pad [1]byte
			if _, err := io.ReadFull(r, pad[:]); err != nil {
				return err
			}
			var first, n uint16
			if err := binary.Read(r, binary.BigEndian, &first); err != nil {
				return err
			}
			if err := binary.Read(r, binary.BigEndian, &n); err != nil {
				return err
			}
			if _, err := io.CopyN(io.Discard, r, int64(n)*6); err != nil {
				return err
			}
		case 2: // Bell
			// nothing
		case 3: // ServerCutText
			var pad [3]byte
			if _, err := io.ReadFull(r, pad[:]); err != nil {
				return err
			}
			ln, err := readU32(r)
			if err != nil {
				return err
			}
			if ln > 1<<20 {
				return io.ErrUnexpectedEOF
			}
			if _, err := io.CopyN(io.Discard, r, int64(ln)); err != nil {
				return err
			}
		default:
			return errRFBSecurity("unsupported server message type")
		}
	}
}

func readFramebufferUpdate(r *bufio.Reader) error {
	var pad [1]byte
	if _, err := io.ReadFull(r, pad[:]); err != nil {
		return err
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return err
	}
	for i := 0; i < int(n); i++ {
		var rect [12]byte
		if _, err := io.ReadFull(r, rect[:]); err != nil {
			return err
		}
		encoding := int32(binary.BigEndian.Uint32(rect[8:12]))
		switch encoding {
		case 0: // Raw
			ln, err := readU32(r)
			if err != nil {
				return err
			}
			if _, err := io.CopyN(io.Discard, r, int64(ln)); err != nil {
				return err
			}
		case 1: // CopyRect
			if _, err := io.CopyN(io.Discard, r, 4); err != nil {
				return err
			}
		case -223: // DesktopSize
			// no payload
		default:
			ln, err := readU32(r)
			if err != nil {
				return err
			}
			if ln > 1<<28 {
				return io.ErrUnexpectedEOF
			}
			if _, err := io.CopyN(io.Discard, r, int64(ln)); err != nil {
				return err
			}
		}
	}
	return nil
}
