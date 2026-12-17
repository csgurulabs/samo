package proxy

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/csgurulabs/samo/internal/balancer"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

// Handler builds an http.Handler that balances requests across the pool.
// logger is used for warn/error log lines; must be non-nil.
//
// Request logging and metrics live in the middleware chain around this
// handler (internal/middleware); the handler only reports the chosen
// backend to it through mwctx.
func Handler(getBalancer func() balancer.Balancer, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := getBalancer()
		if b == nil {
			logger.Error("balancer unavailable", "method", r.Method, "path", r.URL.Path)
			http.Error(w, "internal balancer error", http.StatusInternalServerError)
			return
		}

		be, err := b.Next(r)
		if err != nil {
			if errors.Is(err, balancer.ErrNoAliveBackends) {
				logger.Warn("no alive backends",
					"method", r.Method,
					"path", r.URL.Path,
					"remote", r.RemoteAddr,
				)
				w.Header().Set("Retry-After", "5")
				http.Error(w, "no backends available", http.StatusServiceUnavailable)

				return
			}

			logger.Error("balancer error",
				"err", err,
				"method", r.Method,
				"path", r.URL.Path,
			)
			http.Error(w, "internal balancer error", http.StatusInternalServerError)

			return
		}

		mwctx.From(r.Context()).SetBackend(be.URL().String())
		be.IncConns()
		defer be.DecConns()
		be.ServeHTTP(w, r)
	})
}

// UpstreamErrorHandler returns a ReverseProxy error handler that logs and replies 502.
// It is wired into each Backend at construction time (see backend.NewBackend).
func UpstreamErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.Error("upstream error",
			"err", err,
			"method", r.Method,
			"path", r.URL.Path,
			"remote", r.RemoteAddr,
		)
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}
}
