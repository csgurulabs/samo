package server

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/techgurulabs/samo/internal/config"
)

var nopHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "nop", http.StatusNotImplemented)
})

func TestHealthHandler_GET(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()

	HealthHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var payload map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if got := payload["status"]; got != "ok" {
		t.Fatalf("status = %q, want %q", got, "ok")
	}
}

func TestHealthHandler_POST_MethodNotAllowed(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rr := httptest.NewRecorder()

	HealthHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

func TestServer_Run_ShutdownOnContextCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	srv := New(testServerConfig("127.0.0.1:0"), slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)

	go func() {
		errCh <- srv.Run(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s")
	}
}

func TestServer_Run_PortAlreadyInUse(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := New(testServerConfig(ln.Addr().String()), slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)
	if err := srv.Run(ctx); err == nil {
		t.Fatal("Run() error = nil, want non-nil")
	}
}

func TestServer_RoutesHealthzLocally_NotToProxy(t *testing.T) {
	t.Parallel()

	var proxyCalls atomic.Int64
	proxyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		http.Error(w, "proxied", http.StatusTeapot)
	})

	srv := New(testServerConfig("127.0.0.1:0"), slog.New(slog.NewJSONHandler(io.Discard, nil)), proxyHandler)
	ts := httptest.NewServer(srv.srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz error = %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if string(body) != `{"status":"ok"}` {
		t.Fatalf("GET /healthz body = %q, want %q", string(body), `{"status":"ok"}`)
	}

	if got := proxyCalls.Load(); got != 0 {
		t.Fatalf("proxy call count after GET /healthz = %d, want %d", got, 0)
	}

	resp, err = http.Get(ts.URL + "/anything/else")
	if err != nil {
		t.Fatalf("GET /anything/else error = %v", err)
	}
	resp.Body.Close()

	if got := proxyCalls.Load(); got != 1 {
		t.Fatalf("proxy call count after GET /anything/else = %d, want %d", got, 1)
	}

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/healthz", nil)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /healthz error = %v", err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
	}

	if got := proxyCalls.Load(); got != 1 {
		t.Fatalf("proxy call count after POST /healthz = %d, want %d", got, 1)
	}
}

func TestServer_TLS_Serves200OnHealthz(t *testing.T) {
	t.Parallel()

	certFile, keyFile := writeSelfSignedCert(t)
	cfg := testServerConfig(freeServerAddr(t))
	cfg.TLS = config.TLSConfig{
		Enabled:    true,
		CertFile:   certFile,
		KeyFile:    keyFile,
		MinVersion: "1.2",
	}

	srv := New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Run(ctx)
	}()

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		Timeout: 2 * time.Second,
	}
	waitForHTTPStatus(t, "https://"+cfg.Listen+"/healthz", client, http.StatusOK)

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s")
	}
}

func TestServer_TLS_InvalidCertPath_ReturnsError(t *testing.T) {
	t.Parallel()

	cfg := testServerConfig(freeServerAddr(t))
	cfg.TLS = config.TLSConfig{
		Enabled:    true,
		CertFile:   filepath.Join(t.TempDir(), "missing.crt"),
		KeyFile:    filepath.Join(t.TempDir(), "missing.key"),
		MinVersion: "1.2",
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)
	if err := srv.Run(ctx); err == nil {
		t.Fatal("Run() error = nil, want non-nil")
	}
}

func TestServer_NonTLS_StillWorks(t *testing.T) {
	t.Parallel()

	cfg := testServerConfig(freeServerAddr(t))
	srv := New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), nopHandler)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Run(ctx)
	}()

	waitForHTTPStatus(t, "http://"+cfg.Listen+"/healthz", http.DefaultClient, http.StatusOK)

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s")
	}
}

func TestServer_ShutdownLogs(t *testing.T) {
	t.Parallel()

	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	cfg := testServerConfig("127.0.0.1:0")
	srv := New(cfg, logger, nopHandler)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Run(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s")
	}

	if !strings.Contains(logs.String(), "shutdown initiated") {
		t.Fatalf("logs = %q, want substring %q", logs.String(), "shutdown initiated")
	}
}

func testServerConfig(listen string) config.ServerConfig {
	cfg := config.Defaults().Server
	cfg.Listen = listen
	return cfg
}

func freeServerAddr(t *testing.T) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer ln.Close()

	return ln.Addr().String()
}

func waitForHTTPStatus(t *testing.T, url string, client *http.Client, want int) {
	t.Helper()

	for attempt := 0; attempt < 50; attempt++ {
		resp, err := client.Get(url)
		if err == nil {
			if resp.StatusCode == want {
				resp.Body.Close()
				return
			}
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("GET %s did not return %d in time", url, want)
}

func writeSelfSignedCert(t *testing.T) (string, string) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey() error = %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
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
	if err := os.WriteFile(certFile, pemEncode("CERTIFICATE", derBytes), 0o600); err != nil {
		t.Fatalf("os.WriteFile(cert) error = %v", err)
	}
	keyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("x509.MarshalPKCS8PrivateKey() error = %v", err)
	}
	if err := os.WriteFile(keyFile, pemEncode("PRIVATE KEY", keyBytes), 0o600); err != nil {
		t.Fatalf("os.WriteFile(key) error = %v", err)
	}

	return certFile, keyFile
}

func pemEncode(blockType string, data []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: data})
}
