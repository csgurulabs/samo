//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestBalancerAlgorithms(t *testing.T) {
	t.Run("leastconn all backends receive traffic", func(t *testing.T) {
		var counts [3]atomic.Int64
		backends := startIntegrationBackends(t, &counts, 40*time.Millisecond)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: leastconn
backends:
  - url: "%s"
    weight: 1
  - url: "%s"
    weight: 1
  - url: "%s"
    weight: 1
telemetry:
  log:
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		client := &http.Client{Timeout: 5 * time.Second}
		var wg sync.WaitGroup
		for i := 0; i < 300; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				resp, err := client.Get("http://" + listenAddr + "/")
				if err != nil {
					t.Errorf("client.Get() error = %v", err)
					return
				}

				_, _ = io.ReadAll(resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
			}()
		}

		wg.Wait()

		for i := 0; i < 3; i++ {
			if got := counts[i].Load(); got < 50 {
				t.Fatalf("backend %d count = %d, want >= %d", i, got, 50)
			}
		}
	})

	t.Run("weighted ratio matches weights", func(t *testing.T) {
		var counts [3]atomic.Int64
		backends := startIntegrationBackends(t, &counts, 0)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: weighted
backends:
  - url: "%s"
    weight: 1
  - url: "%s"
    weight: 2
  - url: "%s"
    weight: 3
telemetry:
  log:
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		client := &http.Client{Timeout: 2 * time.Second}
		for i := 0; i < 3000; i++ {
			resp, err := client.Get("http://" + listenAddr + "/")
			if err != nil {
				t.Fatalf("req %d: %v", i, err)
			}

			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("req %d: status %d body=%s", i, resp.StatusCode, body)
			}
		}

		assertBetween(t, counts[0].Load(), 450, 550, "backend-0")
		assertBetween(t, counts[1].Load(), 900, 1100, "backend-1")
		assertBetween(t, counts[2].Load(), 1350, 1650, "backend-2")
	})

	t.Run("iphash same client same backend", func(t *testing.T) {
		var counts [3]atomic.Int64
		backends := startIntegrationBackends(t, &counts, 0)

		listenAddr, stopFn := startSamo(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: iphash
backends:
  - url: "%s"
    weight: 1
  - url: "%s"
    weight: 1
  - url: "%s"
    weight: 1
telemetry:
  log:
    level: warn
    format: json
`, freeAddr(t), backends[0].URL, backends[1].URL, backends[2].URL))
		defer stopFn()

		client := &http.Client{Timeout: 2 * time.Second}
		for i := 0; i < 300; i++ {
			resp, err := client.Get("http://" + listenAddr + "/")
			if err != nil {
				t.Fatalf("req %d: %v", i, err)
			}

			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("req %d: status %d body=%s", i, resp.StatusCode, body)
			}
		}

		nonZero := 0
		for i := 0; i < 3; i++ {
			if counts[i].Load() > 0 {
				nonZero++
			}
		}

		if nonZero != 1 {
			t.Fatalf("non-zero backends = %d, want %d (counts: %d %d %d)", nonZero, 1, counts[0].Load(), counts[1].Load(), counts[2].Load())
		}
	})
}

func startSamo(t *testing.T, configYAML string) (listenAddr string, stopFn func()) {
	t.Helper()

	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "samo")
	cfgPath := filepath.Join(tmp, "samo.yaml")

	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/samo")
	buildCmd.Dir = repoRoot(t)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	if err := os.WriteFile(cfgPath, []byte(configYAML), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	listenAddr = mustListenFromConfig(t, configYAML)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)

	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, binPath, "-config", cfgPath)
	cmd.Dir = repoRoot(t)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("cmd.Start() error = %v", err)
	}

	stopped := false
	stopFn = func() {
		if stopped {
			return
		}
		stopped = true

		defer cancel()
		if cmd.Process == nil {
			return
		}

		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
	}
	t.Cleanup(stopFn)

	healthURL := "http://" + listenAddr + "/healthz"
	for attempt := 0; attempt < 50; attempt++ {
		resp, err := http.Get(healthURL)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return listenAddr, stopFn
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}

	stopFn()
	t.Fatalf("samo did not become ready\nlogs:\n%s", stderr.String())
	return "", nil
}

func startIntegrationBackends(t *testing.T, counts *[3]atomic.Int64, delay time.Duration) []*httptest.Server {
	t.Helper()

	backends := make([]*httptest.Server, 3)
	for i := 0; i < 3; i++ {
		i := i
		backends[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if delay > 0 {
				time.Sleep(delay)
			}
			counts[i].Add(1)
			fmt.Fprintf(w, "backend-%d", i)
		}))
		t.Cleanup(backends[i].Close)
	}

	return backends
}

func freeAddr(t *testing.T) string {
	t.Helper()

	lst, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer lst.Close()

	return lst.Addr().String()
}

func mustListenFromConfig(t *testing.T, configYAML string) string {
	t.Helper()

	for _, line := range strings.Split(configYAML, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, `listen: "`) {
			return strings.TrimSuffix(strings.TrimPrefix(line, `listen: "`), `"`)
		}
	}

	t.Fatal("listen not found in config")
	return ""
}

func assertBetween(t *testing.T, got, minValue, maxValue int64, label string) {
	t.Helper()

	if got < minValue || got > maxValue {
		t.Fatalf("%s count = %d, want in [%d, %d]", label, got, minValue, maxValue)
	}
}
