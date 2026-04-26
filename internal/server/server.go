package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/techgurulabs/samo/internal/config"
)

// Server wraps http.Server with config and logging.
type Server struct {
	srv             *http.Server
	logger          *slog.Logger
	shutdownTimeout time.Duration
	tlsEnabled      bool
	certFile        string
	keyFile         string
	certPtr         atomic.Pointer[tls.Certificate]
}

// New creates a new HTTP server. proxyHandler handles all paths except /healthz.
func New(
	cfg config.ServerConfig,
	logger *slog.Logger,
	proxyHandler http.Handler,
	metricsHandler http.Handler,
	metricsPath string,
) (*Server, error) {
	mux := http.NewServeMux()
	mux.Handle("/healthz", HealthHandler())
	if metricsHandler != nil {
		if metricsPath == "" || metricsPath == "/healthz" || metricsPath == "/" {
			return nil, fmt.Errorf("invalid metrics path: %q", metricsPath)
		}
		mux.Handle(metricsPath, metricsHandler)
	}
	mux.Handle("/", proxyHandler)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
		BaseContext: func(net.Listener) context.Context {
			return context.Background()
		},
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	s := &Server{
		srv:             srv,
		logger:          logger,
		shutdownTimeout: cfg.ShutdownTimeout,
		tlsEnabled:      cfg.TLS.Enabled,
		certFile:        cfg.TLS.CertFile,
		keyFile:         cfg.TLS.KeyFile,
	}

	if cfg.TLS.Enabled {
		cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load cert: %w", err)
		}
		s.certPtr.Store(&cert)
		srv.TLSConfig = &tls.Config{
			MinVersion: parseMinVersion(cfg.TLS.MinVersion),
			GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				return s.certPtr.Load(), nil
			},
		}
	}

	return s, nil
}

// Run starts the server and shuts it down gracefully when the context is canceled.
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		var err error
		if s.tlsEnabled {
			err = s.srv.ListenAndServeTLS("", "")
		} else {
			err = s.srv.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("listen and serve: %w", err)
			return
		}

		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	s.logger.Info("shutdown initiated", "timeout", s.shutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()

	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	if err := <-errCh; err != nil {
		return err
	}

	s.logger.Info("server stopped")
	return nil
}

func (s *Server) ReloadCert(certFile, keyFile string) error {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return fmt.Errorf("load cert: %w", err)
	}
	s.certPtr.Store(&cert)
	s.logger.Info("tls certificate reloaded", "cert", certFile)
	return nil
}

func parseMinVersion(version string) uint16 {
	switch version {
	case "1.3":
		return tls.VersionTLS13
	default:
		return tls.VersionTLS12
	}
}
