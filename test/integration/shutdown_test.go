//go:build integration

package integration_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestShutdownIntegration(t *testing.T) {
	t.Run("drains inflight request", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/slow" {
				time.Sleep(500 * time.Millisecond)
				fmt.Fprint(w, "slow-done")
				return
			}

			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(backend.Close)

		p := startSamoProcess(t, fmt.Sprintf(`
server:
  listen: "%s"
  shutdown_timeout: 2s
balancer: roundrobin
backends:
  - url: "%s"
telemetry:
  log:
    level: info
    format: text
`, freeAddr(t), backend.URL))
		p.waitReady(t, "http", http.DefaultClient)

		type result struct {
			status int
			body   string
			err    error
		}
		resultCh := make(chan result, 1)
		go func() {
			resp, err := http.Get("http://" + p.listenAddr + "/slow")
			if err != nil {
				resultCh <- result{err: err}
				return
			}
			defer resp.Body.Close()

			bodyBytes, err := io.ReadAll(resp.Body)
			resultCh <- result{
				status: resp.StatusCode,
				body:   strings.TrimSpace(string(bodyBytes)),
				err:    err,
			}
		}()

		time.Sleep(100 * time.Millisecond)
		if err := p.signal(syscall.SIGTERM); err != nil {
			t.Fatalf("signal(SIGTERM) error = %v", err)
		}

		select {
		case got := <-resultCh:
			if got.err != nil {
				t.Fatalf("in-flight request error = %v", got.err)
			}
			if got.status != http.StatusOK {
				t.Fatalf("status = %d, want %d", got.status, http.StatusOK)
			}
			if got.body != "slow-done" {
				t.Fatalf("body = %q, want %q", got.body, "slow-done")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("in-flight request did not complete within 2s")
		}

		if err := p.wait(2 * time.Second); err != nil {
			t.Fatalf("Wait() error = %v", err)
		}
	})

	t.Run("closes health goroutines", func(t *testing.T) {
		backends := startIntegrationBackends(t, &[3]atomic.Int64{}, 0)

		p := startSamoProcess(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
backends:
  - url: "%s"
  - url: "%s"
  - url: "%s"
health:
  active:
    enabled: true
    path: /healthz
    interval: 1s
    timeout: 100ms
    healthy_threshold: 2
    unhealthy_threshold: 3
    expected_status: 200
  passive:
    enabled: true
    window_size: 20
    min_samples: 10
    threshold: 0.5
    ejection_duration: 30s
telemetry:
  log:
    level: info
    format: text
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		p.waitReady(t, "http", http.DefaultClient)

		time.Sleep(200 * time.Millisecond)
		if err := p.signal(syscall.SIGTERM); err != nil {
			t.Fatalf("signal(SIGTERM) error = %v", err)
		}

		if err := p.wait(1 * time.Second); err != nil {
			t.Fatalf("Wait() error = %v", err)
		}

		if !strings.Contains(p.stderr.String(), "active health checker stopped") {
			t.Fatalf("logs = %q, want substring %q", p.stderr.String(), "active health checker stopped")
		}
	})
}
