package balancer

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/techgurulabs/samo/internal/config"
)

func TestLeastConn_PicksBackendWithMinConns(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})

	backends := pool.Snapshot()
	incConns(t, backends[0], 5)
	incConns(t, backends[1], 2)
	incConns(t, backends[2], 8)

	lc := NewLeastConn(pool)
	be, err := lc.Next(nil)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}

	if got := be.URL().String(); got != "http://127.0.0.1:10002" {
		t.Fatalf("URL() = %q, want %q", got, "http://127.0.0.1:10002")
	}
}

func TestLeastConn_TieBreakFirstInOrder(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})

	for _, be := range pool.Snapshot() {
		incConns(t, be, 3)
	}

	lc := NewLeastConn(pool)
	be, err := lc.Next(nil)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}

	if got := be.URL().String(); got != "http://127.0.0.1:10001" {
		t.Fatalf("URL() = %q, want %q", got, "http://127.0.0.1:10001")
	}
}

func TestLeastConn_SkipsDeadBackends(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})

	backends := pool.Snapshot()
	incConns(t, backends[0], 1)
	backends[1].SetAlive(false)
	incConns(t, backends[2], 2)

	lc := NewLeastConn(pool)
	be, err := lc.Next(nil)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}

	if got := be.URL().String(); got != "http://127.0.0.1:10001" {
		t.Fatalf("URL() = %q, want %q", got, "http://127.0.0.1:10001")
	}
}

func TestLeastConn_AllDead(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})

	for _, be := range pool.Snapshot() {
		be.SetAlive(false)
	}

	lc := NewLeastConn(pool)
	_, err := lc.Next(nil)
	if err != ErrNoAliveBackends {
		t.Fatalf("Next() error = %v, want %v", err, ErrNoAliveBackends)
	}
}

func TestLeastConn_Concurrent_Race(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	lc := NewLeastConn(pool)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				be, err := lc.Next(&http.Request{})
				if err != nil {
					t.Errorf("Next() error = %v", err)
					return
				}

				be.IncConns()
				time.Sleep(time.Microsecond)
				be.DecConns()
			}
		}()
	}

	wg.Wait()

	for i, be := range pool.Snapshot() {
		if got := be.Conns(); got != 0 {
			t.Fatalf("backend %d Conns() = %d, want %d", i, got, 0)
		}
	}
}

func incConns(t *testing.T, be interface{ IncConns() int64 }, n int) {
	t.Helper()

	for i := 0; i < n; i++ {
		be.IncConns()
	}
}
