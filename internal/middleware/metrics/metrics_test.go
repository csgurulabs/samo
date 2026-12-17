package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
	"github.com/csgurulabs/samo/internal/telemetry/metrics"
)

// useRegistry installs a fresh default recorder for one test.
// Tests here must not run in parallel: the default recorder is global.
func useRegistry(t *testing.T) *metrics.Registry {
	t.Helper()
	reg := metrics.New(func() []metrics.PoolEntry { return nil })
	prev := metrics.Default()
	metrics.SetDefault(reg.Recorder())
	t.Cleanup(func() { metrics.SetDefault(prev) })
	return reg
}

func scrape(t *testing.T, reg *metrics.Registry) string {
	t.Helper()
	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rr.Body.String()
}

func TestMetrics_RecordsBackendMethodStatus(t *testing.T) {
	reg := useRegistry(t)
	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mwctx.From(r.Context()).SetBackend("http://b1:5678")
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 3; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}

	body := scrape(t, reg)
	for _, want := range []string{
		`samo_requests_total{backend="http://b1:5678",method="GET",status="200"} 3`,
		`samo_request_duration_seconds_count{backend="http://b1:5678",method="GET"} 3`,
		`samo_requests_in_flight 0`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

func TestMetrics_NoBackendLabel(t *testing.T) {
	reg := useRegistry(t)
	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no backends", http.StatusServiceUnavailable)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	want := `samo_requests_total{backend="none",method="GET",status="503"} 1`
	if body := scrape(t, reg); !strings.Contains(body, want) {
		t.Fatalf("metrics missing %q:\n%s", want, body)
	}
}

func TestMetrics_InFlightDuringRequest(t *testing.T) {
	reg := useRegistry(t)
	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	var during string
	h := mw(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		during = scrape(t, reg)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !strings.Contains(during, "samo_requests_in_flight 1") {
		t.Fatalf("in-flight gauge during request:\n%s", during)
	}
	if after := scrape(t, reg); !strings.Contains(after, "samo_requests_in_flight 0") {
		t.Fatalf("in-flight gauge after request:\n%s", after)
	}
}

func TestMetrics_NilRecorderIsNoop(t *testing.T) {
	prev := metrics.Default()
	metrics.SetDefault(nil)
	t.Cleanup(func() { metrics.SetDefault(prev) })

	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	rr := httptest.NewRecorder()
	mw(http.NotFoundHandler()).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}

func TestMetrics_RejectsOptions(t *testing.T) {
	if _, err := New(map[string]any{"buckets": 5}); err == nil {
		t.Fatal("New() error = nil, want unknown key error")
	}
	if !middleware.Has("metrics") {
		t.Fatal(`"metrics" is not registered`)
	}
}
