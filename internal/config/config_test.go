package config

import (
	"os"
	"path/filepath"
	"reflect"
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

	if !cfg.Telemetry.Metrics.Enabled {
		t.Fatal("expected telemetry.metrics.enabled to be true")
	}

	if cfg.Telemetry.Metrics.Path == "" {
		t.Fatal("expected telemetry.metrics.path to be populated")
	}
}

func TestDefaults_BalancerRoundRobin(t *testing.T) {
	t.Parallel()

	cfg := Defaults()

	if cfg.Balancer != "roundrobin" {
		t.Fatalf("Balancer = %q, want %q", cfg.Balancer, "roundrobin")
	}
}

func TestDefaults_MatchesSpec(t *testing.T) {
	t.Parallel()

	cfg := Defaults()

	if !cfg.Health.Active.Enabled {
		t.Fatal("Health.Active.Enabled = false, want true")
	}

	if cfg.Health.Active.Path != "/healthz" {
		t.Fatalf("Health.Active.Path = %q, want %q", cfg.Health.Active.Path, "/healthz")
	}

	if cfg.Health.Active.Interval != 5*time.Second {
		t.Fatalf("Health.Active.Interval = %s, want %s", cfg.Health.Active.Interval, 5*time.Second)
	}

	if cfg.Health.Active.Timeout != 2*time.Second {
		t.Fatalf("Health.Active.Timeout = %s, want %s", cfg.Health.Active.Timeout, 2*time.Second)
	}

	if cfg.Health.Active.HealthyThreshold != 2 {
		t.Fatalf("Health.Active.HealthyThreshold = %d, want %d", cfg.Health.Active.HealthyThreshold, 2)
	}

	if cfg.Health.Active.UnhealthyThreshold != 3 {
		t.Fatalf("Health.Active.UnhealthyThreshold = %d, want %d", cfg.Health.Active.UnhealthyThreshold, 3)
	}

	if cfg.Health.Active.ExpectedStatus != httpStatusOK {
		t.Fatalf("Health.Active.ExpectedStatus = %d, want %d", cfg.Health.Active.ExpectedStatus, httpStatusOK)
	}

	if !cfg.Health.Passive.Enabled {
		t.Fatal("Health.Passive.Enabled = false, want true")
	}

	if cfg.Health.Passive.WindowSize != 20 {
		t.Fatalf("Health.Passive.WindowSize = %d, want %d", cfg.Health.Passive.WindowSize, 20)
	}

	if cfg.Health.Passive.MinSamples != 10 {
		t.Fatalf("Health.Passive.MinSamples = %d, want %d", cfg.Health.Passive.MinSamples, 10)
	}

	if cfg.Health.Passive.Threshold != 0.5 {
		t.Fatalf("Health.Passive.Threshold = %f, want %f", cfg.Health.Passive.Threshold, 0.5)
	}

	if cfg.Health.Passive.EjectionDuration != 30*time.Second {
		t.Fatalf("Health.Passive.EjectionDuration = %s, want %s", cfg.Health.Passive.EjectionDuration, 30*time.Second)
	}

	if cfg.Server.TLS.Enabled {
		t.Fatal("Server.TLS.Enabled = true, want false")
	}

	if cfg.Server.TLS.MinVersion != "1.2" {
		t.Fatalf("Server.TLS.MinVersion = %q, want %q", cfg.Server.TLS.MinVersion, "1.2")
	}

	if !cfg.Telemetry.Metrics.Enabled {
		t.Fatal("Telemetry.Metrics.Enabled = false, want true")
	}

	if cfg.Telemetry.Metrics.Path != "/metrics" {
		t.Fatalf("Telemetry.Metrics.Path = %q, want %q", cfg.Telemetry.Metrics.Path, "/metrics")
	}
}

func TestDefaults_MetricsEnabled(t *testing.T) {
	t.Parallel()

	cfg := Defaults()
	if !cfg.Telemetry.Metrics.Enabled {
		t.Fatal("Telemetry.Metrics.Enabled = false, want true")
	}
	if cfg.Telemetry.Metrics.Path != "/metrics" {
		t.Fatalf("Telemetry.Metrics.Path = %q, want /metrics", cfg.Telemetry.Metrics.Path)
	}
}

func TestValidate_Metrics_Disabled_AllowsEmptyPath(t *testing.T) {
	t.Parallel()

	cfg := Defaults()
	cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
	cfg.Telemetry.Metrics.Enabled = false
	cfg.Telemetry.Metrics.Path = ""

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v, want nil", err)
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
			name: "metrics path not starting slash",
			mutate: func(cfg *Config) {
				cfg.Telemetry.Metrics.Path = "metrics"
			},
			wantContain: "telemetry.metrics.path must start with /",
		},
		{
			name: "metrics path healthz collision",
			mutate: func(cfg *Config) {
				cfg.Telemetry.Metrics.Path = "/healthz"
			},
			wantContain: "telemetry.metrics.path must not collide",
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

func TestValidate_TLS_MissingCertFile(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Server.TLS.Enabled = true
	cfg.Server.TLS.KeyFile = filepath.Join(t.TempDir(), "server.key")
	if err := os.WriteFile(cfg.Server.TLS.KeyFile, []byte("key"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "server.tls.cert_file required") {
		t.Fatalf("Validate() error = %v, want missing cert_file error", err)
	}
}

func TestValidate_TLS_BadMinVersion(t *testing.T) {
	t.Parallel()

	cfg := validTLSConfig(t)
	cfg.Server.TLS.MinVersion = "1.1"

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "server.tls.min_version invalid") {
		t.Fatalf("Validate() error = %v, want bad min_version error", err)
	}
}

func TestValidate_TLS_NonExistentFile(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Server.TLS.Enabled = true
	cfg.Server.TLS.CertFile = filepath.Join(t.TempDir(), "missing.crt")
	cfg.Server.TLS.KeyFile = filepath.Join(t.TempDir(), "missing.key")

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "server.tls.cert_file:") {
		t.Fatalf("Validate() error = %v, want missing cert file error", err)
	}
}

func TestValidate_TLS_ValidTriple(t *testing.T) {
	t.Parallel()

	cfg := validTLSConfig(t)

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidate_HealthActive_PathWithoutSlash(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Health.Active.Path = "healthz"

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "health.active.path invalid") {
		t.Fatalf("Validate() error = %v, want path error", err)
	}
}

func TestValidate_HealthActive_TimeoutGreaterThanOrEqualToInterval(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Health.Active.Interval = 2 * time.Second
	cfg.Health.Active.Timeout = 2 * time.Second

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "health.active.timeout invalid: must be < health.active.interval") {
		t.Fatalf("Validate() error = %v, want timeout/interval error", err)
	}
}

func TestValidate_HealthActive_ThresholdOutOfRange(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Health.Active.HealthyThreshold = 0

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "health.active.healthy_threshold invalid") {
		t.Fatalf("Validate() error = %v, want healthy threshold error", err)
	}
}

func TestValidate_HealthActive_ValidCase(t *testing.T) {
	t.Parallel()

	cfg := validConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidate_HealthPassive_WindowMinInvariant(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Health.Passive.WindowSize = 10
	cfg.Health.Passive.MinSamples = 11

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "health.passive.min_samples invalid: must be <= health.passive.window_size") {
		t.Fatalf("Validate() error = %v, want min/window error", err)
	}
}

func TestValidate_HealthPassive_ThresholdOutOfRange(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.Health.Passive.Threshold = 0

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "health.passive.threshold invalid") {
		t.Fatalf("Validate() error = %v, want threshold error", err)
	}
}

func TestValidate_HealthPassive_ValidCase(t *testing.T) {
	t.Parallel()

	cfg := validConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

const httpStatusOK = 200

func validConfig() *Config {
	cfg := Defaults()
	cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
	return cfg
}

func validTLSConfig(t *testing.T) *Config {
	t.Helper()

	cfg := validConfig()
	cfg.Server.TLS.Enabled = true
	cfg.Server.TLS.CertFile = filepath.Join(t.TempDir(), "server.crt")
	cfg.Server.TLS.KeyFile = filepath.Join(t.TempDir(), "server.key")
	if err := os.WriteFile(cfg.Server.TLS.CertFile, []byte("cert"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	if err := os.WriteFile(cfg.Server.TLS.KeyFile, []byte("key"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	return cfg
}

func writeYAML(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "samo.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

const middlewaresBase = `
backends:
  - url: "http://127.0.0.1:10001"
`

func TestLoader_Middlewares_DefaultWhenAbsent(t *testing.T) {
	t.Parallel()

	cfg, err := New(writeYAML(t, middlewaresBase)).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(cfg.Middlewares, DefaultMiddlewares()) {
		t.Fatalf("Middlewares = %+v, want %+v", cfg.Middlewares, DefaultMiddlewares())
	}
}

func TestLoader_Middlewares_FromFile(t *testing.T) {
	t.Parallel()

	cfg, err := New(writeYAML(t, middlewaresBase+`
middlewares:
  - name: requestid
  - name: ratelimit
    config:
      rps: 100
      burst: 200
`)).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Middlewares) != 2 || cfg.Middlewares[0].Name != "requestid" || cfg.Middlewares[1].Name != "ratelimit" {
		t.Fatalf("Middlewares = %+v, want [requestid ratelimit]", cfg.Middlewares)
	}
	if cfg.Middlewares[0].Config != nil {
		t.Fatalf("requestid config = %v, want nil", cfg.Middlewares[0].Config)
	}
	rl := cfg.Middlewares[1].Config
	if rl["rps"] != 100 || rl["burst"] != 200 {
		t.Fatalf("ratelimit config = %v, want rps=100 burst=200", rl)
	}
}

func TestLoader_Middlewares_EmptyListDisablesChain(t *testing.T) {
	t.Parallel()

	cfg, err := New(writeYAML(t, middlewaresBase+"middlewares: []\n")).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Middlewares) != 0 {
		t.Fatalf("Middlewares = %+v, want empty", cfg.Middlewares)
	}
}

func TestValidate_Middlewares_NameRequired(t *testing.T) {
	t.Parallel()

	cfg := Defaults()
	cfg.Backends = []BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
	cfg.Middlewares = []MiddlewareConfig{{Name: "logging"}, {Name: " "}}

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "middlewares[1].name: required") {
		t.Fatalf("Validate() error = %v, want middlewares[1].name required", err)
	}
}
