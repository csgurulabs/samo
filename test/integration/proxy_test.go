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
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestProxy_RoundRobin_ThreeBackends(t *testing.T) {
	var counts [3]atomic.Int64
	backends := make([]*httptest.Server, 3)
	for i := 0; i < 3; i++ {
		i := i
		backends[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counts[i].Add(1)
			fmt.Fprintf(w, "backend-%d", i)
		}))
		t.Cleanup(backends[i].Close)
	}

	lst, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	addr := lst.Addr().String()
	lst.Close()

	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "samo")
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/samo")
	buildCmd.Dir = "../.."
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	cfg := fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
backends:
  - url: "%s"
  - url: "%s"
  - url: "%s"
telemetry:
  log:
    level: warn
    format: json
`, addr, backends[0].URL, backends[1].URL, backends[2].URL)

	cfgPath := filepath.Join(tmp, "samo.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, binPath, "-config", cfgPath)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if cmd.Process == nil {
			return
		}

		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
	})

	url := "http://" + addr + "/healthz"
	ready := false
	for i := 0; i < 30; i++ {
		resp, err := http.Get(url)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			ready = true
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}

	if !ready {
		t.Fatalf("samo did not become ready\nlogs:\n%s", stderr.String())
	}

	client := &http.Client{Timeout: 2 * time.Second}
	const total = 3000
	for i := 0; i < total; i++ {
		resp, err := client.Get("http://" + addr + "/")
		if err != nil {
			t.Fatalf("req %d: %v", i, err)
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("req %d: status %d body=%s", i, resp.StatusCode, body)
		}
	}

	for i := 0; i < 3; i++ {
		c := counts[i].Load()
		if c < 950 || c > 1050 {
			t.Errorf("backend %d got %d requests; want within [950, 1050]", i, c)
		}
	}

	t.Logf("counts: %d %d %d", counts[0].Load(), counts[1].Load(), counts[2].Load())
}
