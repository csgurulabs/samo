package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/csgurulabs/samo/internal/middleware"
)

func serve(h http.Handler) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	return rr
}

func TestRateLimit_BurstThen429(t *testing.T) {
	t.Parallel()

	mw, err := New(map[string]any{"rps": 1, "burst": 2})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	calls := 0
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))

	codes := []int{serve(h).Code, serve(h).Code}
	last := serve(h)
	codes = append(codes, last.Code)

	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v, want [200 200 429]", codes)
	}
	if calls != 2 {
		t.Fatalf("backend called %d times, want 2", calls)
	}
	if got := last.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q, want 1", got)
	}
}

func TestRateLimit_BurstDefaultsToRPS(t *testing.T) {
	t.Parallel()

	mw, err := New(map[string]any{"rps": "2.5"}) // string, as from an env overlay
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	ok := 0
	for i := 0; i < 5; i++ {
		if serve(h).Code == http.StatusOK {
			ok++
		}
	}
	if ok != 3 {
		t.Fatalf("%d requests passed, want 3 (burst = ceil(2.5))", ok)
	}
}

func TestRateLimit_ConfigErrors(t *testing.T) {
	t.Parallel()

	for name, cfg := range map[string]map[string]any{
		"missing rps":    nil,
		"zero rps":       {"rps": 0},
		"negative rps":   {"rps": -5},
		"negative burst": {"rps": 10, "burst": -1},
		"not a number":   {"rps": "fast"},
		"unknown key":    {"rps": 10, "brust": 20},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := New(cfg); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}
}

func TestRateLimit_Registered(t *testing.T) {
	t.Parallel()
	if !middleware.Has("ratelimit") {
		t.Fatal(`"ratelimit" is not registered`)
	}
}
