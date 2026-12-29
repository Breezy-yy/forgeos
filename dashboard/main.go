package main

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Addr        string
	HashFile    string
	VNC         string
	GPUTopBin   string
	SessionTTL  time.Duration
	InitialHash string
	InitialFile string
}

func main() {
	hashCmd := flag.NewFlagSet("hash-password", flag.ExitOnError)
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		hashCmd.Parse(os.Args[2:])
		runHashPassword()
		return
	}

	var (
		addr        = flag.String("addr", "0.0.0.0:4444", "listen address")
		hashFile    = flag.String("hash-file", envOr("MACRO_HASH_FILE", "/etc/macro/dashboard.pw"), "path to the Argon2id password hash")
		vnc         = flag.String("vnc", envOr("MACRO_VNC", "127.0.0.1:5900"), "VNC server address; empty disables the keepalive and screen proxy")
		gpuTopBin   = flag.String("gpu-top-bin", "intel_gpu_top", "path to intel_gpu_top (empty disables GPU busy sampling)")
		ttlHours    = flag.Int("session-ttl-hours", 24, "browser session lifetime in hours")
		initialHash = flag.String("initial-hash-file", "/run/macro/dashboard.pw", "where to write a generated hash when none is configured")
		initialFile = flag.String("initial-password-file", "/var/lib/macro/dashboard-initial-password", "where to write the generated plaintext password once")
	)
	flag.Parse()

	cfg := Config{
		Addr:        *addr,
		HashFile:    *hashFile,
		VNC:         *vnc,
		GPUTopBin:   *gpuTopBin,
		SessionTTL:  time.Duration(*ttlHours) * time.Hour,
		InitialHash: *initialHash,
		InitialFile: *initialFile,
	}

	hash, err := loadOrCreateHash(cfg)
	if err != nil {
		log.Fatalf("password: %v", err)
	}

	srv := newServer(cfg, hash)
	log.Printf("macro dashboard listening on %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server: %v", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadOrCreateHash returns the configured password hash, generating a random
// initial password when no hash is configured and a writable location exists.
func loadOrCreateHash(cfg Config) (string, error) {
	if data, err := os.ReadFile(cfg.HashFile); err == nil {
		h := strings.TrimSpace(string(data))
		if h != "" {
			return h, nil
		}
	}
	if pw := os.Getenv("DASHBOARD_PASSWORD"); pw != "" {
		return HashPassword(pw)
	}
	if cfg.InitialHash == "" || cfg.InitialFile == "" {
		return "", fmt.Errorf("no password configured: set %s, DASHBOARD_PASSWORD, or --hash-file", cfg.HashFile)
	}

	pw, err := randomPassword()
	if err != nil {
		return "", err
	}
	hash, err := HashPassword(pw)
	if err != nil {
		return "", err
	}
	if dir := filepath.Dir(cfg.InitialHash); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(cfg.InitialHash, []byte(hash+"\n"), 0o640); err != nil {
		return "", err
	}
	if dir := filepath.Dir(cfg.InitialFile); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(cfg.InitialFile, []byte(pw+"\n"), 0o600); err != nil {
		return "", err
	}
	log.Printf("no password configured: generated an initial password at %s", cfg.InitialFile)
	return hash, nil
}

func randomPassword() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func runHashPassword() {
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		log.Fatal("no password on stdin")
	}
	pw := sc.Text()
	h, err := HashPassword(pw)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(h)
}
