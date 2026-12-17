// Package recovery turns a panic further down the chain into a 500 response
// and an error log line, instead of a dropped connection.
package recovery

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

func init() {
	middleware.Register("recovery", New)
}

// New builds the recovery middleware. It takes no options.
func New(cfg map[string]any) (middleware.Middleware, error) {
	if err := middleware.Decode(cfg, &struct{}{}); err != nil {
		return nil, err
	}
	logger := slog.Default()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w, r, info := mwctx.Ensure(w, r)
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				// ReverseProxy aborts a broken response with this sentinel;
				// net/http handles it quietly, so pass it on.
				if v == http.ErrAbortHandler {
					panic(v)
				}
				logger.Error("panic recovered",
					"panic", fmt.Sprint(v),
					"method", r.Method,
					"path", r.URL.Path,
					"stack", string(debug.Stack()),
				)
				if !info.WroteHeader() {
					http.Error(w, "internal server error", http.StatusInternalServerError)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}, nil
}
