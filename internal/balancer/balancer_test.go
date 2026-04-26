package balancer

import (
	"net/http"
	"strings"
	"testing"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/config"
)

func TestNew_UnknownName(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
	})

	_, err := New("foo", pool)
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}

	if !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("New() error = %q, want substring %q", err.Error(), "unsupported")
	}
}

func TestNew_RoundRobin(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
	})

	bal, err := New("roundrobin", pool)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if bal == nil {
		t.Fatal("New() returned nil balancer")
	}

	if bal.Name() != "roundrobin" {
		t.Fatalf("Name() = %q, want %q", bal.Name(), "roundrobin")
	}
}

func mustPool(t *testing.T, cfgs []config.BackendConfig) *backend.Pool {
	t.Helper()

	pool, err := backend.NewPool(cfgs, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if err != nil {
		t.Fatalf("backend.NewPool() error = %v", err)
	}

	return pool
}
