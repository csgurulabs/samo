package config

import (
	"errors"
	"fmt"
	"net/url"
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

	return errors.Join(errs...)
}
