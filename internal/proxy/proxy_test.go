package proxy

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/csgurulabs/samo/internal/backend"
	"github.com/csgurulabs/samo/internal/balancer"
	"github.com/csgurulabs/samo/internal/config"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

func TestHandler_ForwardsToBackend(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "backend-0")
	}))
	t.Cleanup(upstream.Close)

	handler := handlerForBalancer(
		balancer.NewRoundRobin(mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	if rr.Body.String() != "backend-0" {
		t.Fatalf("body = %q, want %q", rr.Body.String(), "backend-0")
	}
}

func TestHandler_DistributesAcrossBackends(t *testing.T) {
	t.Parallel()

	servers := make([]*httptest.Server, 0, 3)
	for i := 0; i < 3; i++ {
		i := i
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "backend-"+string(rune('0'+i)))
		}))
		servers = append(servers, server)
		t.Cleanup(server.Close)
	}

	cfgs := make([]config.BackendConfig, 0, len(servers))
	for _, server := range servers {
		cfgs = append(cfgs, config.BackendConfig{URL: server.URL, Weight: 1})
	}

	handler := handlerForBalancer(
		balancer.NewRoundRobin(mustPool(t, cfgs, io.Discard)),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	counts := make(map[string]int)

	for i := 0; i < 300; i++ {
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
		}

		counts[strings.TrimSpace(rr.Body.String())]++
	}

	assertRange(t, counts["backend-0"], 90, 110, "backend-0")
	assertRange(t, counts["backend-1"], 90, 110, "backend-1")
	assertRange(t, counts["backend-2"], 90, 110, "backend-2")
}

func TestHandler_NoAliveBackends(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
	}, io.Discard)
	for _, be := range pool.Snapshot() {
		be.SetAlive(false)
	}

	handler := handlerForBalancer(balancer.NewRoundRobin(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusServiceUnavailable)
	}

	if rr.Header().Get("Retry-After") != "5" {
		t.Fatalf("Retry-After = %q, want %q", rr.Header().Get("Retry-After"), "5")
	}

	if !strings.Contains(rr.Body.String(), "no backends available") {
		t.Fatalf("body = %q, want substring %q", rr.Body.String(), "no backends available")
	}
}

func TestHandler_ReturnsToClient5xxFromBackend(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "upstream 500", http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)

	handler := handlerForBalancer(
		balancer.NewRoundRobin(mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}

	if !strings.Contains(rr.Body.String(), "upstream 500") {
		t.Fatalf("body = %q, want substring %q", rr.Body.String(), "upstream 500")
	}
}

func TestHandler_BackendUnreachable_ReturnsBadGateway(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := handlerForBalancer(
		balancer.NewRoundRobin(mustPool(t, []config.BackendConfig{{URL: "http://127.0.0.1:1", Weight: 1}}, &logs)),
		logger,
	)
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadGateway)
	}

	if !strings.Contains(logs.String(), "upstream error") {
		t.Fatalf("logs = %q, want substring %q", logs.String(), "upstream error")
	}
}

func TestUpstreamErrorHandler_WritesBadGateway(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := UpstreamErrorHandler(logger)
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()

	handler(rr, req, errors.New("boom"))

	if rr.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadGateway)
	}

	if !strings.Contains(rr.Body.String(), "bad gateway") {
		t.Fatalf("body = %q, want substring %q", rr.Body.String(), "bad gateway")
	}
}

func TestHandler_TracksActiveConns(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)
	handler := handlerForBalancer(
		balancer.NewRoundRobin(pool),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	var wg sync.WaitGroup
	start := make(chan struct{})
	done := make(chan struct{})
	var maxConns atomic.Int64

	go func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if got := pool.Snapshot()[0].Conns(); got > maxConns.Load() {
					maxConns.Store(got)
				}
			}
		}
	}()

	for i := 0; i < 10; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
			}
		}()
	}

	close(start)
	wg.Wait()
	close(done)

	if got := maxConns.Load(); got < 2 {
		t.Fatalf("max Conns() = %d, want >= %d", got, 2)
	}

	if got := pool.Snapshot()[0].Conns(); got != 0 {
		t.Fatalf("final Conns() = %d, want %d", got, 0)
	}
}

func TestHandler_ReportsBackendToMiddlewares(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)
	handler := handlerForBalancer(balancer.NewRoundRobin(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))

	rr := httptest.NewRecorder()
	w, req, info := mwctx.Ensure(rr, httptest.NewRequest(http.MethodGet, "http://example.com/", nil))
	handler.ServeHTTP(w, req)

	if info.Backend != upstream.URL {
		t.Fatalf("Info.Backend = %q, want %q", info.Backend, upstream.URL)
	}
	if info.Status() != http.StatusAccepted {
		t.Fatalf("Info.Status() = %d, want %d", info.Status(), http.StatusAccepted)
	}
}

func TestHandler_WorksWithoutMiddlewareContext(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)
	handler := handlerForBalancer(balancer.NewRoundRobin(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "http://example.com/", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
}

func mustPool(t *testing.T, cfgs []config.BackendConfig, logWriter io.Writer) *backend.Pool {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(logWriter, nil))
	pool, err := backend.NewPool(cfgs, UpstreamErrorHandler(logger), config.PassiveHealthConfig{}, nil, nil)
	if err != nil {
		t.Fatalf("backend.NewPool() error = %v", err)
	}

	return pool
}

func handlerForBalancer(b balancer.Balancer, logger *slog.Logger) http.Handler {
	return Handler(func() balancer.Balancer { return b }, logger)
}

func assertRange(t *testing.T, got, minValue, maxValue int, label string) {
	t.Helper()

	if got < minValue || got > maxValue {
		t.Fatalf("%s count = %d, want in [%d, %d]", label, got, minValue, maxValue)
	}
}
