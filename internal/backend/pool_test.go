package backend

import (
	"errors"
	"net/http"
	"testing"

	"github.com/techgurulabs/samo/internal/config"
)

func TestNewPool_Empty(t *testing.T) {
	t.Parallel()

	_, err := NewPool(nil, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if !errors.Is(err, ErrEmptyPool) {
		t.Fatalf("NewPool() error = %v, want %v", err, ErrEmptyPool)
	}
}

func TestNewPool_InvalidURL(t *testing.T) {
	t.Parallel()

	_, err := NewPool([]config.BackendConfig{
		{URL: "://bad", Weight: 1},
	}, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if err == nil {
		t.Fatal("NewPool() error = nil, want non-nil")
	}
}

func TestNewPool_TwoBackends_Snapshot(t *testing.T) {
	t.Parallel()

	pool, err := NewPool([]config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 2},
	}, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}

	snapshot := pool.Snapshot()
	if len(snapshot) != 2 {
		t.Fatalf("len(Snapshot()) = %d, want %d", len(snapshot), 2)
	}

	if got := snapshot[0].URL().String(); got != "http://127.0.0.1:10001" {
		t.Fatalf("Snapshot()[0].URL() = %q, want %q", got, "http://127.0.0.1:10001")
	}

	if got := snapshot[1].URL().String(); got != "http://127.0.0.1:10002" {
		t.Fatalf("Snapshot()[1].URL() = %q, want %q", got, "http://127.0.0.1:10002")
	}
}

func TestPool_Snapshot_Isolated(t *testing.T) {
	t.Parallel()

	pool, err := NewPool([]config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
	}, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}

	snapshot := pool.Snapshot()
	snapshot[0] = nil

	if pool.Snapshot()[0] == nil {
		t.Fatal("Snapshot() mutation affected pool storage")
	}
}

func TestPool_Len(t *testing.T) {
	t.Parallel()

	pool, err := NewPool([]config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	}, func(http.ResponseWriter, *http.Request, error) {}, config.PassiveHealthConfig{}, nil, nil)
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}

	if got := pool.Len(); got != 3 {
		t.Fatalf("Len() = %d, want %d", got, 3)
	}
}
