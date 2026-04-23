package backend

import (
	"sync"
	"time"

	"github.com/techgurulabs/samo/internal/config"
)

// passiveTracker records per-backend request outcomes in a fixed-size ring
// and ejects the backend when the error rate exceeds threshold.
type passiveTracker struct {
	cfg   config.PassiveHealthConfig
	clock func() time.Time

	mu           sync.Mutex
	ring         []bool
	idx          int
	filled       bool
	ejectedUntil time.Time
	lastRate     float64
	lastSamples  int
}

func newPassiveTracker(cfg config.PassiveHealthConfig, clock func() time.Time) *passiveTracker {
	if clock == nil {
		clock = time.Now
	}

	return &passiveTracker{
		cfg:   cfg,
		clock: clock,
		ring:  make([]bool, cfg.WindowSize),
	}
}

// Record stores a single outcome. Returns (ejected bool, restored bool) state transitions.
func (p *passiveTracker) Record(err bool) (ejected, restored bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.clock()
	if p.restoreIfDueLocked(now) {
		restored = true
	}

	p.ring[p.idx] = err
	p.idx = (p.idx + 1) % len(p.ring)
	if p.idx == 0 {
		p.filled = true
	}

	samples := p.idx
	if p.filled {
		samples = len(p.ring)
	}
	if samples < p.cfg.MinSamples {
		return ejected, restored
	}
	if !p.ejectedUntil.IsZero() {
		return ejected, restored
	}

	var errs int
	for i := 0; i < samples; i++ {
		if p.ring[i] {
			errs++
		}
	}

	rate := float64(errs) / float64(samples)
	if rate > p.cfg.Threshold {
		p.ejectedUntil = now.Add(p.cfg.EjectionDuration)
		p.lastRate = rate
		p.lastSamples = samples
		ejected = true
	}

	return ejected, restored
}

func (p *passiveTracker) restoreIfDue() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.restoreIfDueLocked(p.clock())
}

func (p *passiveTracker) restoreIfDueLocked(now time.Time) bool {
	if p.ejectedUntil.IsZero() || now.Before(p.ejectedUntil) {
		return false
	}

	p.resetLocked()
	return true
}

func (p *passiveTracker) ejectionStats() (float64, int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.lastRate, p.lastSamples
}

func (p *passiveTracker) resetLocked() {
	clear(p.ring)
	p.idx = 0
	p.filled = false
	p.ejectedUntil = time.Time{}
	p.lastRate = 0
	p.lastSamples = 0
}
