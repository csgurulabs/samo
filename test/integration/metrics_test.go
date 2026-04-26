//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetrics_EndpointReturns200_WithExpectedMetricFamilies(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(backend.Close)

	p := startSamoProcess(t, metricsConfig(freeAddr(t), backend.URL))
	p.waitReady(t, "http", http.DefaultClient)

	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 50; i++ {
		status, _ := requestBody(t, client, "http://"+p.listenAddr+"/")
		if status != http.StatusOK {
			t.Fatalf("request status = %d, want %d", status, http.StatusOK)
		}
	}
	time.Sleep(1200 * time.Millisecond)

	_, body := requestBody(t, client, "http://"+p.listenAddr+"/metrics")
	for _, name := range []string{
		"samo_requests_total",
		"samo_request_duration_seconds",
		"samo_backend_up",
		"samo_active_connections",
		"samo_healthcheck_total",
		"samo_healthcheck_duration_seconds",
		"samo_build_info",
	} {
		if !strings.Contains(body, name) {
			t.Fatalf("/metrics missing %s\n%s", name, body)
		}
	}
}

func TestMetrics_RequestCounterIncrements(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(backend.Close)

	p := startSamoProcess(t, metricsConfig(freeAddr(t), backend.URL))
	p.waitReady(t, "http", http.DefaultClient)

	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 100; i++ {
		status, _ := requestBody(t, client, "http://"+p.listenAddr+"/")
		if status != http.StatusOK {
			t.Fatalf("request status = %d, want %d", status, http.StatusOK)
		}
	}

	_, body := requestBody(t, client, "http://"+p.listenAddr+"/metrics")
	want := fmt.Sprintf(`samo_requests_total{backend="%s",method="GET",status="200"} 100`, backend.URL)
	if !strings.Contains(body, want) {
		t.Fatalf("counter missing %q\n%s", want, body)
	}
}

func metricsConfig(addr, backendURL string) string {
	return fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
backends:
  - url: "%s"
telemetry:
  log:
    level: warn
    format: json
  metrics:
    enabled: true
    path: /metrics
health:
  active:
    enabled: true
    path: /healthz
    interval: 1s
    timeout: 100ms
    healthy_threshold: 1
    unhealthy_threshold: 1
    expected_status: 200
  passive:
    enabled: false
`, addr, backendURL)
}
