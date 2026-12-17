// Package middleware is Samo's plugin system (ADR-0001).
//
// A middleware is a plain net/http wrapper. Each middleware package registers
// a Factory under its name in init(); cmd/samo blank-imports the packages, and
// the chain is built from the `middlewares:` block of the YAML config, in the
// order given there. Adding a middleware never touches the proxy core.
package middleware

import "net/http"

// Middleware wraps the next handler. It may act before and after calling
// next.ServeHTTP, or answer the request itself and not call next at all.
type Middleware func(next http.Handler) http.Handler

// Factory builds a Middleware from its block in the config file.
// cfg is nil when the block has no `config:` key.
type Factory func(cfg map[string]any) (Middleware, error)

// Config is one entry of the `middlewares:` list.
type Config struct {
	Name   string
	Config map[string]any
}
