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

func TestDefaults_BalancerRoundRobin(t *testing.T) {
	t.Parallel()

	cfg := Defaults()

	if cfg.Balancer != "roundrobin" {
		t.Fatalf("Balancer = %q, want %q", cfg.Balancer, "roundrobin")
	}
}

func TestLoader_Load_MinimalYAML(t *testing.T) {
	t.Parallel()

	cfg, err := New(filepath.Join("testdata", "with_backends.yaml")).Load()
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

	cfg, err := New(filepath.Join("testdata", "with_backends.yaml")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Server.Listen != ":9090" {
		t.Fatalf("Server.Listen = %q, want %q", cfg.Server.Listen, ":9090")
	}
}

func TestLoader_Load_WithBackends(t *testing.T) {
	t.Parallel()

	cfg, err := New(filepath.Join("testdata", "with_backends.yaml")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Balancer != "roundrobin" {
		t.Fatalf("Balancer = %q, want %q", cfg.Balancer, "roundrobin")
	}

	if len(cfg.Backends) != 2 {
		t.Fatalf("len(Backends) = %d, want %d", len(cfg.Backends), 2)
	}

	if cfg.Backends[0].URL != "http://127.0.0.1:10001" {
		t.Fatalf("Backends[0].URL = %q, want %q", cfg.Backends[0].URL, "http://127.0.0.1:10001")
	}

	if cfg.Backends[1].URL != "http://127.0.0.1:10002" {
		t.Fatalf("Backends[1].URL = %q, want %q", cfg.Backends[1].URL, "http://127.0.0.1:10002")
	}
}

func TestLoader_BackendWeightDefaultsToOne(t *testing.T) {
	t.Parallel()

	cfg, err := New(filepath.Join("testdata", "with_backends.yaml")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Backends[1].Weight != 1 {
		t.Fatalf("Backends[1].Weight = %d, want %d", cfg.Backends[1].Weight, 1)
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
		{
			name: "no backends",
			mutate: func(cfg *Config) {
				cfg.Backends = nil
			},
			wantContain: "backends: at least one required",
		},
		{
			name: "invalid backend url",
			mutate: func(cfg *Config) {
				cfg.Backends = []BackendConfig{{URL: "://bad", Weight: 1}}
			},
			wantContain: "backends[0].url",
		},
		{
			name: "backend url without scheme",
			mutate: func(cfg *Config) {
				cfg.Backends = []BackendConfig{{URL: "localhost:8080", Weight: 1}}
			},
			wantContain: "scheme must be http or https",
		},
		{
			name: "unsupported balancer",
			mutate: func(cfg *Config) {
				cfg.Balancer = "foo"
			},
			wantContain: "balancer: unsupported",
		},
		{
			name: "duplicate backend url",
			mutate: func(cfg *Config) {
				cfg.Backends = []BackendConfig{
					{URL: "http://127.0.0.1:10001", Weight: 1},
					{URL: "http://127.0.0.1:10001", Weight: 1},
				}
			},
			wantContain: "backends: duplicate url",
		},
		{
			name: "backend weight too large",
			mutate: func(cfg *Config) {
				cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 5000}}
			},
			wantContain: "backends[0].weight",
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := Defaults()
			cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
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

func TestValidate_AllBalancerNamesAllowed(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"roundrobin", "leastconn", "weighted", "iphash"} {
		name := name

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := Defaults()
			cfg.Balancer = name
			cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}

			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}
