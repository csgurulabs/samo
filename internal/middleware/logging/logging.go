// Package logging writes one structured log line per proxied request.
package logging

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

func init() {
	middleware.Register("logging", New)
}

// Config is the `config:` block of the logging middleware.
type Config struct {
	// Level of the per-request line: debug, info (default), warn or error.
	Level string `koanf:"level"`
}

// New builds the logging middleware. It logs through slog.Default(), so the
// telemetry.log settings (format, level, hot-reloaded level) apply to it.
func New(cfg map[string]any) (middleware.Middleware, error) {
	c := Config{Level: "info"}
	if err := middleware.Decode(cfg, &c); err != nil {
		return nil, err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.Level)); err != nil {
		return nil, fmt.Errorf("level: %w", err)
	}
	logger := slog.Default()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !logger.Enabled(r.Context(), level) {
				next.ServeHTTP(w, r)
				return
			}

			// pre-processing
			w, r, info := mwctx.Ensure(w, r)
			start := time.Now()

			next.ServeHTTP(w, r)

			// post-processing
			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", info.Status()),
				slog.String("backend", info.Backend),
				slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
				slog.String("remote", r.RemoteAddr),
			}
			if info.RequestID != "" {
				attrs = append(attrs, slog.String("request_id", info.RequestID))
			}
			logger.LogAttrs(r.Context(), level, "request completed", attrs...)
		})
	}, nil
}
