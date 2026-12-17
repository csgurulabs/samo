package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

// Validate checks the configuration for M1 constraints.
func (c *Config) Validate() error {
	var errs []error

	if c.Server.Listen == "" {
		errs = append(errs, errors.New("server.listen required"))
	}

	if c.Server.ReadHeaderTimeout <= 0 || c.Server.ReadHeaderTimeout >= 10*time.Minute {
		errs = append(errs, fmt.Errorf("server.read_header_timeout invalid: must be > 0 and < %s", 10*time.Minute))
	}

	if c.Server.ReadTimeout < c.Server.ReadHeaderTimeout {
		errs = append(errs, errors.New("server.read_timeout must be >= server.read_header_timeout"))
	}

	if c.Server.MaxHeaderBytes < 1024 || c.Server.MaxHeaderBytes > 10<<20 {
		errs = append(errs, errors.New("server.max_header_bytes invalid: must be between 1024 and 10485760"))
	}

	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server.shutdown_timeout invalid: must be > 0"))
	}

	if c.Server.TLS.Enabled {
		if c.Server.TLS.CertFile == "" {
			errs = append(errs, errors.New("server.tls.cert_file required when server.tls.enabled=true"))
		} else if _, err := os.Stat(c.Server.TLS.CertFile); err != nil {
			errs = append(errs, fmt.Errorf("server.tls.cert_file: %w", err))
		}

		if c.Server.TLS.KeyFile == "" {
			errs = append(errs, errors.New("server.tls.key_file required when server.tls.enabled=true"))
		} else if _, err := os.Stat(c.Server.TLS.KeyFile); err != nil {
			errs = append(errs, fmt.Errorf("server.tls.key_file: %w", err))
		}

		switch c.Server.TLS.MinVersion {
		case "1.2", "1.3":
		default:
			errs = append(errs, errors.New("server.tls.min_version invalid: must be one of 1.2, 1.3"))
		}
	}

	switch c.Telemetry.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, errors.New("telemetry.log.level invalid: must be one of debug, info, warn, error"))
	}

	switch c.Telemetry.Log.Format {
	case "json", "text":
	default:
		errs = append(errs, errors.New("telemetry.log.format invalid: must be one of json, text"))
	}

	if c.Telemetry.Metrics.Enabled {
		if !strings.HasPrefix(c.Telemetry.Metrics.Path, "/") {
			errs = append(errs, errors.New("telemetry.metrics.path must start with /"))
		}

		if c.Telemetry.Metrics.Path == "/healthz" || c.Telemetry.Metrics.Path == "/" {
			errs = append(errs, errors.New("telemetry.metrics.path must not collide with /healthz or /"))
		}
	}

	if len(c.Backends) == 0 {
		errs = append(errs, errors.New("backends: at least one required"))
	}

	if c.Balancer == "" {
		errs = append(errs, errors.New("balancer: required"))
	} else {
		switch c.Balancer {
		case "roundrobin", "leastconn", "weighted", "iphash":
		default:
			errs = append(errs, fmt.Errorf("balancer: unsupported %q (allowed: roundrobin, leastconn, weighted, iphash)", c.Balancer))
		}
	}

	if c.Health.Active.Enabled {
		if !strings.HasPrefix(c.Health.Active.Path, "/") {
			errs = append(errs, errors.New("health.active.path invalid: must start with /"))
		}

		if c.Health.Active.Interval < time.Second || c.Health.Active.Interval > 5*time.Minute {
			errs = append(errs, errors.New("health.active.interval invalid: must be between 1s and 5m"))
		}

		if c.Health.Active.Timeout < 100*time.Millisecond {
			errs = append(errs, errors.New("health.active.timeout invalid: must be >= 100ms"))
		}

		if c.Health.Active.Timeout >= c.Health.Active.Interval {
			errs = append(errs, errors.New("health.active.timeout invalid: must be < health.active.interval"))
		}

		if c.Health.Active.HealthyThreshold < 1 || c.Health.Active.HealthyThreshold > 10 {
			errs = append(errs, errors.New("health.active.healthy_threshold invalid: must be in [1, 10]"))
		}

		if c.Health.Active.UnhealthyThreshold < 1 || c.Health.Active.UnhealthyThreshold > 10 {
			errs = append(errs, errors.New("health.active.unhealthy_threshold invalid: must be in [1, 10]"))
		}

		if c.Health.Active.ExpectedStatus < 100 || c.Health.Active.ExpectedStatus > 599 {
			errs = append(errs, errors.New("health.active.expected_status invalid: must be in [100, 599]"))
		}
	}

	if c.Health.Passive.Enabled {
		if c.Health.Passive.WindowSize < 10 || c.Health.Passive.WindowSize > 1000 {
			errs = append(errs, errors.New("health.passive.window_size invalid: must be in [10, 1000]"))
		}

		if c.Health.Passive.MinSamples < 1 {
			errs = append(errs, errors.New("health.passive.min_samples invalid: must be >= 1"))
		}

		if c.Health.Passive.MinSamples > c.Health.Passive.WindowSize {
			errs = append(errs, errors.New("health.passive.min_samples invalid: must be <= health.passive.window_size"))
		}

		if c.Health.Passive.Threshold <= 0 || c.Health.Passive.Threshold > 1 {
			errs = append(errs, errors.New("health.passive.threshold invalid: must be in (0, 1]"))
		}

		if c.Health.Passive.EjectionDuration < time.Second || c.Health.Passive.EjectionDuration > 10*time.Minute {
			errs = append(errs, errors.New("health.passive.ejection_duration invalid: must be between 1s and 10m"))
		}
	}

	seen := make(map[string]int, len(c.Backends))
	for i, b := range c.Backends {
		if b.URL == "" {
			errs = append(errs, fmt.Errorf("backends[%d].url: required", i))
		} else {
			u, err := url.Parse(b.URL)
			if err != nil {
				errs = append(errs, fmt.Errorf("backends[%d].url: %w", i, err))
			} else {
				if u.Scheme != "http" && u.Scheme != "https" {
					errs = append(errs, fmt.Errorf("backends[%d].url: scheme must be http or https (got %q)", i, u.Scheme))
				}

				if u.Host == "" {
					errs = append(errs, fmt.Errorf("backends[%d].url: host required", i))
				}
			}

			if prev, ok := seen[b.URL]; ok {
				errs = append(errs, fmt.Errorf("backends: duplicate url %q at indexes %d and %d", b.URL, prev, i))
			} else {
				seen[b.URL] = i
			}
		}

		if b.Weight < 1 || b.Weight > 1000 {
			errs = append(errs, fmt.Errorf("backends[%d].weight: must be in [1, 1000] (got %d)", i, b.Weight))
		}
	}

	for i, m := range c.Middlewares {
		if strings.TrimSpace(m.Name) == "" {
			errs = append(errs, fmt.Errorf("middlewares[%d].name: required", i))
		}
	}

	return errors.Join(errs...)
}
