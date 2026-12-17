package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

// useLogger points slog.Default at a JSON buffer for one test.
// Tests here must not run in parallel: the default logger is global.
func useLogger(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func backend(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Info is absent when the logging middleware skips a disabled level.
		if info := mwctx.From(r.Context()); info != nil {
			info.SetBackend("http://backend-1:5678")
			info.RequestID = "req-42"
		}
		w.WriteHeader(status)
	})
}

func TestLogging_OneLinePerRequest(t *testing.T) {
	buf := useLogger(t, slog.LevelInfo)
	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/orders?id=1", nil)
	req.RemoteAddr = "10.0.0.7:5555"
	mw(backend(http.StatusCreated)).ServeHTTP(httptest.NewRecorder(), req)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1:\n%s", len(lines), buf.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("log line is not JSON: %v", err)
	}
	for k, want := range map[string]any{
		"level":      "INFO",
		"msg":        "request completed",
		"method":     "POST",
		"path":       "/api/orders",
		"status":     float64(http.StatusCreated),
		"backend":    "http://backend-1:5678",
		"remote":     "10.0.0.7:5555",
		"request_id": "req-42",
	} {
		if rec[k] != want {
			t.Errorf("%s = %v, want %v", k, rec[k], want)
		}
	}
	if d, ok := rec["duration_ms"].(float64); !ok || d < 0 {
		t.Errorf("duration_ms = %v, want a non-negative number", rec["duration_ms"])
	}
}

func TestLogging_LevelBelowLoggerIsSilent(t *testing.T) {
	buf := useLogger(t, slog.LevelInfo)
	mw, err := New(map[string]any{"level": "debug"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	rr := httptest.NewRecorder()
	mw(backend(http.StatusOK)).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if buf.Len() != 0 {
		t.Fatalf("expected no log output, got:\n%s", buf.String())
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
}

func TestLogging_ConfigErrors(t *testing.T) {
	for name, cfg := range map[string]map[string]any{
		"bad level":   {"level": "loud"},
		"unknown key": {"lvl": "info"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}
}

func TestLogging_Registered(t *testing.T) {
	if !middleware.Has("logging") {
		t.Fatal(`"logging" is not registered`)
	}
}
