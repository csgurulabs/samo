package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/csgurulabs/samo/internal/backend"
	"github.com/csgurulabs/samo/internal/balancer"
	"github.com/csgurulabs/samo/internal/config"
	"github.com/csgurulabs/samo/internal/health"
	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/proxy"
	"github.com/csgurulabs/samo/internal/reload"
	appruntime "github.com/csgurulabs/samo/internal/runtime"
	"github.com/csgurulabs/samo/internal/server"
	logpkg "github.com/csgurulabs/samo/internal/telemetry/log"
	"github.com/csgurulabs/samo/internal/telemetry/metrics"
)

func main() {
	configPath := flag.String("config", "", "path to YAML config")
	version := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *version {
		fmt.Println(Version)
		os.Exit(0)
	}

	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "-config flag required")
		flag.CommandLine.SetOutput(os.Stderr)
		flag.Usage()
		os.Exit(2)
	}

	cfg, err := config.New(*configPath).Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	logger, levelVar, err := logpkg.New(cfg.Telemetry.Log, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	slog.SetDefault(logger)

	rt := appruntime.New(nil)
	reg := metrics.New(func() []metrics.PoolEntry {
		rev := rt.Current()
		if rev == nil || rev.Pool == nil {
			return nil
		}
		backends := rev.Pool.Snapshot()
		out := make([]metrics.PoolEntry, 0, len(backends))
		for _, be := range backends {
			out = append(out, metrics.PoolEntry{
				URL:   be.URL().String(),
				Alive: be.Alive(),
				Conns: be.Conns(),
			})
		}
		return out
	})
	recorder := reg.Recorder()
	recorder.SetBuildInfo(Version)
	metrics.SetDefault(recorder)

	upstreamErrH := proxy.UpstreamErrorHandler(logger)
	pool, err := backend.NewPool(cfg.Backends, upstreamErrH, cfg.Health.Passive, logger, recorder)
	if err != nil {
		logger.Error("pool init failed", "err", err)
		os.Exit(1)
	}

	bal, err := balancer.New(cfg.Balancer, pool)
	if err != nil {
		logger.Error("balancer init failed", "err", err)
		os.Exit(1)
	}

	logger.Info("pool and balancer ready",
		"backends", len(cfg.Backends),
		"balancer", bal.Name(),
	)
	proxyHandler := proxy.Handler(func() balancer.Balancer {
		rev := rt.Current()
		if rev == nil {
			return nil
		}
		return rev.Balancer
	}, logger)

	chain, err := middleware.BuildChain(middlewareConfigs(cfg.Middlewares), proxyHandler)
	if err != nil {
		logger.Error("middleware chain init failed", "err", err)
		os.Exit(1)
	}
	logger.Info("middleware chain ready", "middlewares", middlewareNames(cfg.Middlewares))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)

	checkerCtx, checkerCancel := context.WithCancel(ctx)
	checker := health.NewActiveChecker(cfg.Health.Active, pool, logger, recorder)
	checker.Start(checkerCtx)

	rt.Apply(&appruntime.Revision{
		Pool:          pool,
		Balancer:      bal,
		Checker:       checker,
		CheckerCancel: checkerCancel,
	})

	var metricsHandler http.Handler
	metricsPath := cfg.Telemetry.Metrics.Path
	if cfg.Telemetry.Metrics.Enabled {
		metricsHandler = reg.Handler()
	}

	srv, err := server.New(cfg.Server, logger, chain, metricsHandler, metricsPath)
	if err != nil {
		logger.Error("server init failed", "err", err)
		os.Exit(1)
	}

	reloader := reload.New(*configPath, cfg, rt, srv, recorder, levelVar, logger)
	go reloader.Run(ctx)

	logger.Info("samo starting",
		"version", Version,
		"listen", cfg.Server.Listen,
		"tls", cfg.Server.TLS.Enabled,
		"metrics", cfg.Telemetry.Metrics.Enabled,
	)
	err = srv.Run(ctx)
	stop()
	cur := rt.Current()
	if cur != nil && cur.CheckerCancel != nil {
		cur.CheckerCancel()
	}
	if cur != nil && cur.Checker != nil {
		cur.Checker.Wait()
	}
	if err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}

	logger.Info("samo stopped cleanly")
}
