//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHealthIntegration(t *testing.T) {
	t.Run("active quarantines dead backend", func(t *testing.T) {
		var unhealthy atomic.Bool
		unhealthy.Store(true)
		var counts [3]atomic.Int64
		backends := healthBackends(t, &counts, &unhealthy)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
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
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		time.Sleep(3500 * time.Millisecond)

		client := &http.Client{Timeout: 2 * time.Second}
		for i := 0; i < 30; i++ {
			_, body := requestBody(t, client, "http://"+listenAddr+"/")
			if body == "backend-0" {
				t.Fatalf("dead backend still received traffic after quarantine")
			}
		}
	})

	t.Run("active restores recovered backend", func(t *testing.T) {
		var unhealthy atomic.Bool
		unhealthy.Store(true)
		var counts [3]atomic.Int64
		backends := healthBackends(t, &counts, &unhealthy)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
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
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		time.Sleep(3500 * time.Millisecond)
		unhealthy.Store(false)
		time.Sleep(2500 * time.Millisecond)

		client := &http.Client{Timeout: 2 * time.Second}
		seenRecovered := false
		for i := 0; i < 30; i++ {
			_, body := requestBody(t, client, "http://"+listenAddr+"/")
			if body == "backend-0" {
				seenRecovered = true
				break
			}
		}

		if !seenRecovered {
			t.Fatal("recovered backend did not receive traffic after restoration")
		}
	})

	t.Run("passive ejects on 5xx and restores after deadline", func(t *testing.T) {
		var counts [3]atomic.Int64
		backends := passiveBackends(t, &counts)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
backends:
  - url: "%s"
  - url: "%s"
  - url: "%s"
health:
  active:
    enabled: false
  passive:
    enabled: true
    window_size: 10
    min_samples: 5
    threshold: 0.5
    ejection_duration: 2s
telemetry:
  log:
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		client := &http.Client{Timeout: 2 * time.Second}
		for i := 0; i < 20; i++ {
			requestBody(t, client, "http://"+listenAddr+"/")
		}

		ejectedAt := counts[0].Load()
		for i := 0; i < 15; i++ {
			requestBody(t, client, "http://"+listenAddr+"/")
		}

		if got := counts[0].Load(); got != ejectedAt {
			t.Fatalf("backend-0 count after passive ejection = %d, want %d", got, ejectedAt)
		}

		time.Sleep(2500 * time.Millisecond)
		requestBody(t, client, "http://"+listenAddr+"/")
		for i := 0; i < 20; i++ {
			requestBody(t, client, "http://"+listenAddr+"/")
		}

		if got := counts[0].Load(); got <= ejectedAt {
			t.Fatalf("backend-0 did not receive traffic after passive restore; count = %d, ejectedAt = %d", got, ejectedAt)
		}
	})
}

func healthBackends(t *testing.T, counts *[3]atomic.Int64, unhealthy *atomic.Bool) []*httptest.Server {
	t.Helper()

	backends := make([]*httptest.Server, 3)
	for i := 0; i < 3; i++ {
		i := i
		backends[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" && i == 0 && unhealthy.Load() {
				http.Error(w, "unhealthy", http.StatusInternalServerError)
				return
			}

			if r.URL.Path == "/healthz" {
				w.WriteHeader(http.StatusOK)
				return
			}

			counts[i].Add(1)
			fmt.Fprintf(w, "backend-%d", i)
		}))
		t.Cleanup(backends[i].Close)
	}

	return backends
}

func passiveBackends(t *testing.T, counts *[3]atomic.Int64) []*httptest.Server {
	t.Helper()

	backends := make([]*httptest.Server, 3)
	for i := 0; i < 3; i++ {
		i := i
		backends[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				w.WriteHeader(http.StatusOK)
				return
			}

			counts[i].Add(1)
			if i == 0 {
				http.Error(w, "backend-0", http.StatusInternalServerError)
				return
			}

			fmt.Fprintf(w, "backend-%d", i)
		}))
		t.Cleanup(backends[i].Close)
	}

	return backends
}
