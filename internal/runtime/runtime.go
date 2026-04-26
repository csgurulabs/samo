package runtime

import (
	"context"
	"sync/atomic"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/balancer"
	"github.com/techgurulabs/samo/internal/health"
)

// Revision is an immutable snapshot of the application's mutable state.
type Revision struct {
	Pool          *backend.Pool
	Balancer      balancer.Balancer
	Checker       *health.ActiveChecker
	CheckerCancel context.CancelFunc
}

// Runtime holds the current Revision behind an atomic.Pointer.
type Runtime struct {
	current atomic.Pointer[Revision]
}

// New constructs a Runtime initialized with the given revision.
func New(rev *Revision) *Runtime {
	rt := &Runtime{}
	rt.current.Store(rev)
	return rt
}

// Current returns the current revision.
func (r *Runtime) Current() *Revision { return r.current.Load() }

// Apply atomically swaps in a new revision and returns the previous one.
func (r *Runtime) Apply(rev *Revision) *Revision {
	return r.current.Swap(rev)
}
