package main

import (
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed web
var webFS embed.FS

type server struct {
	cfg      Config
	hash     string
	sessions *sessionStore
	limiter  *loginLimiter
	sampler  *sampler
	k        *keepaliveClient
	mux      *http.ServeMux
	upgrader websocket.Upgrader
}

func newServer(cfg Config, hash string) *server {
	s := &server{
		cfg:      cfg,
		hash:     hash,
		sessions: newSessionStore(cfg.SessionTTL),
		limiter:  newLoginLimiter(5, time.Minute),
		sampler:  newSampler(cfg.GPUTopBin),
		mux:      http.NewServeMux(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return sameOrigin(r)
			},
		},
	}
	if cfg.VNC != "" {
		s.k = newKeepalive(cfg.VNC)
		go s.k.run(context.Background())
	}
	s.routes()
	return s
}

func (s *server) ListenAndServe() error {
	hs := &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return hs.ListenAndServe()
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // non-browser clients (tests) send no Origin
	}
	u := strings.TrimRight(origin, "/")
	host := r.Host
	if i := strings.LastIndex(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	return u == host
}

func (s *server) routes() {
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.HandleFunc("/login", s.handleLogin)
	s.mux.HandleFunc("/logout", s.handleLogout)
	s.mux.HandleFunc("/api/stats", s.requireAuth(s.handleStats))
	s.mux.HandleFunc("/api/key", s.requireAuth(s.handleKey))
	s.mux.HandleFunc("/websockify", s.requireAuth(s.handleWebSocket))
	s.mux.HandleFunc("/", s.requireAuth(s.handleIndex))
	s.mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(mustSub(webFS, "web/static")))))
	s.mux.Handle("/screen/", s.requireAuth(s.handleScreen(http.StripPrefix("/screen/", http.FileServer(http.FS(mustSub(webFS, "web/novnc")))))))
}

func (s *server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sessions.Valid(s.cookieToken(r)) {
			if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/websockify" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next(w, r)
	}
}

func (s *server) cookieToken(r *http.Request) string {
	c, err := r.Cookie("macroos_session")
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	renderIndex(w)
}

func (s *server) handleScreen(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			// Serve vnc.html for /screen/ or /screen/vnc.html
			if r.URL.Path == "/screen/" || r.URL.Path == "/screen/vnc.html" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				data, err := webFS.ReadFile("web/novnc/vnc.html")
				if err != nil {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				_, _ = w.Write(data)
				return
			}
		}
		next.ServeHTTP(w, r)
	}
}

func (s *server) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.sampler.Sample())
}

// handleKey injects a key combination into the remote session over the
// dashboard's RFB keepalive connection. Used by the on-screen key buttons for
// browser-reserved shortcuts (Shift, Shift+F5, etc.).
func (s *server) handleKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	combo := ""
	if err := r.ParseForm(); err == nil {
		combo = r.FormValue("combo")
	}
	if combo == "" {
		var body struct {
			Combo string `json:"combo"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err == nil {
			combo = body.Combo
		}
	}
	events, err := parseCombo(combo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.k == nil {
		http.Error(w, "vnc unavailable", http.StatusServiceUnavailable)
		return
	}
	s.k.sendKeys(events)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if s.sessions.Valid(s.cookieToken(r)) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		renderLogin(w, s.csrfSet(w))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !s.limiter.Allow(clientIP(r)) {
		http.Redirect(w, r, "/login?e=rate", http.StatusFound)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.PostFormValue("_csrf") == "" || r.PostFormValue("_csrf") != s.csrfGet(r) {
		http.Redirect(w, r, "/login?e=csrf", http.StatusFound)
		return
	}

	ok, err := VerifyPassword(s.hash, r.PostFormValue("password"))
	if err != nil || !ok {
		http.Redirect(w, r, "/login?e=bad", http.StatusFound)
		return
	}

	token, err := s.sessions.Create()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "macroos_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if tok := s.cookieToken(r); tok != "" {
		s.sessions.Delete(tok)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   "macroos_session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

// --- VNC WebSocket proxy -------------------------------------------------

const (
	wsPongWait   = 60 * time.Second
	wsPingPeriod = 25 * time.Second
	wsWriteWait  = 10 * time.Second
)

// dialVNC retries briefly so a browser reconnect during an Xvnc/Plasma restart
// succeeds as soon as the display is back instead of failing instantly.
func dialVNC(addr string) (net.Conn, error) {
	var lastErr error
	for i := 0; i < 8; i++ {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetKeepAlive(true)
				_ = tc.SetKeepAlivePeriod(15 * time.Second)
			}
			return conn, nil
		}
		lastErr = err
		time.Sleep(150 * time.Millisecond)
	}
	return nil, lastErr
}

func (s *server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := dialVNC(s.cfg.VNC)
	if err != nil {
		http.Error(w, "vnc unavailable", http.StatusServiceUnavailable)
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		conn.Close()
		return
	}
	start := time.Now()
	go func() {
		proxy(ws, conn)
		log.Printf("vnc session closed (%s, %s)", r.RemoteAddr, time.Since(start).Round(time.Millisecond))
	}()
}

// proxy bridges a WebSocket (VNC client) and a TCP connection (Xvnc).
// A WebSocket ping/pong heartbeat tears down connections from tabs that vanish
// without sending a close frame; a normal tab close closes the RFB socket at
// once because the reader returns the close error.
func proxy(ws *websocket.Conn, tcp net.Conn) {
	ws.SetReadLimit(1 << 20)
	_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
	ws.SetPongHandler(func(string) error {
		_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
		return nil
	})

	pingDone := make(chan struct{})
	go func() {
		t := time.NewTicker(wsPingPeriod)
		defer t.Stop()
		for {
			select {
			case <-pingDone:
				return
			case <-t.C:
				if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(wsWriteWait)); err != nil {
					ws.Close()
					return
				}
			}
		}
	}()

	errc := make(chan error, 2)

	go func() {
		for {
			mt, data, err := ws.ReadMessage()
			if err != nil {
				errc <- err
				return
			}
			if mt != websocket.BinaryMessage && mt != websocket.TextMessage {
				continue
			}
			if _, err := tcp.Write(data); err != nil {
				errc <- err
				return
			}
		}
	}()

	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := tcp.Read(buf)
			if n > 0 {
				if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					errc <- werr
					return
				}
			}
			if err != nil {
				errc <- err
				return
			}
		}
	}()

	<-errc
	close(pingDone)
	_ = ws.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	ws.Close()
	tcp.Close()
}

func (s *server) csrfSet(w http.ResponseWriter) string {
	tok, _ := randomToken()
	http.SetCookie(w, &http.Cookie{
		Name:     "macroos_csrf",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   1800,
	})
	return tok
}

func (s *server) csrfGet(r *http.Request) string {
	c, err := r.Cookie("macroos_csrf")
	if err != nil {
		return ""
	}
	return c.Value
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func mustSub(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		log.Fatalf("embed sub %s: %v", dir, err)
	}
	return sub
}
