//go:build integration

package integration_test

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTLSIntegration(t *testing.T) {
	t.Run("serves https", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "secure-upstream")
		}))
		t.Cleanup(backend.Close)

		certFile, keyFile := writeIntegrationCert(t)
		p := startSamoProcess(t, fmt.Sprintf(`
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
    level: info
    format: text
`, freeAddr(t), certFile, keyFile, backend.URL))

		client := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
			Timeout: 2 * time.Second,
		}
		p.waitReady(t, "https", client)

		status, body := requestBody(t, client, "https://"+p.listenAddr+"/")
		if status != http.StatusOK {
			t.Fatalf("status = %d, want %d", status, http.StatusOK)
		}
		if body != "secure-upstream" {
			t.Fatalf("body = %q, want %q", body, "secure-upstream")
		}
	})

	t.Run("rejects tls 1.1", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "secure-upstream")
		}))
		t.Cleanup(backend.Close)

		certFile, keyFile := writeIntegrationCert(t)
		p := startSamoProcess(t, fmt.Sprintf(`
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
    level: info
    format: text
`, freeAddr(t), certFile, keyFile, backend.URL))

		readyClient := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
			Timeout: 2 * time.Second,
		}
		p.waitReady(t, "https", readyClient)

		legacyClient := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true,
					MaxVersion:         tls.VersionTLS11,
				},
			},
			Timeout: 2 * time.Second,
		}

		_, err := legacyClient.Get("https://" + p.listenAddr + "/")
		if err == nil {
			t.Fatal("legacy TLS 1.1 client unexpectedly succeeded")
		}
		if strings.Contains(err.Error(), "no supported versions satisfy MinVersion and MaxVersion") {
			t.Skipf("Go TLS stack removed 1.1 support: %v", err)
		}
	})
}
