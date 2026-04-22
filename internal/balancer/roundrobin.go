package balancer

import (
	"net/http"
	"sync/atomic"

	"github.com/techgurulabs/samo/internal/backend"
)

// RoundRobin picks the next alive backend using an atomic counter.
// If alive backends are sparse it probes up to len(backends) slots before giving up.
type RoundRobin struct {
	pool    *backend.Pool
	counter atomic.Uint64
}

// NewRoundRobin constructs a RoundRobin balancer.
func NewRoundRobin(pool *backend.Pool) *RoundRobin {
	return &RoundRobin{pool: pool}
}

// Name implements Balancer.
func (rr *RoundRobin) Name() string { return "roundrobin" }

// Next implements Balancer. It advances the counter and scans forward at most
// len(backends) times to find an alive backend.
func (rr *RoundRobin) Next(_ *http.Request) (*backend.Backend, error) {
	snap := rr.pool.Snapshot()
	if len(snap) == 0 {
		return nil, ErrNoAliveBackends
	}

	alive := make([]*backend.Backend, 0, len(snap))
	for _, b := range snap {
		if b.Alive() {
			alive = append(alive, b)
		}
	}

	if len(alive) == 0 {
		return nil, ErrNoAliveBackends
	}

	start := rr.counter.Add(1) - 1
	return alive[int(start%uint64(len(alive)))], nil
}
