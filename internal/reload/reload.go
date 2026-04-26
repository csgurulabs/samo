package reload

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/balancer"
	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/health"
	"github.com/techgurulabs/samo/internal/proxy"
	appruntime "github.com/techgurulabs/samo/internal/runtime"
	"github.com/techgurulabs/samo/internal/server"
	logpkg "github.com/techgurulabs/samo/internal/telemetry/log"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

// Reloader listens for SIGHUP and rebuilds Runtime revisions on demand.
type Reloader struct {
	configPath string
	initial    *config.Config
	current    *config.Config

	runtime  *appruntime.Runtime
	server   *server.Server
	recorder *metrics.Recorder
	levelVar *slog.LevelVar
	logger   *slog.Logger
}

func New(
	configPath string,
	initial *config.Config,
	rt *appruntime.Runtime,
	srv *server.Server,
	recorder *metrics.Recorder,
	levelVar *slog.LevelVar,
	logger *slog.Logger,
) *Reloader {
	return &Reloader{
		configPath: configPath,
		initial:    initial,
		current:    initial,
		runtime:    rt,
		server:     srv,
		recorder:   recorder,
		levelVar:   levelVar,
		logger:     logger,
	}
}

// Run blocks until ctx.Done(); on each SIGHUP it triggers ReloadOnce.
func (r *Reloader) Run(ctx context.Context) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGHUP)
	defer signal.Stop(sigCh)

	for {
		select {
		case <-ctx.Done():
			return
		case <-sigCh:
			if err := r.ReloadOnce(ctx); err != nil {
				r.logger.Error("config reload failed", "err", err)
				r.recorder.ObserveReload(false)
			} else {
				r.logger.Info("config reloaded")
				r.recorder.ObserveReload(true)
			}
		}
	}
}

// ReloadOnce performs a single reload cycle.
func (r *Reloader) ReloadOnce(ctx context.Context) error {
	newCfg, err := config.New(r.configPath).Load()
	if err != nil {
		return err
	}

	for _, msg := range diffNonReloadable(r.current, newCfg) {
		r.logger.Warn(msg)
	}

	upstreamErrH := proxy.UpstreamErrorHandler(r.logger)
	newPool, err := backend.NewPool(newCfg.Backends, upstreamErrH, newCfg.Health.Passive, r.logger, r.recorder)
	if err != nil {
		return err
	}

	newBalancer, err := balancer.New(newCfg.Balancer, newPool)
	if err != nil {
		return err
	}

	checkerCtx, checkerCancel := context.WithCancel(ctx)
	newChecker := health.NewActiveChecker(newCfg.Health.Active, newPool, r.logger, r.recorder)
	newChecker.Start(checkerCtx)

	oldRev := r.runtime.Apply(&appruntime.Revision{
		Pool:          newPool,
		Balancer:      newBalancer,
		Checker:       newChecker,
		CheckerCancel: checkerCancel,
	})
	stopOldChecker(r.logger, oldRev)

	if r.current != nil && r.current.Server.TLS.Enabled && newCfg.Server.TLS.Enabled {
		if err := r.server.ReloadCert(newCfg.Server.TLS.CertFile, newCfg.Server.TLS.KeyFile); err != nil {
			r.logger.Error("tls cert reload failed", "err", err)
			return err
		}
	}

	if err := r.applyLogLevel(newCfg.Telemetry.Log.Level); err != nil {
		r.logger.Warn("telemetry.log.level reload failed, ignored", "err", err)
	}

	r.current = newCfg
	return nil
}

func (r *Reloader) applyLogLevel(level string) error {
	if r.levelVar == nil {
		return nil
	}
	parsed, err := logpkg.ParseLevel(level)
	if err != nil {
		return fmt.Errorf("parse log level: %w", err)
	}
	r.levelVar.Set(parsed)
	return nil
}

func stopOldChecker(logger *slog.Logger, rev *appruntime.Revision) {
	if rev == nil {
		return
	}
	if rev.CheckerCancel != nil {
		rev.CheckerCancel()
	}
	if rev.Checker == nil {
		return
	}
	go func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			rev.Checker.Wait()
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			logger.Warn("old checker did not exit cleanly")
		}
	}()
}
