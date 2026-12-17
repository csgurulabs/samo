// Package metrics records Prometheus request metrics for proxied requests:
// samo_requests_total, samo_request_duration_seconds and
// samo_requests_in_flight.
package metrics

import (
	"net/http"
	"time"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
	"github.com/csgurulabs/samo/internal/telemetry/metrics"
)

func init() {
	middleware.Register("metrics", New)
}

// NoBackend is the backend label of requests no backend served
// (no alive backends, rate limited, failed before the proxy).
const NoBackend = "none"

// New builds the metrics middleware. It takes no options.
func New(cfg map[string]any) (middleware.Middleware, error) {
	if err := middleware.Decode(cfg, &struct{}{}); err != nil {
		return nil, err
	}
	rec := metrics.Default()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w, r, info := mwctx.Ensure(w, r)
			rec.IncInFlight()
			start := time.Now()
			defer func() {
				rec.DecInFlight()
				backend := info.Backend
				if backend == "" {
					backend = NoBackend
				}
				rec.ObserveRequest(backend, r.Method, info.Status(), time.Since(start))
			}()

			next.ServeHTTP(w, r)
		})
	}, nil
}
