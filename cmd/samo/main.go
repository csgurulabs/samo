package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/balancer"
	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/health"
	"github.com/techgurulabs/samo/internal/proxy"
	"github.com/techgurulabs/samo/internal/server"
	logpkg "github.com/techgurulabs/samo/internal/telemetry/log"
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

	logger, err := logpkg.New(cfg.Telemetry.Log, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	slog.SetDefault(logger)
	logger.Info("samo starting", "version", Version, "listen", cfg.Server.Listen, "tls", cfg.Server.TLS.Enabled)

	upstreamErrH := proxy.UpstreamErrorHandler(logger)
	pool, err := backend.NewPool(cfg.Backends, upstreamErrH, cfg.Health.Passive, logger)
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
	proxyHandler := proxy.Handler(bal, logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)

	checker := health.NewActiveChecker(cfg.Health.Active, pool, logger)
	checker.Start(ctx)

	srv := server.New(cfg.Server, logger, proxyHandler)
	err = srv.Run(ctx)
	stop()
	checker.Wait()
	if err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}

	logger.Info("samo stopped cleanly")
}
