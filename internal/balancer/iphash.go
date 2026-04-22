package balancer

import (
	"hash/fnv"
	"net"
	"net/http"

	"github.com/techgurulabs/samo/internal/backend"
)

// IPHash maps a client IP to a backend via FNV-1a % alive_count.
// Stickiness is preserved while the alive set is stable; a membership
// change re-maps some clients. M3 uses only r.RemoteAddr - no X-Forwarded-For.
type IPHash struct {
	pool *backend.Pool
}

// NewIPHash constructs an IPHash balancer.
func NewIPHash(pool *backend.Pool) *IPHash { return &IPHash{pool: pool} }

// Name implements Balancer.
func (h *IPHash) Name() string { return "iphash" }

// Next implements Balancer.
func (h *IPHash) Next(r *http.Request) (*backend.Backend, error) {
	snap := h.pool.Snapshot()
	alive := snap[:0]
	for _, b := range snap {
		if b.Alive() {
			alive = append(alive, b)
		}
	}
	if len(alive) == 0 {
		return nil, ErrNoAliveBackends
	}

	key := clientIP(r.RemoteAddr)
	hh := fnv.New32a()
	_, _ = hh.Write([]byte(key))
	idx := hh.Sum32() % uint32(len(alive))
	return alive[idx], nil
}

// clientIP extracts the host portion of RemoteAddr.
// If SplitHostPort fails (no port), returns the input unchanged.
func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
