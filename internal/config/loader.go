package config

import (
	"fmt"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Loader loads application configuration from defaults, YAML, and env.
type Loader struct {
	path string
}

// New creates a new config loader.
func New(path string) *Loader {
	return &Loader{path: path}
}

// Load reads the config file, overlays environment variables, and validates it.
func (l *Loader) Load() (*Config, error) {
	k := koanf.New(".")

	for key, value := range defaultsMap() {
		if err := k.Set(key, value); err != nil {
			return nil, fmt.Errorf("config: load defaults: %w", err)
		}
	}

	if err := k.Load(file.Provider(l.path), yaml.Parser()); err != nil {
		return nil, fmt.Errorf("config: load file: %w", err)
	}

	if err := k.Load(env.Provider("SAMO_", ".", envTransform), nil); err != nil {
		return nil, fmt.Errorf("config: load env: %w", err)
	}

	cfg := Defaults()
	if err := k.Unmarshal("", cfg); err != nil {
		return nil, fmt.Errorf("config: unmarshal: %w", err)
	}

	if !k.Exists("middlewares") {
		cfg.Middlewares = DefaultMiddlewares()
	}

	for i := range cfg.Backends {
		if cfg.Backends[i].Weight == 0 {
			cfg.Backends[i].Weight = 1
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config: validate: %w", err)
	}

	return cfg, nil
}

func defaultsMap() map[string]interface{} {
	cfg := Defaults()

	return map[string]interface{}{
		"server.listen":              cfg.Server.Listen,
		"server.read_header_timeout": cfg.Server.ReadHeaderTimeout,
		"server.read_timeout":        cfg.Server.ReadTimeout,
		"server.write_timeout":       cfg.Server.WriteTimeout,
		"server.idle_timeout":        cfg.Server.IdleTimeout,
		"server.max_header_bytes":    cfg.Server.MaxHeaderBytes,
		"server.shutdown_timeout":    cfg.Server.ShutdownTimeout,
		"telemetry.log.level":        cfg.Telemetry.Log.Level,
		"telemetry.log.format":       cfg.Telemetry.Log.Format,
		"telemetry.metrics.enabled":  cfg.Telemetry.Metrics.Enabled,
		"telemetry.metrics.path":     cfg.Telemetry.Metrics.Path,
		"balancer":                   cfg.Balancer,
	}
}
