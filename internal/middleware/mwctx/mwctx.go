// Package mwctx carries request-scoped state between the proxy core and the
// middlewares: the backend the balancer picked, the request ID and the
// response status. It answers the "MW context" question of ADR-0001.
package mwctx

import (
	"context"
	"net/http"
)

type ctxKey struct{}

// Info is the shared state of one request. It is used by the handler
// goroutine only, so it needs no locking.
type Info struct {
	// Backend is the URL of the backend that served the request, or ""
	// when none was picked (no alive backends, rate limited, ...).
	Backend string
	// RequestID is set by the requestid middleware.
	RequestID string

	rw *responseWriter
}

// From returns the Info attached to ctx, or nil.
func From(ctx context.Context) *Info {
	info, _ := ctx.Value(ctxKey{}).(*Info)
	return info
}

// Ensure returns the request's Info, attaching a new one and wrapping w the
// first time it is called for a request. Later calls return the same Info
// and leave w and r as they are.
func Ensure(w http.ResponseWriter, r *http.Request) (http.ResponseWriter, *http.Request, *Info) {
	if info := From(r.Context()); info != nil {
		return w, r, info
	}
	rw := &responseWriter{ResponseWriter: w}
	info := &Info{rw: rw}
	return rw, r.WithContext(context.WithValue(r.Context(), ctxKey{}, info)), info
}

// SetBackend records the chosen backend. Safe on a nil Info.
func (i *Info) SetBackend(url string) {
	if i != nil {
		i.Backend = url
	}
}

// Status is the response status code; 200 if the handler wrote nothing.
func (i *Info) Status() int {
	if i == nil || i.rw == nil || !i.rw.wroteHeader {
		return http.StatusOK
	}
	return i.rw.status
}

// WroteHeader reports whether the response header has been sent.
func (i *Info) WroteHeader() bool {
	return i != nil && i.rw != nil && i.rw.wroteHeader
}

type responseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *responseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and Hijack underneath.
func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
