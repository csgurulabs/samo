//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestReload_AddsBackend(t *testing.T) {
	var firstCount atomic.Int64
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		firstCount.Add(1)
		_, _ = w.Write([]byte("first"))
	}))
	t.Cleanup(first.Close)

	var secondCount atomic.Int64
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		secondCount.Add(1)
		_, _ = w.Write([]byte("second"))
	}))
	t.Cleanup(second.Close)

	addr := freeAddr(t)
	p := startSamoProcess(t, reloadConfig(addr, []string{first.URL}, "info"))
	p.waitReady(t, "http", http.DefaultClient)

	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 10; i++ {
		requestBody(t, client, "http://"+p.listenAddr+"/")
	}

	if err := os.WriteFile(p.configPath, []byte(reloadConfig(addr, []string{first.URL, second.URL}, "info")), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := p.signal(syscall.SIGHUP); err != nil {
		t.Fatalf("SIGHUP error = %v", err)
	}

	waitUntil(t, func() bool {
		for i := 0; i < 4; i++ {
			requestBody(t, client, "http://"+p.listenAddr+"/")
		}
		return secondCount.Load() > 0
	})

	_, metrics := requestBody(t, client, "http://"+p.listenAddr+"/metrics")
	if !strings.Contains(metrics, `samo_config_reload_total{status="success"} 1`) {
		t.Fatalf("success reload metric missing\n%s", metrics)
	}
}

func TestReload_BadConfig_KeepsOld(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(backend.Close)

	addr := freeAddr(t)
	p := startSamoProcess(t, reloadConfig(addr, []string{backend.URL}, "info"))
	p.waitReady(t, "http", http.DefaultClient)

	if err := os.WriteFile(p.configPath, []byte("garbage: ["), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := p.signal(syscall.SIGHUP); err != nil {
		t.Fatalf("SIGHUP error = %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	client := &http.Client{Timeout: 2 * time.Second}
	status, _ := requestBody(t, client, "http://"+p.listenAddr+"/")
	if status != http.StatusOK {
		t.Fatalf("status after bad reload = %d, want %d", status, http.StatusOK)
	}
	_, metrics := requestBody(t, client, "http://"+p.listenAddr+"/metrics")
	if !strings.Contains(metrics, `samo_config_reload_total{status="fail"} 1`) {
		t.Fatalf("fail reload metric missing\n%s", metrics)
	}
}

func reloadConfig(addr string, backendURLs []string, level string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
telemetry:
  log:
    level: %s
    format: json
  metrics:
    enabled: true
    path: /metrics
health:
  active:
    enabled: false
  passive:
    enabled: false
backends:
`, addr, level))
	for _, url := range backendURLs {
		b.WriteString(fmt.Sprintf("  - url: %q\n", url))
	}
	return b.String()
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("condition not reached before timeout")
}
