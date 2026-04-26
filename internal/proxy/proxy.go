package proxy

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/techgurulabs/samo/internal/balancer"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

// Handler builds an http.Handler that balances requests across the pool.
// logger is used for warn/error log lines; must be non-nil.
func Handler(getBalancer func() balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := getBalancer()
		if b == nil {
			logger.Error("balancer unavailable", "method", r.Method, "path", r.URL.Path)
			http.Error(w, "internal balancer error", http.StatusInternalServerError)
			return
		}

		start := time.Now()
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

		be.IncConns()
		defer be.DecConns()
		sr := &statusRecorder{ResponseWriter: w}
		be.ServeHTTP(sr, r)
		recorder.ObserveRequest(be.URL().String(), r.Method, sr.Status(), time.Since(start))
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
