package balancer

import (
	"net/http"

	"github.com/techgurulabs/samo/internal/backend"
)

// LeastConn picks the alive backend with the smallest active connection count.
// Ties are broken by slice order (first match wins) for deterministic behavior.
type LeastConn struct {
	pool *backend.Pool
}

// NewLeastConn constructs a LeastConn balancer.
func NewLeastConn(pool *backend.Pool) *LeastConn { return &LeastConn{pool: pool} }

// Name implements Balancer.
func (lc *LeastConn) Name() string { return "leastconn" }

// Next implements Balancer.
func (lc *LeastConn) Next(_ *http.Request) (*backend.Backend, error) {
	snap := lc.pool.Snapshot()
	var pick *backend.Backend
	var minConns int64
	for _, b := range snap {
		if !b.Alive() {
			continue
		}

		c := b.Conns()
		if pick == nil || c < minConns {
			pick = b
			minConns = c
		}
	}

	if pick == nil {
		return nil, ErrNoAliveBackends
	}

	return pick, nil
}
