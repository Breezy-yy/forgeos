package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T, vnc string) *httptest.Server {
	t.Helper()
	hash, err := HashPassword("test-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	s := newServer(Config{
		Addr:       "127.0.0.1:0",
		VNC:        vnc,
		SessionTTL: time.Minute,
	}, hash)
	ts := httptest.NewServer(s.mux)
	t.Cleanup(ts.Close)
	return ts
}

func loginClient(t *testing.T, base, password string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Jar: jar}

	// GET /login to obtain the CSRF cookie.
	res, err := c.Get(base + "/login")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), "_csrf") {
		t.Fatalf("login page status=%d", res.StatusCode)
	}
	var csrf string
	for _, ck := range jar.Cookies(mustURL(base)) {
		if ck.Name == "macroos_csrf" {
			csrf = ck.Value
		}
	}
	if csrf == "" {
		t.Fatal("no csrf cookie set")
	}

	form := url.Values{"_csrf": {csrf}, "password": {password}}
	res, err = c.PostForm(base+"/login", form)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()

	var authed bool
	for _, ck := range jar.Cookies(mustURL(base)) {
		if ck.Name == "macroos_session" {
			authed = true
		}
	}
	if !authed {
		t.Fatal("login did not set a session cookie")
	}
	return c
}

func mustURL(base string) *url.URL {
	u, _ := url.Parse(base)
	return u
}

func TestUnauthenticatedRedirect(t *testing.T) {
	ts := newTestServer(t, "")
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status=%d want 302", res.StatusCode)
	}
	loc := res.Header.Get("Location")
	if !strings.HasSuffix(loc, "/login") {
		t.Fatalf("location=%q", loc)
	}
}

func TestUnauthenticatedStats401(t *testing.T) {
	ts := newTestServer(t, "")
	res, err := http.Get(ts.URL + "/api/stats")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", res.StatusCode)
	}
}

func TestLoginFlowAndStats(t *testing.T) {
	ts := newTestServer(t, "")
	c := loginClient(t, ts.URL, "test-password")

	res, err := c.Get(ts.URL + "/api/stats")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("stats status=%d want 200", res.StatusCode)
	}
	var st Stats
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if st.MemTotalKB == 0 && st.MemUsedKB == 0 && st.UptimeSec == 0 {
		// On a real Linux host meminfo should be populated; only fail if the
		// whole payload is empty, which would indicate a JSON shape bug.
		t.Fatalf("stats payload looks empty: %+v", st)
	}
}

func TestWrongPasswordRejected(t *testing.T) {
	ts := newTestServer(t, "")
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ := c.Get(ts.URL + "/login")
	res.Body.Close()
	var csrf string
	for _, ck := range jar.Cookies(mustURL(ts.URL)) {
		if ck.Name == "macroos_csrf" {
			csrf = ck.Value
		}
	}
	form := url.Values{"_csrf": {csrf}, "password": {"wrong"}}
	res, _ = c.PostForm(ts.URL+"/login", form)
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status=%d want 302", res.StatusCode)
	}
	if loc := res.Header.Get("Location"); !strings.Contains(loc, "e=bad") {
		t.Fatalf("location=%q want e=bad", loc)
	}
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t, "")
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("healthz status=%d", res.StatusCode)
	}
}

func TestUIPagesContainFixes(t *testing.T) {
	ts := newTestServer(t, "")

	// Login page must have a show-password toggle before/while typing.
	res, err := http.Get(ts.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	_, _ = io.Copy(&sb, res.Body)
	res.Body.Close()
	login := sb.String()
	for _, want := range []string{`id="toggle-password"`, `id="password"`, `aria-label="Show password"`} {
		if !strings.Contains(login, want) {
			t.Fatalf("login page missing %q", want)
		}
	}

	// Dashboard must have the fullscreen-capable VNC iframe, quick keys and
	// the teardown hook id.
	c := loginClient(t, ts.URL, "test-password")
	res, err = c.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	sb.Reset()
	_, _ = io.Copy(&sb, res.Body)
	res.Body.Close()
	index := sb.String()
	for _, want := range []string{`id="vnc-frame"`, `allowfullscreen`, `data-combo="shift"`, `data-combo="shift+f5"`, `id="cpu-value"`, `id="temp-value"`} {
		if !strings.Contains(index, want) {
			t.Fatalf("dashboard page missing %q", want)
		}
	}
}

func TestKeyEndpointUnauthorized(t *testing.T) {
	ts := newTestServer(t, "")
	res, err := http.Post(ts.URL+"/api/key", "application/x-www-form-urlencoded", strings.NewReader("combo=shift"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", res.StatusCode)
	}
}

func TestKeyEndpointBadCombo(t *testing.T) {
	ts := newTestServer(t, "")
	c := loginClient(t, ts.URL, "test-password")
	res, err := c.Post(ts.URL+"/api/key", "application/x-www-form-urlencoded", strings.NewReader("combo=nonsense"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", res.StatusCode)
	}
}
