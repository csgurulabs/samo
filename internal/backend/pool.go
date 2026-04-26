package backend

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"

	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

// ErrEmptyPool is returned by NewPool if no backends are provided.
var ErrEmptyPool = errors.New("backend: pool must contain at least one backend")

// Pool holds an immutable-for-M2 slice of backends.
// The RWMutex is included now so that M5 hot reload can swap the slice atomically.
type Pool struct {
	mu       sync.RWMutex
	backends []*Backend
}

// NewPool builds a Pool from BackendConfig entries. It parses URLs and wires
// ReverseProxy instances via NewBackend. errorHandler is passed through unchanged.
func NewPool(
	cfgs []config.BackendConfig,
	errorHandler func(http.ResponseWriter, *http.Request, error),
	passiveCfg config.PassiveHealthConfig,
	logger *slog.Logger,
	recorder *metrics.Recorder,
) (*Pool, error) {
	if len(cfgs) == 0 {
		return nil, ErrEmptyPool
	}

	backends := make([]*Backend, 0, len(cfgs))
	for i, c := range cfgs {
		u, err := url.Parse(c.URL)
		if err != nil {
			return nil, fmt.Errorf("backend[%d]: parse url: %w", i, err)
		}

		be := NewBackend(u, c.Weight, errorHandler)
		be.EnablePassive(passiveCfg, logger, recorder)
		backends = append(backends, be)
	}

	return &Pool{backends: backends}, nil
}

// Snapshot returns the current backend slice. The caller must not mutate it.
// The returned slice shares storage with the pool - RLock is held only for the copy.
func (p *Pool) Snapshot() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()

	out := make([]*Backend, len(p.backends))
	copy(out, p.backends)

	return out
}

// Len returns the number of backends.
func (p *Pool) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return len(p.backends)
}
