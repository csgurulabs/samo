package proxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/techgurulabs/samo/internal/balancer"
	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

func TestStatusRecorder_DefaultsTo200(t *testing.T) {
	t.Parallel()

	sr := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
	if got := sr.Status(); got != http.StatusOK {
		t.Fatalf("Status() = %d, want %d", got, http.StatusOK)
	}
}

func TestStatusRecorder_FirstWriteHeaderWins(t *testing.T) {
	t.Parallel()

	sr := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
	sr.WriteHeader(http.StatusCreated)
	sr.WriteHeader(http.StatusInternalServerError)

	if got := sr.Status(); got != http.StatusCreated {
		t.Fatalf("Status() = %d, want %d", got, http.StatusCreated)
	}
}

func TestStatusRecorder_ForwardsToUnderlying(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rr}
	sr.WriteHeader(http.StatusAccepted)

	if rr.Code != http.StatusAccepted {
		t.Fatalf("underlying status = %d, want %d", rr.Code, http.StatusAccepted)
	}
}

func TestHandler_RecordsRequestMetric(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(upstream.Close)

	reg := metrics.New(func() []metrics.PoolEntry { return nil })
	pool := mustPool(t, []config.BackendConfig{{URL: upstream.URL, Weight: 1}}, io.Discard)
	bal := balancer.NewRoundRobin(pool)
	handler := Handler(func() balancer.Balancer { return bal }, slog.New(slog.NewTextHandler(io.Discard, nil)), reg.Recorder())

	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	body := scrapeMetrics(t, reg)
	if !strings.Contains(body, `samo_requests_total{backend="`+upstream.URL+`",method="GET",status="200"} 1`) {
		t.Fatalf("request counter not found in metrics:\n%s", body)
	}
	if !strings.Contains(body, `samo_request_duration_seconds_count{backend="`+upstream.URL+`",method="GET"} 1`) {
		t.Fatalf("request duration count not found in metrics:\n%s", body)
	}
}

func scrapeMetrics(t *testing.T, reg *metrics.Registry) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want %d", rr.Code, http.StatusOK)
	}
	return rr.Body.String()
}
