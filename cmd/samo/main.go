package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/techgurulabs/samo/internal/config"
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
	logger.Info("samo starting", "version", Version, "listen", cfg.Server.Listen)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	srv := server.New(cfg.Server, logger)
	err = srv.Run(ctx)
	stop()
	if err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}

	logger.Info("samo stopped cleanly")
}
