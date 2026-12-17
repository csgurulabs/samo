//go:build integration

package integration_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The whole chain through the real binary: requestid forwards an ID to the
// backend and the client, ratelimit answers 429 past the burst, logging
// writes one line per request and metrics labels rejected requests "none".
func TestMiddlewares_ConfiguredChain(t *testing.T) {
	var seenID atomic.Value
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID.Store(r.Header.Get("X-Request-ID"))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(backend.Close)

	p := startSamoProcess(t, fmt.Sprintf(`
server:
  listen: "%s"
balancer: roundrobin
backends:
  - url: "%s"
health:
  active:
    enabled: false
middlewares:
  - name: requestid
  - name: logging
  - name: metrics
  - name: recovery
  - name: ratelimit
    config:
      rps: 1
      burst: 3
`, freeAddr(t), backend.URL))
	p.waitReady(t, "http", http.DefaultClient)

	client := &http.Client{Timeout: 2 * time.Second}
	codes := make([]int, 0, 5)
	var firstID string
	for i := 0; i < 5; i++ {
		resp, err := client.Get("http://" + p.listenAddr + "/")
		if err != nil {
			t.Fatalf("GET: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		codes = append(codes, resp.StatusCode)
		if i == 0 {
			firstID = resp.Header.Get("X-Request-ID")
		}
	}

	if fmt.Sprint(codes) != "[200 200 200 429 429]" {
		t.Fatalf("status codes = %v, want [200 200 200 429 429]\nlogs:\n%s", codes, p.stderr.String())
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(firstID) {
		t.Fatalf("X-Request-ID = %q, want 32 hex chars", firstID)
	}
	if id, _ := seenID.Load().(string); id == "" {
		t.Fatal("backend did not receive X-Request-ID")
	}

	_, body := requestBody(t, client, "http://"+p.listenAddr+"/metrics")
	for _, want := range []string{
		fmt.Sprintf(`samo_requests_total{backend="%s",method="GET",status="200"} 3`, backend.URL),
		`samo_requests_total{backend="none",method="GET",status="429"} 2`,
		`samo_requests_in_flight 0`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics missing %q\n%s", want, body)
		}
	}

	logs := p.stderr.String()
	if n := strings.Count(logs, `"msg":"request completed"`); n != 5 {
		t.Fatalf("request log lines = %d, want 5\n%s", n, logs)
	}
	if !strings.Contains(logs, `"request_id":"`+firstID+`"`) {
		t.Fatalf("logs missing request_id %s\n%s", firstID, logs)
	}
	if !strings.Contains(logs, `"msg":"middleware chain ready"`) {
		t.Fatalf("logs missing chain start line\n%s", logs)
	}
}

func TestMiddlewares_UnknownNameFailsStart(t *testing.T) {
	p := startSamoProcess(t, fmt.Sprintf(`
server:
  listen: "%s"
backends:
  - url: "http://127.0.0.1:1"
middlewares:
  - name: waf
`, freeAddr(t)))

	if err := p.wait(10 * time.Second); err == nil {
		t.Fatal("samo exited cleanly, want failure on unknown middleware")
	}
	if !strings.Contains(p.stderr.String(), `unknown middleware \"waf\"`) {
		t.Fatalf("stderr missing unknown middleware error:\n%s", p.stderr.String())
	}
}
