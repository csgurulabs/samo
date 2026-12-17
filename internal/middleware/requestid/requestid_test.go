package requestid

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

var hexID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// run sends one request with the given header value ("" = none) and returns
// what the backend saw, what the client got and the ID in mwctx.
func run(t *testing.T, cfg map[string]any, header, incoming string) (seen, returned, inInfo string) {
	t.Helper()
	mw, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	h := mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get(header)
		inInfo = mwctx.From(r.Context()).RequestID
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if incoming != "" {
		req.Header.Set(header, incoming)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return seen, rr.Header().Get(header), inInfo
}

func TestRequestID_GeneratedWhenMissing(t *testing.T) {
	t.Parallel()

	seen, returned, inInfo := run(t, nil, DefaultHeader, "")
	if !hexID.MatchString(seen) {
		t.Fatalf("backend saw %q, want 32 hex chars", seen)
	}
	if returned != seen || inInfo != seen {
		t.Fatalf("returned=%q info=%q, want both %q", returned, inInfo, seen)
	}
}

func TestRequestID_UniquePerRequest(t *testing.T) {
	t.Parallel()

	a, _, _ := run(t, nil, DefaultHeader, "")
	b, _, _ := run(t, nil, DefaultHeader, "")
	if a == b {
		t.Fatalf("two requests got the same ID %q", a)
	}
}

func TestRequestID_KeepsValidIncoming(t *testing.T) {
	t.Parallel()

	seen, returned, inInfo := run(t, nil, DefaultHeader, "client-abc-123")
	if seen != "client-abc-123" || returned != seen || inInfo != seen {
		t.Fatalf("seen=%q returned=%q info=%q, want client-abc-123", seen, returned, inInfo)
	}
}

func TestRequestID_ReplacesInvalidIncoming(t *testing.T) {
	t.Parallel()

	for name, in := range map[string]string{
		"space":     "abc def",
		"too long":  strings.Repeat("a", maxLen+1),
		"non-ascii": "id-ü",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			seen, _, _ := run(t, nil, DefaultHeader, in)
			if !hexID.MatchString(seen) {
				t.Fatalf("backend saw %q, want a generated ID", seen)
			}
		})
	}
}

func TestRequestID_CustomHeader(t *testing.T) {
	t.Parallel()

	seen, returned, _ := run(t, map[string]any{"header": "x-correlation-id"}, "X-Correlation-Id", "")
	if !hexID.MatchString(seen) || returned != seen {
		t.Fatalf("seen=%q returned=%q, want a generated ID in X-Correlation-Id", seen, returned)
	}
}

func TestRequestID_ConfigErrors(t *testing.T) {
	t.Parallel()

	for name, cfg := range map[string]map[string]any{
		"empty header": {"header": ""},
		"bad header":   {"header": "X Request: ID"},
		"unknown key":  {"hdr": "X-ID"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := New(cfg); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}
	if !middleware.Has("requestid") {
		t.Fatal(`"requestid" is not registered`)
	}
}
