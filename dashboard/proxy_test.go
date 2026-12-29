package main

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeVNC echoes bytes back, so the test can verify the WebSocket<->TCP bridge.
// It accepts multiple clients because the dashboard also opens its RFB
// keepalive connection to the same address.
func fakeVNC(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 4096)
				for {
					n, err := c.Read(buf)
					if n > 0 {
						c.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func wsDialWithLogin(t *testing.T, ts *httptest.Server, c *http.Client) *websocket.Conn {
	t.Helper()
	u, _ := url.Parse(ts.URL)
	header := http.Header{}
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == "macroos_session" {
			header.Add("Cookie", "macroos_session="+ck.Value)
		}
	}
	wsURL := "ws://" + u.Host + "/websockify"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	return ws
}

func TestWebSocketVNCProxy(t *testing.T) {
	vncAddr, cleanup := fakeVNC(t)
	defer cleanup()

	hash, _ := HashPassword("test-password")
	s := newServer(Config{Addr: "127.0.0.1:0", VNC: vncAddr, SessionTTL: time.Minute}, hash)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()

	c := loginClient(t, ts.URL, "test-password")
	ws := wsDialWithLogin(t, ts, c)
	defer ws.Close()

	payload := []byte("hello vnc")
	if err := ws.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatal(err)
	}
	ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	mt, got, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if mt != websocket.BinaryMessage || !bytes.Equal(got, payload) {
		t.Fatalf("got mt=%d payload=%q", mt, got)
	}
}

// Closing the browser-side WebSocket must close the TCP connection to Xvnc,
// so no stale VNC client remains after the dashboard tab is closed.
func TestWebSocketCloseClosesVNC(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	closed := make(chan struct{}, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 64)
				for {
					_, err := c.Read(buf)
					if err != nil {
						closed <- struct{}{}
						return
					}
				}
			}(conn)
		}
	}()

	hash, _ := HashPassword("test-password")
	s := newServer(Config{Addr: "127.0.0.1:0", VNC: ln.Addr().String(), SessionTTL: time.Minute}, hash)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()

	c := loginClient(t, ts.URL, "test-password")
	ws := wsDialWithLogin(t, ts, c)
	// Give the proxy a moment to register the TCP connection, then close the tab side.
	time.Sleep(150 * time.Millisecond)
	_ = ws.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws.Close()

	deadline := time.After(3 * time.Second)
	for {
		select {
		case <-closed:
			return // at least one VNC-side connection was closed
		case <-deadline:
			t.Fatal("VNC TCP connection was not closed after the WebSocket closed")
		}
	}
}

var _ = io.EOF
