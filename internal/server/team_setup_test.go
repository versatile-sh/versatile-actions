package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestServerSetupModeServesOnlySetup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(cfg, []byte("listen: 127.0.0.1:0\npublic_url: https://m.example.org\norg: acme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut syncBuffer
	done := make(chan int, 1)
	go func() { done <- MainServer(ctx, []string{"--config", cfg, "--setup"}, &out, &errOut) }()

	var addr, token string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && (addr == "" || token == "") {
		if m := regexp.MustCompile(`listening on (127\.0\.0\.1:\d+)`).FindStringSubmatch(errOut.String()); m != nil {
			addr = m[1]
		}
		if m := regexp.MustCompile(`/setup\?token=(\S+)`).FindStringSubmatch(errOut.String()); m != nil {
			token = m[1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	if addr == "" || token == "" {
		t.Fatalf("setup mode did not announce itself: %s", errOut.String())
	}
	get := func(path string) (int, string) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+path, nil)
		req.Header.Set("Accept", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp.StatusCode, buf.String()
	}
	code, body := get("/setup?token=" + token)
	var status map[string]any
	if err := json.Unmarshal([]byte(body), &status); err != nil || code != http.StatusOK || status["state"] != "needs_app" {
		t.Fatalf("setup status: %d %s", code, body)
	}
	if code, _ := get("/api/config"); code != http.StatusNotFound {
		t.Fatalf("the product API must not run in setup mode: %d", code)
	}
	cancel()
	if got := <-done; got != 0 {
		t.Fatalf("exit %d: %s", got, errOut.String())
	}
}

func TestServerSetupRefusedWhenConfigured(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "server.yaml")
	body := "public_url: https://m.example.org\norg: acme\ngithub:\n  client_id: Iv1.abc\n"
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut syncBuffer
	if got := MainServer(context.Background(), []string{"--config", cfg, "--setup"}, &out, &errOut); got != 2 || !strings.Contains(errOut.String(), "already configured") {
		t.Fatalf("exit %d: %s", got, errOut.String())
	}
}
