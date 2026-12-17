package reload

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/csgurulabs/samo/internal/backend"
	"github.com/csgurulabs/samo/internal/balancer"
	"github.com/csgurulabs/samo/internal/config"
	"github.com/csgurulabs/samo/internal/health"
	"github.com/csgurulabs/samo/internal/proxy"
	appruntime "github.com/csgurulabs/samo/internal/runtime"
	"github.com/csgurulabs/samo/internal/server"
)

func TestReloadOnce_NewBackend_AppliedToRuntime(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "samo.yaml")
	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001"})

	cfg := mustLoadConfig(t, path)
	rt, srv, levelVar, logger := testReloaderDeps(t, cfg)
	oldCtx, oldCancel := context.WithCancel(context.Background())
	rt.Apply(&appruntime.Revision{CheckerCancel: oldCancel})

	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001", "http://127.0.0.1:10002", "http://127.0.0.1:10003"})
	r := New(path, cfg, rt, srv, nil, levelVar, logger)
	if err := r.ReloadOnce(context.Background()); err != nil {
		t.Fatalf("ReloadOnce() error = %v", err)
	}

	if got := rt.Current().Pool.Len(); got != 3 {
		t.Fatalf("Pool.Len() = %d, want 3", got)
	}
	if oldCtx.Err() == nil {
		t.Fatal("old checker cancel was not called")
	}
}

func TestReloadOnce_BadYAML_KeepsOldConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "samo.yaml")
	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001"})
	cfg := mustLoadConfig(t, path)
	rt, srv, levelVar, logger := testReloaderDeps(t, cfg)
	oldRev := rt.Current()

	if err := os.WriteFile(path, []byte("garbage: ["), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	r := New(path, cfg, rt, srv, nil, levelVar, logger)
	if err := r.ReloadOnce(context.Background()); err == nil {
		t.Fatal("ReloadOnce() error = nil, want non-nil")
	}
	if got := rt.Current(); got != oldRev {
		t.Fatalf("runtime changed on bad YAML")
	}
}

func TestReloadOnce_ValidationFail_KeepsOldConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "samo.yaml")
	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001"})
	cfg := mustLoadConfig(t, path)
	rt, srv, levelVar, logger := testReloaderDeps(t, cfg)
	oldRev := rt.Current()

	writeReloadConfig(t, path, "info", "foo", []string{"http://127.0.0.1:10001"})
	r := New(path, cfg, rt, srv, nil, levelVar, logger)
	if err := r.ReloadOnce(context.Background()); err == nil {
		t.Fatal("ReloadOnce() error = nil, want non-nil")
	}
	if got := rt.Current(); got != oldRev {
		t.Fatalf("runtime changed on validation failure")
	}
}

func TestReloadOnce_ListenChange_WarnsButSucceeds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "samo.yaml")
	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001"})
	cfg := mustLoadConfig(t, path)
	var logs bytes.Buffer
	rt, srv, levelVar, _ := testReloaderDeps(t, cfg)
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	content := reloadConfigYAML("info", "roundrobin", []string{"http://127.0.0.1:10001"})
	content = strings.Replace(content, `listen: ":8080"`, `listen: ":9090"`, 1)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	r := New(path, cfg, rt, srv, nil, levelVar, logger)
	if err := r.ReloadOnce(context.Background()); err != nil {
		t.Fatalf("ReloadOnce() error = %v", err)
	}
	if !strings.Contains(logs.String(), "server.listen change requires restart, ignored") {
		t.Fatalf("logs = %q, want listen warning", logs.String())
	}
}

func TestReloadOnce_LogLevelChange_AppliesViaLevelVar(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "samo.yaml")
	writeReloadConfig(t, path, "info", "roundrobin", []string{"http://127.0.0.1:10001"})
	cfg := mustLoadConfig(t, path)
	rt, srv, levelVar, logger := testReloaderDeps(t, cfg)

	writeReloadConfig(t, path, "debug", "roundrobin", []string{"http://127.0.0.1:10001"})
	r := New(path, cfg, rt, srv, nil, levelVar, logger)
	if err := r.ReloadOnce(context.Background()); err != nil {
		t.Fatalf("ReloadOnce() error = %v", err)
	}
	if got := levelVar.Level(); got != slog.LevelDebug {
		t.Fatalf("level = %s, want debug", got)
	}
}

func TestRun_ReturnsOnContextCancel(t *testing.T) {
	t.Parallel()

	cfg := config.Defaults()
	cfg.Backends = []config.BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
	rt, srv, levelVar, logger := testReloaderDeps(t, cfg)
	r := New("missing.yaml", cfg, rt, srv, nil, levelVar, logger)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx)
	}()
	cancel()

	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("Run() did not return after context cancel")
	}
}

func TestDiffNonReloadable_AllWarnings(t *testing.T) {
	t.Parallel()

	oldCfg := config.Defaults()
	oldCfg.Backends = []config.BackendConfig{{URL: "http://127.0.0.1:10001", Weight: 1}}
	newCfg := *oldCfg
	newCfg.Server.Listen = ":9090"
	newCfg.Server.ReadHeaderTimeout = 2 * time.Second
	newCfg.Server.MaxHeaderBytes = 2048
	newCfg.Server.ShutdownTimeout = 10 * time.Second
	newCfg.Server.TLS.Enabled = true
	newCfg.Server.TLS.MinVersion = "1.3"
	newCfg.Telemetry.Log.Format = "text"
	newCfg.Telemetry.Metrics.Path = "/prometheus"
	newCfg.Middlewares = []config.MiddlewareConfig{{Name: "recovery"}}

	warns := diffNonReloadable(oldCfg, &newCfg)
	for _, want := range []string{
		"server.listen change requires restart, ignored",
		"server timeout change requires restart, ignored",
		"server.max_header_bytes change requires restart, ignored",
		"server.shutdown_timeout change requires restart, ignored",
		"server.tls.enabled change requires restart, ignored",
		"server.tls.min_version change requires restart, ignored",
		"telemetry.log.format change requires restart, ignored",
		"telemetry.metrics change requires restart, ignored",
		"middlewares change requires restart, ignored",
	} {
		if !containsString(warns, want) {
			t.Fatalf("warnings missing %q: %#v", want, warns)
		}
	}
}

func TestApplyLogLevel_InvalidReturnsErr(t *testing.T) {
	t.Parallel()

	r := &Reloader{levelVar: new(slog.LevelVar)}
	if err := r.applyLogLevel("trace"); err == nil {
		t.Fatal("applyLogLevel() error = nil, want non-nil")
	}
}

func TestStopOldChecker_NilSafe(t *testing.T) {
	t.Parallel()

	stopOldChecker(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	stopOldChecker(slog.New(slog.NewTextHandler(io.Discard, nil)), &appruntime.Revision{})
}

func testReloaderDeps(t *testing.T, cfg *config.Config) (*appruntime.Runtime, *server.Server, *slog.LevelVar, *slog.Logger) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	levelVar := new(slog.LevelVar)
	levelVar.Set(slog.LevelInfo)
	pool, err := backend.NewPool(cfg.Backends, proxy.UpstreamErrorHandler(logger), cfg.Health.Passive, logger, nil)
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	bal, err := balancer.New(cfg.Balancer, pool)
	if err != nil {
		t.Fatalf("balancer.New() error = %v", err)
	}
	checker := health.NewActiveChecker(cfg.Health.Active, pool, logger, nil)
	rt := appruntime.New(&appruntime.Revision{Pool: pool, Balancer: bal, Checker: checker, CheckerCancel: func() {}})
	srv, err := server.New(cfg.Server, logger, httpHandler{}, nil, "")
	if err != nil {
		t.Fatalf("server.New() error = %v", err)
	}
	return rt, srv, levelVar, logger
}

type httpHandler struct{}

func (httpHandler) ServeHTTP(http.ResponseWriter, *http.Request) {}

func mustLoadConfig(t *testing.T, path string) *config.Config {
	t.Helper()

	cfg, err := config.New(path).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return cfg
}

func writeReloadConfig(t *testing.T, path, level, balancerName string, backends []string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(reloadConfigYAML(level, balancerName, backends)), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

func reloadConfigYAML(level, balancerName string, backends []string) string {
	var b strings.Builder
	b.WriteString(`server:
  listen: ":8080"
telemetry:
  log:
    level: ` + level + `
    format: json
  metrics:
    enabled: true
    path: /metrics
balancer: ` + balancerName + `
health:
  active:
    enabled: false
  passive:
    enabled: false
backends:
`)
	for _, backendURL := range backends {
		b.WriteString(`  - url: "` + backendURL + `"
    weight: 1
`)
	}
	return b.String()
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
