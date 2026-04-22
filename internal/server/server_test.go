package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/techgurulabs/samo/internal/config"
)

var nopHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "nop", http.StatusNotImplemented)
})

func TestHealthHandler_GET(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()

	HealthHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var payload map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if got := payload["status"]; got != "ok" {
		t.Fatalf("status = %q, want %q", got, "ok")
	}
}

func TestHealthHandler_POST_MethodNotAllowed(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rr := httptest.NewRecorder()

	HealthHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

func TestServer_Run_ShutdownOnContextCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	srv := New(testServerConfig("127.0.0.1:0"), slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)

	go func() {
		errCh <- srv.Run(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s")
	}
}

func TestServer_Run_PortAlreadyInUse(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := New(testServerConfig(ln.Addr().String()), slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)
	if err := srv.Run(ctx); err == nil {
		t.Fatal("Run() error = nil, want non-nil")
	}
}

func TestServer_RoutesHealthzLocally_NotToProxy(t *testing.T) {
	t.Parallel()

	var proxyCalls atomic.Int64
	proxyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		http.Error(w, "proxied", http.StatusTeapot)
	})

	srv := New(testServerConfig("127.0.0.1:0"), slog.New(slog.NewJSONHandler(io.Discard, nil)), proxyHandler)
	ts := httptest.NewServer(srv.srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz error = %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if string(body) != `{"status":"ok"}` {
		t.Fatalf("GET /healthz body = %q, want %q", string(body), `{"status":"ok"}`)
	}

	if got := proxyCalls.Load(); got != 0 {
		t.Fatalf("proxy call count after GET /healthz = %d, want %d", got, 0)
	}

	resp, err = http.Get(ts.URL + "/anything/else")
	if err != nil {
		t.Fatalf("GET /anything/else error = %v", err)
	}
	resp.Body.Close()

	if got := proxyCalls.Load(); got != 1 {
		t.Fatalf("proxy call count after GET /anything/else = %d, want %d", got, 1)
	}

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/healthz", nil)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /healthz error = %v", err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
	}

	if got := proxyCalls.Load(); got != 1 {
		t.Fatalf("proxy call count after POST /healthz = %d, want %d", got, 1)
	}
}

func testServerConfig(listen string) config.ServerConfig {
	cfg := config.Defaults().Server
	cfg.Listen = listen
	return cfg
}
