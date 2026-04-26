package backend

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

// Backend represents a single upstream target.
type Backend struct {
	url           *url.URL
	weight        int
	alive         atomic.Bool
	activeConns   atomic.Int64
	proxy         *httputil.ReverseProxy
	passive       *passiveTracker
	passiveLogger *slog.Logger
	recorder      *metrics.Recorder
}

// NewBackend builds a Backend from a parsed URL and weight.
// The caller guarantees u is non-nil and weight >= 1.
func NewBackend(u *url.URL, weight int, errorHandler func(http.ResponseWriter, *http.Request, error)) *Backend {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   256,
		ForceAttemptHTTP2:     false,
	}
	b := &Backend{url: u, weight: weight}
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.SetXForwarded()
		},
		Transport: transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			b.RecordResult(false)
			if errorHandler != nil {
				errorHandler(w, r, err)
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			b.RecordResult(resp.StatusCode < http.StatusInternalServerError)
			return nil
		},
	}
	b.proxy = rp
	b.alive.Store(true)

	return b
}

// URL returns the backend's target URL (read-only, do not mutate).
func (b *Backend) URL() *url.URL { return b.url }

// Weight returns the configured weight.
func (b *Backend) Weight() int { return b.weight }

// Alive reports whether the backend is currently considered alive.
func (b *Backend) Alive() bool {
	b.restorePassiveIfDue()
	return b.alive.Load()
}

// SetAlive sets the alive flag. Exported so health checkers (M4) and tests can flip it.
func (b *Backend) SetAlive(v bool) { b.alive.Store(v) }

// EnablePassive wires the passive tracker for this backend.
func (b *Backend) EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger, recorder *metrics.Recorder) {
	if !cfg.Enabled {
		return
	}

	b.passive = newPassiveTracker(cfg, time.Now)
	b.passiveLogger = logger
	b.recorder = recorder
}

// RecordResult records a proxied request outcome for passive health checks.
func (b *Backend) RecordResult(ok bool) { b.observe(!ok) }

// IncConns increments the active connection counter and returns the new value.
func (b *Backend) IncConns() int64 { return b.activeConns.Add(1) }

// DecConns decrements the active connection counter and returns the new value.
func (b *Backend) DecConns() int64 { return b.activeConns.Add(-1) }

// Conns reports the current active connection count.
func (b *Backend) Conns() int64 { return b.activeConns.Load() }

// ServeHTTP forwards the request to this backend via the internal ReverseProxy.
func (b *Backend) ServeHTTP(w http.ResponseWriter, r *http.Request) { b.proxy.ServeHTTP(w, r) }

func (b *Backend) observe(err bool) {
	if b.passive == nil {
		return
	}

	ejected, restored := b.passive.Record(err)
	if restored {
		b.SetAlive(true)
		if b.passiveLogger != nil {
			b.passiveLogger.Info("backend passively restored", "backend", b.url.String())
		}
	}

	if ejected {
		b.SetAlive(false)
		if b.passiveLogger != nil {
			rate, samples := b.passive.ejectionStats()
			b.passiveLogger.Warn(
				"backend passively ejected",
				"backend", b.url.String(),
				"rate", rate,
				"samples", samples,
			)
		}
		if b.recorder != nil {
			b.recorder.ObservePassiveEjection(b.url.String())
		}
	}
}

func (b *Backend) restorePassiveIfDue() {
	if b.passive == nil {
		return
	}

	if !b.passive.restoreIfDue() {
		return
	}

	b.SetAlive(true)
	if b.passiveLogger != nil {
		b.passiveLogger.Info("backend passively restored", "backend", b.url.String())
	}
}
