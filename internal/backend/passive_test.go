package backend

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/techgurulabs/samo/internal/config"
	"github.com/techgurulabs/samo/internal/telemetry/metrics"
)

func TestPassive_Disabled_NoOp(t *testing.T) {
	t.Parallel()

	be := mustBackend(t)
	be.EnablePassive(config.PassiveHealthConfig{Enabled: false}, discardBackendLogger(), nil)
	be.RecordResult(false)

	if !be.Alive() {
		t.Fatal("Alive() = false, want true")
	}
}

func TestPassive_EjectAfterMinSamples(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: time.Unix(100, 0)}
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), clock.Now)

	for i := 0; i < 10; i++ {
		be.observe(true)
	}

	if be.Alive() {
		t.Fatal("Alive() = true, want false")
	}
}

func TestPassive_NoEjectBelowMinSamples(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: time.Unix(100, 0)}
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), clock.Now)

	for i := 0; i < 9; i++ {
		be.observe(true)
	}

	if !be.Alive() {
		t.Fatal("Alive() = false, want true")
	}
}

func TestPassive_NoEjectBelowThreshold(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: time.Unix(100, 0)}
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), clock.Now)

	for i := 0; i < 4; i++ {
		be.observe(true)
	}
	for i := 0; i < 6; i++ {
		be.observe(false)
	}

	if !be.Alive() {
		t.Fatal("Alive() = false, want true")
	}
}

func TestPassive_RestoreAfterEjection(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: time.Unix(100, 0)}
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), clock.Now)

	for i := 0; i < 10; i++ {
		be.observe(true)
	}

	clock.Advance(31 * time.Second)
	be.observe(false)

	if !be.Alive() {
		t.Fatal("Alive() = false, want true")
	}
}

func TestPassive_StaysEjectedUntilDeadline(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: time.Unix(100, 0)}
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), clock.Now)

	for i := 0; i < 10; i++ {
		be.observe(true)
	}

	clock.Advance(29 * time.Second)
	be.observe(false)

	if be.Alive() {
		t.Fatal("Alive() = true, want false")
	}
}

func TestPassive_ConcurrentRecord_Race(t *testing.T) {
	t.Parallel()

	tracker := newPassiveTracker(passiveConfig(), time.Now)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				tracker.Record(j%2 == 0)
			}
		}()
	}

	wg.Wait()
}

func TestPassive_Eject_RecordsMetric(t *testing.T) {
	t.Parallel()

	reg := metrics.New(func() []metrics.PoolEntry { return nil })
	be := mustBackend(t)
	be.passive = newPassiveTracker(passiveConfig(), time.Now)
	be.recorder = reg.Recorder()

	for i := 0; i < 10; i++ {
		be.observe(true)
	}

	body := scrapeBackendMetrics(t, reg)
	if want := `samo_passive_ejections_total{backend="http://127.0.0.1:10001"} 1`; !strings.Contains(body, want) {
		t.Fatalf("metrics missing %q\n%s", want, body)
	}
}

func mustBackend(t *testing.T) *Backend {
	t.Helper()

	u, err := url.Parse("http://127.0.0.1:10001")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	be := NewBackend(u, 1, nil)
	be.passiveLogger = discardBackendLogger()
	return be
}

func discardBackendLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func scrapeBackendMetrics(t *testing.T, reg *metrics.Registry) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want %d", rr.Code, http.StatusOK)
	}
	return rr.Body.String()
}

func passiveConfig() config.PassiveHealthConfig {
	return config.PassiveHealthConfig{
		Enabled:          true,
		WindowSize:       20,
		MinSamples:       10,
		Threshold:        0.5,
		EjectionDuration: 30 * time.Second,
	}
}

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }
