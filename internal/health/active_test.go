package health

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/proxy"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

func TestActiveChecker_Disabled_NoGoroutines(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}})
	checker := NewActiveChecker(config.ActiveHealthConfig{Enabled: false}, pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		checker.Wait()
	}()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Wait() did not return for disabled checker")
	}
}

func TestActiveChecker_FlipsBackendUnhealthyAfterThreshold(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			http.Error(w, "unhealthy", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)
	waitForCondition(t, func() bool {
		return !pool.Snapshot()[0].Alive()
	})
	cancel()
	checker.Wait()
}

func TestActiveChecker_FlipsBackendHealthyAfterRecovery(t *testing.T) {
	t.Parallel()

	var unhealthy atomic.Bool
	unhealthy.Store(true)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" && unhealthy.Load() {
			http.Error(w, "unhealthy", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)
	waitForCondition(t, func() bool {
		return !pool.Snapshot()[0].Alive()
	})

	unhealthy.Store(false)
	waitForCondition(t, func() bool {
		return pool.Snapshot()[0].Alive()
	})
	cancel()
	checker.Wait()
}

func TestActiveChecker_StopsOnCtxCancel(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	checker.Start(ctx)
	time.Sleep(50 * time.Millisecond)
	cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		checker.Wait()
	}()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Wait() did not return after cancel")
	}
}

func TestActiveChecker_HandlesNetworkError(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{{URL: "http://127.0.0.1:1", Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)
	waitForCondition(t, func() bool {
		return !pool.Snapshot()[0].Alive()
	})
	cancel()
	checker.Wait()
}

func TestActiveChecker_HandlesTimeout(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)
	waitForCondition(t, func() bool {
		return !pool.Snapshot()[0].Alive()
	})
	cancel()
	checker.Wait()
}

func TestActiveChecker_RecordsHealthCheckMetric(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	reg := metrics.New(func() []metrics.PoolEntry { return nil })
	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}})
	checker := NewActiveChecker(testActiveConfig(), pool, discardLogger(), reg.Recorder())

	ctx, cancel := context.WithCancel(context.Background())
	checker.Start(ctx)
	waitForCondition(t, func() bool {
		return strings.Contains(scrapeHealthMetrics(t, reg), `samo_healthcheck_total{backend="`+upstream.URL+`",result="pass"}`)
	})
	cancel()
	checker.Wait()
}

func mustPool(t *testing.T, cfgs []config.BackendConfig) *backend.Pool {
	t.Helper()

	pool, err := backend.NewPool(cfgs, proxy.UpstreamErrorHandler(discardLogger()), config.PassiveHealthConfig{}, discardLogger(), nil)
	if err != nil {
		t.Fatalf("backend.NewPool() error = %v", err)
	}

	return pool
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func scrapeHealthMetrics(t *testing.T, reg *metrics.Registry) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want %d", rr.Code, http.StatusOK)
	}
	return rr.Body.String()
}

func testActiveConfig() config.ActiveHealthConfig {
	return config.ActiveHealthConfig{
		Enabled:            true,
		Path:               "/healthz",
		Interval:           30 * time.Millisecond,
		Timeout:            10 * time.Millisecond,
		HealthyThreshold:   2,
		UnhealthyThreshold: 3,
		ExpectedStatus:     http.StatusOK,
	}
}

func waitForCondition(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("condition not reached before timeout")
}
