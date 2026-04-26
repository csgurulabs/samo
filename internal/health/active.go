package health

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/techgurulabs/samo/internal/backend"
	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

type probeResult struct {
	ok     bool
	status int
	reason string
}

// ActiveChecker periodically probes each backend and flips its alive bit.
type ActiveChecker struct {
	cfg      config.ActiveHealthConfig
	pool     *backend.Pool
	logger   *slog.Logger
	recorder *metrics.Recorder
	wg       sync.WaitGroup
}

func NewActiveChecker(cfg config.ActiveHealthConfig, pool *backend.Pool, logger *slog.Logger, recorder *metrics.Recorder) *ActiveChecker {
	return &ActiveChecker{
		cfg:      cfg,
		pool:     pool,
		logger:   logger,
		recorder: recorder,
	}
}

func (c *ActiveChecker) Start(ctx context.Context) {
	if !c.cfg.Enabled {
		c.logger.Info("active health check disabled")
		return
	}

	backends := c.pool.Snapshot()
	c.logger.Info(
		"active health checker started",
		"backends", len(backends),
		"interval", c.cfg.Interval,
		"path", c.cfg.Path,
	)
	for _, be := range backends {
		c.wg.Add(1)
		go c.runForBackend(ctx, be)
	}
}

func (c *ActiveChecker) Wait() { c.wg.Wait() }

func (c *ActiveChecker) runForBackend(ctx context.Context, be *backend.Backend) {
	defer c.wg.Done()

	var jitter time.Duration
	if jitterMax := c.cfg.Interval / 10; jitterMax > 0 {
		jitter = time.Duration(rand.Int64N(int64(jitterMax)))
	}
	select {
	case <-time.After(jitter):
	case <-ctx.Done():
		return
	}

	client := &http.Client{Timeout: c.cfg.Timeout}
	ticker := time.NewTicker(c.cfg.Interval)
	defer ticker.Stop()

	var consecutivePass int
	var consecutiveFail int
	backendURL := be.URL().String()
	probeURL := backendURL + c.cfg.Path

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("active health checker stopped", "backend", backendURL)
			return
		case <-ticker.C:
		}

		start := time.Now()
		result := c.probe(ctx, client, probeURL)
		c.recorder.ObserveHealthCheck(backendURL, result.ok, time.Since(start))
		c.logger.Debug("probe", "backend", backendURL, "ok", result.ok, "status", result.status)

		if result.ok {
			consecutiveFail = 0
			consecutivePass++
			if consecutivePass >= c.cfg.HealthyThreshold && !be.Alive() {
				be.SetAlive(true)
				c.logger.Info("backend healthy", "backend", backendURL)
				consecutivePass = 0
			}
			continue
		}

		consecutivePass = 0
		consecutiveFail++
		if consecutiveFail >= c.cfg.UnhealthyThreshold && be.Alive() {
			be.SetAlive(false)
			c.logger.Warn("backend unhealthy", "backend", backendURL, "reason", result.reason)
			consecutiveFail = 0
		}
	}
}

func (c *ActiveChecker) probe(ctx context.Context, client *http.Client, url string) probeResult {
	reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return probeResult{reason: err.Error()}
	}
	req.Header.Set("User-Agent", "samo-healthcheck/1")

	resp, err := client.Do(req)
	if err != nil {
		return probeResult{reason: err.Error()}
	}
	defer resp.Body.Close()

	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return probeResult{status: resp.StatusCode, reason: err.Error()}
	}

	if resp.StatusCode != c.cfg.ExpectedStatus {
		return probeResult{
			status: resp.StatusCode,
			reason: fmt.Sprintf("unexpected status %d", resp.StatusCode),
		}
	}

	return probeResult{ok: true, status: resp.StatusCode}
}
