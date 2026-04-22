package backend

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
)

func TestNewBackend_AliveByDefault(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})
	if !backend.Alive() {
		t.Fatal("Alive() = false, want true")
	}
}

func TestSetAlive_RaceFree(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()
			backend.SetAlive(i%2 == 0)
		}(i)
	}

	wg.Wait()
}

func TestBackend_ServeHTTP_Forwards(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hello" {
			t.Fatalf("path = %q, want %q", r.URL.Path, "/hello")
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "forwarded")
	}))
	t.Cleanup(upstream.Close)

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})
	req := httptest.NewRequest(http.MethodGet, "http://example.com/hello", nil)
	rr := httptest.NewRecorder()

	backend.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusCreated)
	}

	if rr.Body.String() != "forwarded" {
		t.Fatalf("body = %q, want %q", rr.Body.String(), "forwarded")
	}
}

func TestBackend_Conns_ZeroOnInit(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})
	if got := backend.Conns(); got != 0 {
		t.Fatalf("Conns() = %d, want %d", got, 0)
	}
}

func TestBackend_IncDec_RoundTrip(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})
	for i := 0; i < 5; i++ {
		backend.IncConns()
	}
	for i := 0; i < 5; i++ {
		backend.DecConns()
	}

	if got := backend.Conns(); got != 0 {
		t.Fatalf("Conns() = %d, want %d", got, 0)
	}
}

func TestBackend_IncDec_Concurrent(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				backend.IncConns()
				backend.DecConns()
			}
		}()
	}

	wg.Wait()

	if got := backend.Conns(); got != 0 {
		t.Fatalf("Conns() = %d, want %d", got, 0)
	}
}

func TestBackend_Inc_ReturnsNewValue(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	backend := NewBackend(u, 1, func(http.ResponseWriter, *http.Request, error) {})

	var last atomic.Int64
	for i := 0; i < 5; i++ {
		got := backend.IncConns()
		prev := last.Load()
		if got <= prev {
			t.Fatalf("IncConns() = %d, want > %d", got, prev)
		}
		last.Store(got)
	}
}
