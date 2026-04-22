package balancer

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/techgurulabs/samo/internal/config"
)

func TestIPHash_SameIPSameBackend(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	h := NewIPHash(pool)

	var first string
	for i := 0; i < 100; i++ {
		be, err := h.Next(&http.Request{RemoteAddr: "10.0.0.1:12345"})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		if i == 0 {
			first = be.URL().String()
			continue
		}

		if got := be.URL().String(); got != first {
			t.Fatalf("URL() = %q, want %q", got, first)
		}
	}
}

func TestIPHash_DifferentIPsDistributed(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	h := NewIPHash(pool)

	counts := make(map[string]int)
	for i := 0; i < 300; i++ {
		remoteAddr := fmt.Sprintf("10.0.%d.%d:12345", i/254, (i%254)+1)
		be, err := h.Next(&http.Request{RemoteAddr: remoteAddr})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		counts[be.URL().String()]++
	}

	for _, url := range []string{
		"http://127.0.0.1:10001",
		"http://127.0.0.1:10002",
		"http://127.0.0.1:10003",
	} {
		if got := counts[url]; got < 50 {
			t.Fatalf("%s count = %d, want >= %d", url, got, 50)
		}
	}
}

func TestIPHash_MalformedRemoteAddr(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	h := NewIPHash(pool)

	var first string
	for i := 0; i < 10; i++ {
		be, err := h.Next(&http.Request{RemoteAddr: "no-port"})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		if i == 0 {
			first = be.URL().String()
			continue
		}

		if got := be.URL().String(); got != first {
			t.Fatalf("URL() = %q, want %q", got, first)
		}
	}
}

func TestIPHash_SkipsDeadBackends(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	h := NewIPHash(pool)

	var remoteAddr string
	for i := 1; ; i++ {
		remoteAddr = fmt.Sprintf("10.0.%d.%d:12345", i/254, (i%254)+1)
		be, err := h.Next(&http.Request{RemoteAddr: remoteAddr})
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}

		if be.URL().String() == "http://127.0.0.1:10001" {
			break
		}
	}

	pool.Snapshot()[0].SetAlive(false)

	be, err := h.Next(&http.Request{RemoteAddr: remoteAddr})
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}

	if got := be.URL().String(); got == "http://127.0.0.1:10001" {
		t.Fatalf("URL() = %q, want backend other than %q", got, "http://127.0.0.1:10001")
	}
}

func TestIPHash_AllDead(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	for _, be := range pool.Snapshot() {
		be.SetAlive(false)
	}

	h := NewIPHash(pool)
	_, err := h.Next(&http.Request{RemoteAddr: "10.0.0.1:12345"})
	if err != ErrNoAliveBackends {
		t.Fatalf("Next() error = %v, want %v", err, ErrNoAliveBackends)
	}
}

func TestIPHash_Concurrent(t *testing.T) {
	t.Parallel()

	pool := mustPool(t, []config.BackendConfig{
		{URL: "http://127.0.0.1:10001", Weight: 1},
		{URL: "http://127.0.0.1:10002", Weight: 1},
		{URL: "http://127.0.0.1:10003", Weight: 1},
	})
	h := NewIPHash(pool)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				remoteAddr := fmt.Sprintf("10.0.%d.%d:12345", i, (j%254)+1)
				_, err := h.Next(&http.Request{RemoteAddr: remoteAddr})
				if err != nil {
					t.Errorf("Next() error = %v", err)
					return
				}
			}
		}(i)
	}

	wg.Wait()
}
