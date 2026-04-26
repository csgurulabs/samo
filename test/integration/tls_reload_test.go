//go:build integration

package integration_test

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestTLS_CertReload_OnSIGHUP(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(backend.Close)

	certFile, keyFile := writeIntegrationCertWithSerial(t, 1)
	p := startSamoProcess(t, tlsReloadConfig(freeAddr(t), certFile, keyFile, backend.URL))
	client := tlsClient()
	p.waitReady(t, "https", client)

	before := peerSerial(t, client, "https://"+p.listenAddr+"/healthz")
	newCert, newKey := writeIntegrationCertWithSerial(t, 2)
	copyFile(t, newCert, certFile)
	copyFile(t, newKey, keyFile)

	if err := p.signal(syscall.SIGHUP); err != nil {
		t.Fatalf("SIGHUP error = %v", err)
	}
	time.Sleep(500 * time.Millisecond)

	after := peerSerial(t, client, "https://"+p.listenAddr+"/healthz")
	if before == after {
		t.Fatalf("serial did not change: before=%s after=%s", before, after)
	}
}

func tlsClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		Timeout:   2 * time.Second,
	}
}

func peerSerial(t *testing.T, client *http.Client, url string) string {
	t.Helper()

	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("client.Get() error = %v", err)
	}
	defer resp.Body.Close()
	if len(resp.TLS.PeerCertificates) == 0 {
		t.Fatal("no peer certificate")
	}
	return resp.TLS.PeerCertificates[0].SerialNumber.String()
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()

	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

func tlsReloadConfig(addr, certFile, keyFile, backendURL string) string {
	return fmt.Sprintf(`
server:
  listen: "%s"
  tls:
    enabled: true
    cert_file: "%s"
    key_file: "%s"
    min_version: "1.2"
balancer: roundrobin
backends:
  - url: "%s"
telemetry:
  log:
    level: warn
    format: json
  metrics:
    enabled: true
    path: /metrics
health:
  active:
    enabled: false
  passive:
    enabled: false
`, addr, certFile, keyFile, backendURL)
}
