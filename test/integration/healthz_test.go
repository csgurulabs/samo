//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestHealthz_ReturnsOK(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	binaryPath := filepath.Join(tempDir, "samo-test")
	configPath := filepath.Join(tempDir, "config.yaml")

	buildCmd := exec.Command("go", "build", "-o", binaryPath, "./cmd/samo")
	buildCmd.Dir = repoRoot(t)
	buildOutput, err := buildCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build binary: %v\n%s", err, buildOutput)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}

	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("listener.Close() error = %v", err)
	}

	configContent := fmt.Sprintf(`server:
  listen: %q
  read_header_timeout: 5s
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 120s
  max_header_bytes: 1048576
  shutdown_timeout: 30s
telemetry:
  log:
    level: info
    format: json
balancer: roundrobin
backends:
  - url: "http://127.0.0.1:1"
`, addr)
	if err := os.WriteFile(configPath, []byte(configContent), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, binaryPath, "-config", configPath)
	cmd.Dir = repoRoot(t)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("cmd.Start() error = %v", err)
	}

	t.Cleanup(func() {
		if cmd.Process == nil {
			return
		}

		_ = cmd.Process.Signal(syscall.SIGTERM)
		_, _ = io.Copy(io.Discard, &stdout)
	})

	healthURL := "http://" + addr + "/healthz"

	var resp *http.Response
	for attempt := 0; attempt < 30; attempt++ {
		resp, err = http.Get(healthURL)
		if err == nil {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	if err != nil {
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatalf("GET /healthz error = %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if strings.TrimSpace(string(body)) != `{"status":"ok"}` {
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatalf("body = %q, want %q", strings.TrimSpace(string(body)), `{"status":"ok"}`)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatalf("signal SIGTERM error = %v", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	select {
	case err := <-waitCh:
		if err != nil {
			t.Logf("server logs:\n%s", stderr.String())
			t.Fatalf("cmd.Wait() error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Logf("server logs:\n%s", stderr.String())
		t.Fatal("cmd.Wait() timed out")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()

	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd() error = %v", err)
	}

	return filepath.Clean(filepath.Join(root, "..", ".."))
}
