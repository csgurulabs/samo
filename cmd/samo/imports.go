package main

import (
	"github.com/csgurulabs/samo/internal/config"
	"github.com/csgurulabs/samo/internal/middleware"

	// Each middleware registers itself in init(). A middleware that is not
	// imported here cannot be named in the config (imports_test.go checks).
	_ "github.com/csgurulabs/samo/internal/middleware/logging"
	_ "github.com/csgurulabs/samo/internal/middleware/metrics"
	_ "github.com/csgurulabs/samo/internal/middleware/ratelimit"
	_ "github.com/csgurulabs/samo/internal/middleware/recovery"
	_ "github.com/csgurulabs/samo/internal/middleware/requestid"
)

func middlewareConfigs(in []config.MiddlewareConfig) []middleware.Config {
	out := make([]middleware.Config, 0, len(in))
	for _, m := range in {
		out = append(out, middleware.Config{Name: m.Name, Config: m.Config})
	}
	return out
}

func middlewareNames(in []config.MiddlewareConfig) []string {
	names := make([]string, 0, len(in))
	for _, m := range in {
		names = append(names, m.Name)
	}
	return names
}
