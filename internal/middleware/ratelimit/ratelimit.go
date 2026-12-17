// Package ratelimit limits the request rate with a token bucket shared by
// all clients. Requests over the limit get 429 Too Many Requests.
package ratelimit

import (
	"errors"
	"math"
	"net/http"

	"golang.org/x/time/rate"

	"github.com/csgurulabs/samo/internal/middleware"
)

func init() {
	middleware.Register("ratelimit", New)
}

// Config is the `config:` block of the ratelimit middleware.
type Config struct {
	// RPS is the sustained rate, requests per second. Required, > 0.
	RPS float64 `koanf:"rps"`
	// Burst is the bucket size. Default: RPS rounded up.
	Burst int `koanf:"burst"`
}

// New builds the ratelimit middleware.
func New(cfg map[string]any) (middleware.Middleware, error) {
	var c Config
	if err := middleware.Decode(cfg, &c); err != nil {
		return nil, err
	}
	if c.RPS <= 0 || math.IsInf(c.RPS, 0) || math.IsNaN(c.RPS) {
		return nil, errors.New("rps must be a positive number")
	}
	if c.Burst == 0 {
		c.Burst = int(math.Ceil(c.RPS))
	}
	if c.Burst < 1 {
		return nil, errors.New("burst must be >= 1")
	}
	limiter := rate.NewLimiter(rate.Limit(c.RPS), c.Burst)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow() {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}
