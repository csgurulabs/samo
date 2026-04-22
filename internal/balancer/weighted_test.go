package balancer

import (
	"net/http"
	"sync"
	"testing"

	"github.com/techgurulabs/samo/internal/config"
)

func TestWeighted_DistributionMatchesWeights(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 2},
		{URL: "http://127.0.0.1:10003", Weight: 3},
	})
	w := NewWeighted(pool)

	counts := countWeightedSelections(t, w, 6000)
	assertCountInRange(t, counts["http://127.0.0.1:10001"], 950, 1050, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10002"], 1900, 2100, "backend-2")
	assertCountInRange(t, counts["http://127.0.0.1:10003"], 2850, 3150, "backend-3")
}

func TestWeighted_SmoothOrder(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 2},
		{URL: "http://127.0.0.1:10003", Weight: 3},
	})
	w := NewWeighted(pool)

	counts := countWeightedSelections(t, w, 6)
	if got := counts["http://127.0.0.1:10001"]; got != 1 {
		t.Fatalf("backend-1 count = %d, want %d", got, 1)
	}
	if got := counts["http://127.0.0.1:10002"]; got != 2 {
		t.Fatalf("backend-2 count = %d, want %d", got, 2)
	}
	if got := counts["http://127.0.0.1:10003"]; got != 3 {
		t.Fatalf("backend-3 count = %d, want %d", got, 3)
	}
}

func TestWeighted_SkipsDeadBackends(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 2},
		{URL: "http://127.0.0.1:10003", Weight: 3},
	})
	pool.Snapshot()[2].SetAlive(false)
	w := NewWeighted(pool)

	counts := countWeightedSelections(t, w, 3000)
	assertCountInRange(t, counts["http://127.0.0.1:10001"], 1225, 1275, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10002"], 1725, 1775, "backend-2")
	if got := counts["http://127.0.0.1:10003"]; got != 0 {
		t.Fatalf("backend-3 count = %d, want %d", got, 0)
	}
}

func TestWeighted_AllDead(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 2},
		{URL: "http://127.0.0.1:10003", Weight: 3},
	})
	for _, be := range pool.Snapshot() {
		be.SetAlive(false)
	}

	w := NewWeighted(pool)
	_, err := w.Next(nil)
	if err != ErrNoAliveBackends {
		t.Fatalf("Next() error = %v, want %v", err, ErrNoAliveBackends)
	}
}

func TestWeighted_Concurrent(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	w := NewWeighted(pool)

	const goroutines = 10
	const perGoroutine = 3000
	results := make(chan string, goroutines*perGoroutine)

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				be, err := w.Next(&http.Request{})
				if err != nil {
					t.Errorf("Next() error = %v", err)
					return
				}

				results <- be.URL().String()
			}
		}()
	}

	wg.Wait()
	close(results)

	counts := make(map[string]int)
	for result := range results {
		counts[result]++
	}

	assertCountInRange(t, counts["http://127.0.0.1:10001"], 9800, 10200, "backend-1")
	assertCountInRange(t, counts["http://127.0.0.1:10002"], 9800, 10200, "backend-2")
	assertCountInRange(t, counts["http://127.0.0.1:10003"], 9800, 10200, "backend-3")
}

func countWeightedSelections(t *testing.T, w *Weighted, total int) map[string]int {
	t.Helper()

	counts := make(map[string]int)
	for i := 0; i < total; i++ {
		be, err := w.Next(&http.Request{})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		counts[be.URL().String()]++
	}

	return counts
}
