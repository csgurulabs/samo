package backend

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"time"
)

// Backend represents a single upstream target.
type Backend struct {
	url         *url.URL
	weight      int
	alive       atomic.Bool
	activeConns atomic.Int64
	proxy       *httputil.ReverseProxy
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
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.SetXForwarded()
		},
		Transport:    transport,
		ErrorHandler: errorHandler,
	}
	b := &Backend{url: u, weight: weight, proxy: rp}
	b.alive.Store(true)

	return b
}

// URL returns the backend's target URL (read-only, do not mutate).
func (b *Backend) URL() *url.URL { return b.url }

// Weight returns the configured weight.
func (b *Backend) Weight() int { return b.weight }

// Alive reports whether the backend is currently considered alive.
func (b *Backend) Alive() bool { return b.alive.Load() }

// SetAlive sets the alive flag. Exported so health checkers (M4) and tests can flip it.
func (b *Backend) SetAlive(v bool) { b.alive.Store(v) }

// IncConns increments the active connection counter and returns the new value.
func (b *Backend) IncConns() int64 { return b.activeConns.Add(1) }

// DecConns decrements the active connection counter and returns the new value.
func (b *Backend) DecConns() int64 { return b.activeConns.Add(-1) }

// Conns reports the current active connection count.
func (b *Backend) Conns() int64 { return b.activeConns.Load() }

// ServeHTTP forwards the request to this backend via the internal ReverseProxy.
func (b *Backend) ServeHTTP(w http.ResponseWriter, r *http.Request) { b.proxy.ServeHTTP(w, r) }
