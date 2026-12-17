package middleware

import (
	"fmt"
	"net/http"

	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

// BuildChain wraps final with the configured middlewares from the default
// registry. The first entry is the outermost: it sees the request first and
// the response last.
func BuildChain(cfgs []Config, final http.Handler) (http.Handler, error) {
	return defaultRegistry.BuildChain(cfgs, final)
}

// BuildChain wraps final with middlewares from r. See the package function.
func (r *Registry) BuildChain(cfgs []Config, final http.Handler) (http.Handler, error) {
	if len(cfgs) == 0 {
		return final, nil
	}

	handler := final
	for i := len(cfgs) - 1; i >= 0; i-- {
		mw, err := r.Build(cfgs[i].Name, cfgs[i].Config)
		if err != nil {
			return nil, fmt.Errorf("middlewares[%d] %q: %w", i, cfgs[i].Name, err)
		}
		handler = mw(handler)
	}

	// One request-scoped Info and one status-recording writer for the whole
	// chain, so that middlewares share them instead of wrapping again.
	inner := handler
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w, req, _ = mwctx.Ensure(w, req)
		inner.ServeHTTP(w, req)
	}), nil
}
