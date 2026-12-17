package middleware

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Registry maps middleware names to their factories.
type Registry struct {
	mu        sync.RWMutex
	factories map[string]Factory
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

// Register adds a factory. It panics on an empty name, a nil factory or a
// name that is already taken: these are programming errors caught at start.
func (r *Registry) Register(name string, f Factory) {
	if name == "" {
		panic("middleware: Register with empty name")
	}
	if f == nil {
		panic(fmt.Sprintf("middleware: Register %q with nil factory", name))
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.factories[name]; dup {
		panic(fmt.Sprintf("middleware: %q already registered", name))
	}
	r.factories[name] = f
}

// Build creates the middleware registered under name.
func (r *Registry) Build(name string, cfg map[string]any) (Middleware, error) {
	r.mu.RLock()
	f, ok := r.factories[name]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown middleware %q (available: %s)", name, strings.Join(r.Names(), ", "))
	}

	mw, err := f(cfg)
	if err != nil {
		return nil, err
	}
	if mw == nil {
		return nil, fmt.Errorf("middleware %q: factory returned nil", name)
	}
	return mw, nil
}

// Has reports whether name is registered.
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.factories[name]
	return ok
}

// Names returns the registered names in sorted order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

var defaultRegistry = NewRegistry()

// Register adds a factory to the default registry. Call it from init().
func Register(name string, f Factory) { defaultRegistry.Register(name, f) }

// Build creates a middleware from the default registry.
func Build(name string, cfg map[string]any) (Middleware, error) {
	return defaultRegistry.Build(name, cfg)
}

// Has reports whether name is in the default registry.
func Has(name string) bool { return defaultRegistry.Has(name) }

// Names lists the default registry.
func Names() []string { return defaultRegistry.Names() }
