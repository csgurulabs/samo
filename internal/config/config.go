package config

import "time"

// Config is the application configuration root.
type Config struct {
	Server    ServerConfig    `koanf:"server"`
	Telemetry TelemetryConfig `koanf:"telemetry"`
	Balancer  string          `koanf:"balancer"`
	Backends  []BackendConfig `koanf:"backends"`
	Health    HealthConfig    `koanf:"health"`
	// Middlewares is the request chain, outermost first. When the key is
	// absent from the file the loader uses DefaultMiddlewares.
	Middlewares []MiddlewareConfig `koanf:"middlewares"`
}

// MiddlewareConfig is one entry of the `middlewares:` list: a registered
// middleware name and its own options.
type MiddlewareConfig struct {
	Name   string         `koanf:"name"`
	Config map[string]any `koanf:"config"`
}

// DefaultMiddlewares is the MVP chain: logging, metrics, recovery.
func DefaultMiddlewares() []MiddlewareConfig {
	return []MiddlewareConfig{{Name: "logging"}, {Name: "metrics"}, {Name: "recovery"}}
}

// ServerConfig contains HTTP server settings.
type ServerConfig struct {
	Listen            string        `koanf:"listen"`
	ReadHeaderTimeout time.Duration `koanf:"read_header_timeout"`
	ReadTimeout       time.Duration `koanf:"read_timeout"`
	WriteTimeout      time.Duration `koanf:"write_timeout"`
	IdleTimeout       time.Duration `koanf:"idle_timeout"`
	MaxHeaderBytes    int           `koanf:"max_header_bytes"`
	ShutdownTimeout   time.Duration `koanf:"shutdown_timeout"`
	TLS               TLSConfig     `koanf:"tls"`
}

// TLSConfig contains HTTPS listener settings.
type TLSConfig struct {
	Enabled    bool   `koanf:"enabled"`
	CertFile   string `koanf:"cert_file"`
	KeyFile    string `koanf:"key_file"`
	MinVersion string `koanf:"min_version"`
}

// TelemetryConfig contains telemetry settings.
type TelemetryConfig struct {
	Log     LogConfig     `koanf:"log"`
	Metrics MetricsConfig `koanf:"metrics"`
}

// LogConfig contains logger configuration.
type LogConfig struct {
	Level  string `koanf:"level"`
	Format string `koanf:"format"`
}

// MetricsConfig contains Prometheus /metrics endpoint settings.
type MetricsConfig struct {
	Enabled bool   `koanf:"enabled"`
	Path    string `koanf:"path"`
}

// BackendConfig contains upstream backend settings.
type BackendConfig struct {
	URL    string `koanf:"url"`
	Weight int    `koanf:"weight"`
}

// HealthConfig contains active and passive backend health settings.
type HealthConfig struct {
	Active  ActiveHealthConfig  `koanf:"active"`
	Passive PassiveHealthConfig `koanf:"passive"`
}

// ActiveHealthConfig contains active probe settings.
type ActiveHealthConfig struct {
	Enabled            bool          `koanf:"enabled"`
	Path               string        `koanf:"path"`
	Interval           time.Duration `koanf:"interval"`
	Timeout            time.Duration `koanf:"timeout"`
	HealthyThreshold   int           `koanf:"healthy_threshold"`
	UnhealthyThreshold int           `koanf:"unhealthy_threshold"`
	ExpectedStatus     int           `koanf:"expected_status"`
}

// PassiveHealthConfig contains passive outlier detection settings.
type PassiveHealthConfig struct {
	Enabled          bool          `koanf:"enabled"`
	WindowSize       int           `koanf:"window_size"`
	MinSamples       int           `koanf:"min_samples"`
	Threshold        float64       `koanf:"threshold"`
	EjectionDuration time.Duration `koanf:"ejection_duration"`
}

// Defaults returns the default M4 configuration values.
func Defaults() *Config {
	return &Config{
		Server: ServerConfig{
			Listen:            ":8080",
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    1 << 20,
			ShutdownTimeout:   30 * time.Second,
			TLS: TLSConfig{
				Enabled:    false,
				CertFile:   "",
				KeyFile:    "",
				MinVersion: "1.2",
			},
		},
		Telemetry: TelemetryConfig{
			Log: LogConfig{
				Level:  "info",
				Format: "json",
			},
			Metrics: MetricsConfig{
				Enabled: true,
				Path:    "/metrics",
			},
		},
		Balancer: "roundrobin",
		Backends: nil,
		Health: HealthConfig{
			Active: ActiveHealthConfig{
				Enabled:            true,
				Path:               "/healthz",
				Interval:           5 * time.Second,
				Timeout:            2 * time.Second,
				HealthyThreshold:   2,
				UnhealthyThreshold: 3,
				ExpectedStatus:     200,
			},
			Passive: PassiveHealthConfig{
				Enabled:          true,
				WindowSize:       20,
				MinSamples:       10,
				Threshold:        0.5,
				EjectionDuration: 30 * time.Second,
			},
		},
	}
}
