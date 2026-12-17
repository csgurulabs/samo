package recovery

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/csgurulabs/samo/internal/middleware"
)

// Tests here must not run in parallel: they swap slog.Default.
func useLogger(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func mustNew(t *testing.T) middleware.Middleware {
	t.Helper()
	mw, err := New(nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return mw
}

func TestRecovery_PanicBecomes500(t *testing.T) {
	logs := useLogger(t)
	h := mustNew(t)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("nil map write")
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
	for _, want := range []string{`"msg":"panic recovered"`, `"panic":"nil map write"`, `"path":"/boom"`, `"stack":`} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("log missing %s:\n%s", want, logs.String())
		}
	}
}

func TestRecovery_PanicAfterHeaderKeepsStatus(t *testing.T) {
	useLogger(t)
	h := mustNew(t)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		panic("late")
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if rr.Code != http.StatusOK || rr.Body.String() != "partial" {
		t.Fatalf("got %d %q, want 200 %q (no second header or body)", rr.Code, rr.Body.String(), "partial")
	}
}

func TestRecovery_AbortHandlerPassesThrough(t *testing.T) {
	useLogger(t)
	h := mustNew(t)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Fatalf("recover() = %v, want http.ErrAbortHandler", v)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	t.Fatal("ServeHTTP returned, want the panic to propagate")
}

func TestRecovery_NoPanicUntouched(t *testing.T) {
	logs := useLogger(t)
	h := mustNew(t)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if rr.Code != http.StatusNoContent || logs.Len() != 0 {
		t.Fatalf("status=%d logs=%q, want 204 and no logs", rr.Code, logs.String())
	}
}

func TestRecovery_RejectsOptions(t *testing.T) {
	if _, err := New(map[string]any{"stack": false}); err == nil {
		t.Fatal("New() error = nil, want unknown key error")
	}
	if !middleware.Has("recovery") {
		t.Fatal(`"recovery" is not registered`)
	}
}
