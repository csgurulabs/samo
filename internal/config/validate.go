package config

import (
	"errors"
	"fmt"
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

	return errors.Join(errs...)
}
