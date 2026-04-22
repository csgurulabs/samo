package config

import "time"

// Config is the application configuration root.
type Config struct {
	Server    ServerConfig    `koanf:"server"`
	Telemetry TelemetryConfig `koanf:"telemetry"`
	Balancer  string          `koanf:"balancer"`
	Backends  []BackendConfig `koanf:"backends"`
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
}

// TelemetryConfig contains telemetry settings.
type TelemetryConfig struct {
	Log LogConfig `koanf:"log"`
}

// LogConfig contains logger configuration.
type LogConfig struct {
	Level  string `koanf:"level"`
	Format string `koanf:"format"`
}

// BackendConfig contains upstream backend settings.
type BackendConfig struct {
	URL    string `koanf:"url"`
	Weight int    `koanf:"weight"`
}

// Defaults returns the default M1 configuration values.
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
		},
		Telemetry: TelemetryConfig{
			Log: LogConfig{
				Level:  "info",
				Format: "json",
			},
		},
		Balancer: "roundrobin",
		Backends: nil,
	}
}
