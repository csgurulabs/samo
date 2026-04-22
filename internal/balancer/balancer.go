package balancer

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/techgurulabs/samo/internal/backend"
)

// ErrNoAliveBackends is returned by Balancer.Next when no backend in the pool is alive.
var ErrNoAliveBackends = errors.New("balancer: no alive backends")

// Balancer selects a backend for a given request.
// Implementations must be safe for concurrent use by multiple goroutines.
type Balancer interface {
	Next(r *http.Request) (*backend.Backend, error)
	Name() string
}

// New constructs a Balancer by name. Supported names (M3): "roundrobin",
// "leastconn", "weighted", "iphash".
func New(name string, pool *backend.Pool) (Balancer, error) {
	switch name {
	case "roundrobin":
		return NewRoundRobin(pool), nil
	case "leastconn":
		return NewLeastConn(pool), nil
	case "weighted":
		return NewWeighted(pool), nil
	case "iphash":
		return NewIPHash(pool), nil
	default:
		return nil, fmt.Errorf("balancer: unsupported %q", name)
	}
}
