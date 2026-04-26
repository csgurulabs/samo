//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type samoProcess struct {
	listenAddr string
	configPath string
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	stderr     strings.Builder
	stopOnce   sync.Once
}

func startSamoProcess(t *testing.T, configYAML string) *samoProcess {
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

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	cmd := exec.CommandContext(ctx, binPath, "-config", cfgPath)
	cmd.Dir = repoRoot(t)

	p := &samoProcess{
		listenAddr: mustListenFromConfig(t, configYAML),
		configPath: cfgPath,
		cmd:        cmd,
		cancel:     cancel,
	}
	cmd.Stderr = &p.stderr

	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("cmd.Start() error = %v", err)
	}

	t.Cleanup(func() {
		p.stop()
	})

	return p
}

func (p *samoProcess) waitReady(t *testing.T, scheme string, client *http.Client) {
	t.Helper()

	url := fmt.Sprintf("%s://%s/healthz", scheme, p.listenAddr)
	for attempt := 0; attempt < 50; attempt++ {
		resp, err := client.Get(url)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("samo did not become ready\nlogs:\n%s", p.stderr.String())
}

func (p *samoProcess) signal(sig syscall.Signal) error {
	if p.cmd.Process == nil {
		return nil
	}

	return p.cmd.Process.Signal(sig)
}

func (p *samoProcess) wait(timeout time.Duration) error {
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- p.cmd.Wait()
	}()

	select {
	case err := <-waitCh:
		return err
	case <-time.After(timeout):
		return fmt.Errorf("process did not exit within %s", timeout)
	}
}

func (p *samoProcess) stop() {
	p.stopOnce.Do(func() {
		defer p.cancel()
		if p.cmd.Process == nil {
			return
		}

		_ = p.cmd.Process.Signal(syscall.SIGTERM)
		_ = p.cmd.Wait()
	})
}

func writeIntegrationCert(t *testing.T) (string, string) {
	t.Helper()
	return writeIntegrationCertWithSerial(t, 1)
}

func writeIntegrationCertWithSerial(t *testing.T, serial int64) (string, string) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey() error = %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject: pkix.Name{
			CommonName: "127.0.0.1",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatalf("x509.CreateCertificate() error = %v", err)
	}

	tempDir := t.TempDir()
	certFile := filepath.Join(tempDir, "server.crt")
	keyFile := filepath.Join(tempDir, "server.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes}), 0o600); err != nil {
		t.Fatalf("os.WriteFile(cert) error = %v", err)
	}

	keyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("x509.MarshalPKCS8PrivateKey() error = %v", err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes}), 0o600); err != nil {
		t.Fatalf("os.WriteFile(key) error = %v", err)
	}

	return certFile, keyFile
}

func requestBody(t *testing.T, client *http.Client, url string) (int, string) {
	t.Helper()

	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("client.Get() error = %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	return resp.StatusCode, strings.TrimSpace(string(body))
}
