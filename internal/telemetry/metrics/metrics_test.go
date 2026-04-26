package metrics

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRecorder_NilSafe(t *testing.T) {
	t.Parallel()

	var r *Recorder
	r.ObserveRequest("backend", "GET", 200, time.Millisecond)
	r.ObserveHealthCheck("backend", true, time.Millisecond)
	r.ObserveReload(true)
	r.ObservePassiveEjection("backend")
	r.SetBuildInfo("test")
}

func TestRecorder_ObserveRequest(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry { return nil })
	reg.Recorder().ObserveRequest("http://127.0.0.1:10001", "GET", 200, 10*time.Millisecond)

	body := scrapeRegistry(t, reg)
	assertContains(t, body, `samo_requests_total{backend="http://127.0.0.1:10001",method="GET",status="200"} 1`)
	assertContains(t, body, `samo_request_duration_seconds_count{backend="http://127.0.0.1:10001",method="GET"} 1`)
}

func TestRecorder_ObserveHealthCheck_PassFail(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry { return nil })
	rec := reg.Recorder()
	rec.ObserveHealthCheck("backend-a", true, time.Millisecond)
	rec.ObserveHealthCheck("backend-a", false, time.Millisecond)

	body := scrapeRegistry(t, reg)
	assertContains(t, body, `samo_healthcheck_total{backend="backend-a",result="pass"} 1`)
	assertContains(t, body, `samo_healthcheck_total{backend="backend-a",result="fail"} 1`)
}

func TestRecorder_ObserveReload_SuccessFail(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry { return nil })
	reg.Recorder().ObserveReload(true)
	reg.Recorder().ObserveReload(false)

	body := scrapeRegistry(t, reg)
	assertContains(t, body, `samo_config_reload_total{status="success"} 1`)
	assertContains(t, body, `samo_config_reload_total{status="fail"} 1`)
}

func TestRecorder_ObservePassiveEjection(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry { return nil })
	reg.Recorder().ObservePassiveEjection("backend-a")

	body := scrapeRegistry(t, reg)
	assertContains(t, body, `samo_passive_ejections_total{backend="backend-a"} 1`)
}

func TestPoolCollector_EmitsAlivenessAndConns(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry {
		return []PoolEntry{
			{URL: "backend-a", Alive: true, Conns: 2},
			{URL: "backend-b", Alive: false, Conns: 0},
		}
	})

	body := scrapeRegistry(t, reg)
	assertContains(t, body, `samo_backend_up{backend="backend-a"} 1`)
	assertContains(t, body, `samo_backend_up{backend="backend-b"} 0`)
	assertContains(t, body, `samo_active_connections{backend="backend-a"} 2`)
}

func TestRegistry_HandlerServesMetrics(t *testing.T) {
	t.Parallel()

	reg := New(func() []PoolEntry { return nil })
	reg.Recorder().ObserveRequest("backend-a", "GET", http.StatusOK, time.Millisecond)
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()

	reg.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := rr.Header().Get("Content-Type"); !strings.Contains(got, "text/plain") {
		t.Fatalf("Content-Type = %q, want text/plain", got)
	}
	assertContains(t, rr.Body.String(), "samo_requests_total")
}

func TestStatusString_Caches(t *testing.T) {
	t.Parallel()

	for _, status := range []int{200, 502, 503} {
		if got := statusString(status); got != strconv.Itoa(status) {
			t.Fatalf("statusString(%d) = %q", status, got)
		}
	}
}

func scrapeRegistry(t *testing.T, reg *Registry) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	return rr.Body.String()
}

func assertContains(t *testing.T, body, substr string) {
	t.Helper()

	if !strings.Contains(body, substr) {
		t.Fatalf("body missing %q\n%s", substr, body)
	}
}
