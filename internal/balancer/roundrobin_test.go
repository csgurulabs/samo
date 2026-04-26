package balancer

import (
	"net/http"
	"testing"

	"github.com/techgurulabs/samo/internal/config"
)

func TestRoundRobin_EmptyPool(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
	})
	pool.Snapshot()[0].SetAlive(false)

	rr := NewRoundRobin(pool)
	_, err := rr.Next(nil)
	if err != ErrNoAliveBackends {
		t.Fatalf("Next() error = %v, want %v", err, ErrNoAliveBackends)
	}
}

func TestRoundRobin_AllDead(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	for _, be := range pool.Snapshot() {
		be.SetAlive(false)
	}

	rr := NewRoundRobin(pool)
	_, err := rr.Next(nil)
	if err != ErrNoAliveBackends {
		t.Fatalf("Next() error = %v, want %v", err, ErrNoAliveBackends)
	}
}

func TestRoundRobin_Distribution(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	rr := NewRoundRobin(pool)

	counts := countSelections(t, rr, 3000)
	assertCountInRange(t, counts["http://127.0.0.1:10001"], 950, 1050, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10002"], 950, 1050, "backend-2")
	assertCountInRange(t, counts["http://127.0.0.1:10003"], 950, 1050, "backend-3")
}

func TestRoundRobin_SkipsDead(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	pool.Snapshot()[1].SetAlive(false)

	rr := NewRoundRobin(pool)
	counts := countSelections(t, rr, 2000)

	if got := counts["http://127.0.0.1:10002"]; got != 0 {
		t.Fatalf("dead backend got %d selections, want 0", got)
	}

	assertCountInRange(t, counts["http://127.0.0.1:10001"], 950, 1050, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10003"], 950, 1050, "backend-3")
}

func TestRoundRobin_Concurrent(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	rr := NewRoundRobin(pool)

	const goroutines = 10
	const perGoroutine = 10000
	results := make(chan string, goroutines*perGoroutine)

	for i := 0; i < goroutines; i++ {
		go func() {
			for j := 0; j < perGoroutine; j++ {
				be, err := rr.Next(nil)
				if err != nil {
					results <- "ERR:" + err.Error()
					return
				}

				results <- be.URL().String()
			}
		}()
	}

	counts := make(map[string]int)
	for i := 0; i < goroutines*perGoroutine; i++ {
		counts[<-results]++
	}

	assertCountInRange(t, counts["http://127.0.0.1:10001"], 32666, 34000, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10002"], 32666, 34000, "backend-2")
	assertCountInRange(t, counts["http://127.0.0.1:10003"], 32666, 34000, "backend-3")
}

func TestRoundRobin_SingleBackend(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
	})
	rr := NewRoundRobin(pool)

	counts := countSelections(t, rr, 100)
	if got := counts["http://127.0.0.1:10001"]; got != 100 {
		t.Fatalf("backend got %d selections, want %d", got, 100)
	}
}

func countSelections(t *testing.T, rr *RoundRobin, total int) map[string]int {
	t.Helper()

	counts := make(map[string]int)
	for i := 0; i < total; i++ {
		be, err := rr.Next(&http.Request{})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		counts[be.URL().String()]++
	}

	return counts
}

func assertCountInRange(t *testing.T, got, minValue, maxValue int, label string) {
	t.Helper()

	if got < minValue || got > maxValue {
		t.Fatalf("%s count = %d, want in [%d, %d]", label, got, minValue, maxValue)
	}
}
