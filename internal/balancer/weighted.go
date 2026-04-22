package balancer

import (
	"net/http"
	"sync"

	"github.com/techgurulabs/samo/internal/backend"
)

// Weighted implements smooth Weighted Round Robin (Nginx algorithm).
// It is safe for concurrent use. Weight comes from each Backend.Weight().
type Weighted struct {
	pool *backend.Pool

	mu             sync.Mutex
	currentWeights []int64
	backends       []*backend.Backend
	totalWeight    int64
}

// NewWeighted constructs a Weighted balancer. It snapshots the pool once at
// construction; M3 has no hot reload, so backends list is stable for the
// lifetime of the balancer. Hot reload (M5) will re-initialise the balancer.
func NewWeighted(pool *backend.Pool) *Weighted {
	snap := pool.Snapshot()
	cw := make([]int64, len(snap))
	var total int64
	for _, b := range snap {
		total += int64(b.Weight())
	}

	return &Weighted{
		pool:           pool,
		backends:       snap,
		currentWeights: cw,
		totalWeight:    total,
	}
}

// Name implements Balancer.
func (w *Weighted) Name() string { return "weighted" }

// Next implements Balancer.
func (w *Weighted) Next(_ *http.Request) (*backend.Backend, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if len(w.backends) == 0 {
		return nil, ErrNoAliveBackends
	}

	pickIdx := -1
	var maxCW int64
	for i, b := range w.backends {
		w.currentWeights[i] += int64(b.Weight())
		if !b.Alive() {
			continue
		}
		if pickIdx == -1 || w.currentWeights[i] > maxCW {
			pickIdx = i
			maxCW = w.currentWeights[i]
		}
	}

	if pickIdx == -1 {
		return nil, ErrNoAliveBackends
	}

	w.currentWeights[pickIdx] -= w.totalWeight
	return w.backends[pickIdx], nil
}
