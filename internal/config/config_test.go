package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaults_PopulatesNonZero(t *testing.T) {
	t.Parallel()

	cfg := Defaults()

	if cfg.Server.Listen == "" {
		t.Fatal("expected server.listen to be populated")
	}

	if cfg.Server.ReadHeaderTimeout <= 0 {
		t.Fatal("expected server.read_header_timeout to be > 0")
	}

	if cfg.Server.ReadTimeout <= 0 {
		t.Fatal("expected server.read_timeout to be > 0")
	}

	if cfg.Server.WriteTimeout <= 0 {
		t.Fatal("expected server.write_timeout to be > 0")
	}

	if cfg.Server.IdleTimeout <= 0 {
		t.Fatal("expected server.idle_timeout to be > 0")
	}

	if cfg.Server.MaxHeaderBytes <= 0 {
		t.Fatal("expected server.max_header_bytes to be > 0")
	}

	if cfg.Server.ShutdownTimeout <= 0 {
		t.Fatal("expected server.shutdown_timeout to be > 0")
	}

	if cfg.Telemetry.Log.Level == "" {
		t.Fatal("expected telemetry.log.level to be populated")
	}

	if cfg.Telemetry.Log.Format == "" {
		t.Fatal("expected telemetry.log.format to be populated")
	}
}

func TestLoader_Load_MinimalYAML(t *testing.T) {
	t.Parallel()

	cfg, err := New(filepath.Join("testdata", "minimal.yaml")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Server.Listen != ":8080" {
		t.Fatalf("Server.Listen = %q, want %q", cfg.Server.Listen, ":8080")
	}

	if cfg.Telemetry.Log.Level != "info" {
		t.Fatalf("Telemetry.Log.Level = %q, want %q", cfg.Telemetry.Log.Level, "info")
	}

	if cfg.Telemetry.Log.Format != "json" {
		t.Fatalf("Telemetry.Log.Format = %q, want %q", cfg.Telemetry.Log.Format, "json")
	}

	if cfg.Server.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("Server.ReadHeaderTimeout = %s, want %s", cfg.Server.ReadHeaderTimeout, 5*time.Second)
	}
}

func TestLoader_Load_EnvOverride(t *testing.T) {
	t.Setenv("SAMO_SERVER__LISTEN", ":9090")

	cfg, err := New(filepath.Join("testdata", "minimal.yaml")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Server.Listen != ":9090" {
		t.Fatalf("Server.Listen = %q, want %q", cfg.Server.Listen, ":9090")
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		mutate      func(*Config)
		wantContain string
	}{
		{
			name: "missing listen",
			mutate: func(cfg *Config) {
				cfg.Server.Listen = ""
			},
			wantContain: "server.listen required",
		},
		{
			name: "invalid log level",
			mutate: func(cfg *Config) {
				cfg.Telemetry.Log.Level = "trace"
			},
			wantContain: "telemetry.log.level invalid",
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := Defaults()
			tt.mutate(cfg)

			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate() error = nil, want non-nil")
			}

			if !strings.Contains(err.Error(), tt.wantContain) {
				t.Fatalf("Validate() error = %q, want substring %q", err.Error(), tt.wantContain)
			}
		})
	}
}
