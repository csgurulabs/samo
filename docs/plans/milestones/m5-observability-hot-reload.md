# M5 — Observability (Prometheus) + config hot reload: Implementation Plan

- **Status:** Completed
- **Sana:** 2026-04-26
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`MVP-ROADMAP.md §4 M5`](../../MVP-ROADMAP.md),
  [`MVP-ROADMAP.md §5.7–5.9`](../../MVP-ROADMAP.md), [`DESIGN.md §4.7–4.8`](../../DESIGN.md),
  [`m4-health-tls-shutdown.md`](m4-health-tls-shutdown.md)

---

## 1. Overview

### 1.1 Maqsad

M4 oxirida samo TLS, active+passive health check va graceful shutdown bilan ishlaydi, ammo:

- `/metrics` endpoint yo'q — observability faqat `slog` log'larda.
- Config faqat startup'da o'qiladi; o'zgartirish uchun process'ni qayta ishga tushirish shart.
- TLS sertifikati expire bo'lsa, restart kerak.
- Benchmark natijalari faqat M3 baseline'i (`docs/benchmarks/m3.md`) — M5 e'lon raqamlari yo'q.

M5 oxirida:

- **Prometheus metrics** — `internal/telemetry/metrics/` paketi orqali to'qqiz pinned metric
  (§1.4) `/metrics` endpoint'ida e'lon qilinadi. Endpoint server'ning asosiy mux'ida
  `/healthz` yonida joylashadi (alohida admin listener M6+).
- **Config hot reload** — `SIGHUP` signal'da samo config faylini qayta o'qiydi, validate qiladi,
  reloadable bo'lim'larni atomic almashtiradi. Validate fail bo'lsa eski config'da qoladi va
  `samo_config_reload_total{status="fail"}` oshadi.
- **TLS cert hot reload** — `server.tls.enabled=true` bo'lsa cert/key fayllar reload paytida
  qayta o'qiladi va `tls.Config.GetCertificate` callback orqali handshake'ga uzatiladi. Eski
  in-flight TLS connection'lar buzilmaydi.
- **Slog level hot reload** — `slog.LevelVar` orqali; format o'zgarsa warning va eski format
  saqlanadi.
- **Atomic revision swap** — `internal/runtime/` yangi paket. Pool + balancer + checker
  uchligi atomic.Pointer ortida. Proxy har so'rov boshida `runtime.Current()` o'qiydi; in-flight
  so'rovlar eski revision'da yakunlanadi.
- **Benchmark hujjatlash** — `docs/benchmarks/m5.md`'da 1 ta baseline stsenariy:
  30s @ 500 RPS, 3 echo backend, RR balancer, no TLS. Natijada P50/P95/P99 latency, RPS,
  CPU, memory.
- Har biri uchun unit + integration test; integration suite'iga `metrics_test.go`,
  `reload_test.go`, `tls_reload_test.go` qo'shiladi.

### 1.2 Scope

**In-scope (M5):**

- `internal/telemetry/metrics/` (yangi paket): `Registry`, `Recorder`, pool/conn collector,
  build info, `/metrics` HTTP handler.
- `internal/config/`: `MetricsConfig` qo'shish (`telemetry.metrics.{enabled,path}`); validation
  rule'lari; `Defaults()` yangilanadi.
- `internal/proxy/`: `Handler` signature kengayadi — `recorder *metrics.Recorder` parametri
  (nil-safe). Status code wrapping `internal/proxy/recorder.go` yangi faylda.
- `internal/backend/`: `Backend.observe`'ga `recorder` injection (passive ejection counter
  uchun); `Backend.activeConns` o'zgarmaydi (collector readings).
- `internal/health/`: `ActiveChecker.NewActiveChecker` `recorder` qabul qiladi; har probe
  `samo_healthcheck_*` metric yozadi.
- `internal/server/`: `New()` — agar `cfg.Telemetry.Metrics.Enabled` bo'lsa, mux'ga
  `cfg.Telemetry.Metrics.Path` (default `/metrics`) qo'shiladi; TLS uchun
  `tls.Config.GetCertificate` callback (atomic pointer); `Server.ReloadCert(certFile, keyFile)`
  metodi.
- `internal/runtime/` (yangi paket): `Runtime` — atomic.Pointer ortida `*Revision{pool,
  balancer, checker, checkerCancel}`. `Current()` getter (lock-free). `Apply(rev)` swap.
- `internal/reload/` (yangi paket): `Reloader` — SIGHUP signal handler; config qayta
  yuklash, diff, build new revision, swap, eski checker cancel/wait, TLS cert reload, log
  level reload.
- `cmd/samo/main.go`: `Runtime`, `Recorder`, `Reloader` wire'lash; SIGHUP signal'ni
  `Reloader`'ga uzatish; SIGTERM/SIGINT — shutdown (M4'dagidek).
- `internal/telemetry/log/`: `Logger` package'ga `LevelVar` qo'shish; `New` `*slog.LevelVar`
  qaytaradi; reload `LevelVar.Set(newLevel)` chaqiradi.
- `configs/example.yaml`: `telemetry.metrics:` bloki kommentariya bilan.
- `test/integration/`: `metrics_test.go`, `reload_test.go`, `tls_reload_test.go` — E2E.
- `test/load/`: README yangilanadi (m5 stsenariy ko'rsatmasi).
- `docs/benchmarks/m5.md` — natijalar.
- `docs/adr/0005-config-hot-reload.md` — qaror: SIGHUP, atomic revision swap, reloadable
  field'lar ro'yxati, TLS cert reload mexanizmi.
- `docs/DESIGN.md`: §4.7 (Reload) va §4.8 (Telemetry) finalize.
- `README.md`: M5 checkbox, "Metrics", "Config hot reload" bo'limlari.
- `Makefile`: `load-test` target M5 stsenariy default qiladi (allaqachon RATE=500 DURATION=30s);
  `metrics` target qo'shiladi (samo'dan `/metrics` ni curl qilib chiqaradi — debug uchun).

**Out-of-scope (M5):**

- `fsnotify`-asoslangan auto reload (post-MVP). M5 faqat SIGHUP.
- Alohida admin listener (`:9090` kabi) — `/metrics` asosiy listener'da. M6+.
- OpenTelemetry tracing (post-MVP).
- Grafana dashboard JSON (post-MVP). M5'da raw `/metrics` yetarli.
- mTLS, ACME / Let's Encrypt autocert.
- Reload paytida `server.listen` o'zgarishi (port/interface) — restart talab qiladi. Rejected
  field; warning bilan ignor qilinadi.
- Reload paytida `server.tls.enabled` flag flip — ham restart talab qiladi (listener qayta
  yaratish kerak). Warning bilan ignor.
- Reload paytida `telemetry.log.format` o'zgarishi — handler turini almashtirish runtime'da
  qiyin; warning bilan ignor.
- Reload paytida `telemetry.metrics.{enabled,path}` o'zgarishi — mux fixed; warning bilan
  ignor.
- Per-request log middleware (request ID, latency) — M5'da metrics yetarli; structured
  per-request log post-MVP.
- Distributed counters / federation.
- Recording rules, alert rules.
- Grafana dashboard test (post-MVP).
- Circuit breaker, retry middleware (post-MVP).

### 1.3 Acceptance (MVP-ROADMAP §4 M5 + §5.7–5.9'dan)

Milestone tayyor deb sanaladi, agar **barchasi** bajarilsa:

1. `make build` → `./bin/samo` muvaffaqiyatli.
2. `./bin/samo -config configs/example.yaml` ishga tushadi; `curl http://127.0.0.1:8080/metrics`
   `200 OK` `text/plain; version=0.0.4` qaytaradi va kamida quyidagi metric'lar mavjud:
   `samo_requests_total`, `samo_request_duration_seconds`, `samo_backend_up`,
   `samo_active_connections`, `samo_healthcheck_total`, `samo_healthcheck_duration_seconds`,
   `samo_config_reload_total`, `samo_passive_ejections_total`, `samo_build_info`.
3. 100 ta `curl /` so'rovidan keyin `samo_requests_total{backend=...,method="GET",status="200"}`
   counter'i `>= 100`.
4. Backend'ni qo'lda to'xtatib qayta yoqsa, `samo_backend_up{backend=<addr>}` gauge `0` va
   keyin `1` ga o'tadi (active checker hisobida).
5. `kill -HUP <pid>` — config qayta yuklanadi; agar yangi config'da yangi backend qo'shilgan
   bo'lsa, keyingi so'rovlar yangi backend'ga ham tushadi (round-robin); `samo_config_reload_total{status="success"}`
   counter'i `1` ga oshadi; `slog`'da `"config reloaded"` log keladi.
6. `kill -HUP` paytida YAML sintaksisi buzilgan yoki validate fail bo'lsa, samo eski config'da
   qoladi (yangi backend qo'shilmagan), `samo_config_reload_total{status="fail"}` oshadi,
   `slog.Error("config reload failed", ...)`.
7. `server.tls.enabled=true` bilan ishga tushgan samo'da cert fayl o'rnini almashtirib (yangi
   sertifikat) `kill -HUP` qilsa, keyingi TLS handshake yangi sertifikat'ni qaytaradi
   (`openssl s_client` da serial number o'zgaradi). Eski in-flight TCP/TLS connection'lar
   buzilmaydi.
8. `kill -TERM` — M4'dagidek graceful shutdown ishlaydi (regression yo'q).
9. `kill -HUP` paytida aktiv in-flight so'rov uziltirilmaydi — uziltirilsa testda fail.
10. `make ci` lokal pass (lint + vet + unit + race + build + integration).
11. GitHub Actions CI `main` branch'da yashil.
12. Yangi paketlar uchun coverage: `internal/telemetry/metrics` ≥ 80%, `internal/runtime` ≥ 80%,
    `internal/reload` ≥ 75% (signal/IO yo'llari sabab past), `internal/proxy` (recorder
    qo'shilgandan keyin) ≥ 80%.
13. ADR `docs/adr/0005-config-hot-reload.md` yozilgan va approved.
14. Benchmark hujjati `docs/benchmarks/m5.md` mavjud; jadvalda RPS, P50/P95/P99, CPU, memory;
    metodologiya (komponent, mashina, vegeta versiyasi) yozilgan.
15. README va `configs/example.yaml` yangi maydonlarni hujjatlashtiradi; demo stack
    (`make demo-up`) ishlaydi va `curl http://127.0.0.1:8080/metrics` 200 qaytaradi.

### 1.4 Frozen clarifications (2026-04-26)

Quyidagilar executor uchun **qat'iy majburiy**. Noaniqlik — to'xtash sababi (§7).

#### Config (yangi maydon)

- `telemetry.metrics` — ixtiyoriy. Maydonlar:
  - `enabled` (bool, default `true`)
  - `path` (string, default `"/metrics"`) — `/` bilan boshlanishi shart
- **Validation:** `Telemetry.Metrics.Enabled==true` bo'lsa `Path` `/` bilan boshlanishi va
  `/healthz`'ga teng bo'lmasligi kerak.

`MetricsConfig` Go struct'i:

```go
// MetricsConfig contains Prometheus /metrics endpoint settings.
type MetricsConfig struct {
    Enabled bool   `koanf:"enabled"`
    Path    string `koanf:"path"`
}
```

`TelemetryConfig`'ga `Metrics MetricsConfig` field qo'shiladi. `Defaults()`:

```go
Metrics: MetricsConfig{Enabled: true, Path: "/metrics"},
```

#### Pinned metrikalar (M5'da to'qqiztasi)

Quyidagi metrikalar va label'lar **qat'iy**. Boshqa metric M5'da qo'shilmaydi.

| Metric                                       | Tip       | Label'lar                             | O'lchov manbasi                                       |
|----------------------------------------------|-----------|---------------------------------------|-------------------------------------------------------|
| `samo_requests_total`                        | Counter   | `backend`, `method`, `status`         | proxy handler — har so'rov yakunida                   |
| `samo_request_duration_seconds`              | Histogram | `backend`, `method`                   | proxy handler — `time.Since(start)` `Observe()`       |
| `samo_backend_up`                            | Gauge     | `backend`                             | poolCollector — har scrape, `Backend.Alive()`         |
| `samo_active_connections`                    | Gauge     | `backend`                             | poolCollector — har scrape, `Backend.Conns()`         |
| `samo_healthcheck_total`                     | Counter   | `backend`, `result` (`pass`\|`fail`)  | active checker — har probe                            |
| `samo_healthcheck_duration_seconds`          | Histogram | `backend`                             | active checker — probe duration                       |
| `samo_config_reload_total`                   | Counter   | `status` (`success`\|`fail`)          | reloader — har SIGHUP                                 |
| `samo_passive_ejections_total`               | Counter   | `backend`                             | Backend.observe — har eject (false→true)              |
| `samo_build_info`                            | Gauge     | `version`                             | startup'da `Set(1)`; doim 1                           |

**Histogram bucket'lar:**

- `samo_request_duration_seconds`: Prometheus `prometheus.DefBuckets` —
  `{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}` — sekund.
- `samo_healthcheck_duration_seconds`: `{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2}` —
  sekund (probe odatda <100ms, fail timeout=2s gacha).

**Label cardinality qoidasi:**

- `backend` — backend URL (`http://127.0.0.1:10001`); pool elementlari soni cheklangan,
  cardinality bog'liq.
- `method` — har doim upper-case (`GET`, `POST`, ...). M5'da method o'tkazib yuborilmaydi —
  proxy hammasini olib o'tadi.
- `status` — to'liq raqam string (`"200"`, `"502"`, `"503"`). 5xx range guruhlash yo'q.
- `result` — faqat ikki qiymat: `"pass"`, `"fail"`.
- Path label **qo'shilmaydi** — cardinality blow-up. M6+ aware sampling.

**Namespace:** `samo_` prefix barcha metric'larda — qoldirilmaydi.

#### Recorder API (frozen)

`internal/telemetry/metrics/recorder.go`:

```go
package metrics

import (
    "log/slog"
    "time"

    "github.com/prometheus/client_golang/prometheus"
)

// Recorder is the application-facing facade over Prometheus collectors.
// All methods are safe for concurrent use. A nil Recorder is a no-op.
type Recorder struct {
    requests          *prometheus.CounterVec
    requestDuration   *prometheus.HistogramVec
    healthCheckTotal  *prometheus.CounterVec
    healthCheckLatency *prometheus.HistogramVec
    reloadTotal       *prometheus.CounterVec
    passiveEjections  *prometheus.CounterVec
    buildInfo         *prometheus.GaugeVec
}

func (r *Recorder) ObserveRequest(backend, method string, status int, dur time.Duration) {
    if r == nil { return }
    r.requests.WithLabelValues(backend, method, statusString(status)).Inc()
    r.requestDuration.WithLabelValues(backend, method).Observe(dur.Seconds())
}

func (r *Recorder) ObserveHealthCheck(backend string, ok bool, dur time.Duration) {
    if r == nil { return }
    result := "fail"
    if ok { result = "pass" }
    r.healthCheckTotal.WithLabelValues(backend, result).Inc()
    r.healthCheckLatency.WithLabelValues(backend).Observe(dur.Seconds())
}

func (r *Recorder) ObserveReload(success bool) {
    if r == nil { return }
    status := "fail"
    if success { status = "success" }
    r.reloadTotal.WithLabelValues(status).Inc()
}

func (r *Recorder) ObservePassiveEjection(backend string) {
    if r == nil { return }
    r.passiveEjections.WithLabelValues(backend).Inc()
}

func (r *Recorder) SetBuildInfo(version string) {
    if r == nil { return }
    r.buildInfo.WithLabelValues(version).Set(1)
}
```

`statusString` — `internal/telemetry/metrics/util.go`'da: `strconv.Itoa(status)`.

#### Registry API (frozen)

`internal/telemetry/metrics/registry.go`:

```go
package metrics

import (
    "net/http"

    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry wraps a Prometheus registry and exposes both the Recorder
// (for code paths that emit metrics) and the HTTP handler.
type Registry struct {
    reg      *prometheus.Registry
    recorder *Recorder
}

// New builds a Registry with all M5 collectors registered.
// The pool snapshot accessor is required to register the per-backend
// gauges (samo_backend_up, samo_active_connections).
func New(poolSnapshot func() []PoolEntry) *Registry { ... }

// Recorder returns the application-facing recorder.
func (r *Registry) Recorder() *Recorder { return r.recorder }

// Handler returns the /metrics HTTP handler.
func (r *Registry) Handler() http.Handler {
    return promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{
        EnableOpenMetrics: false,
        Timeout:           5 * time.Second,
    })
}

// PoolEntry is the minimal projection of a Backend the metrics package needs.
// Imported by the metrics package to avoid a backend → metrics → backend cycle.
type PoolEntry struct {
    URL   string
    Alive bool
    Conns int64
}
```

`poolSnapshot` callback runtime'dan kelgan revision pool'idan har scrape'da
`Backend.URL().String()`, `Backend.Alive()`, `Backend.Conns()` o'qiydi va `[]PoolEntry`
qaytaradi. Bu callback runtime tomonidan yetkaziladi (§T6).

`poolCollector` `prometheus.Collector` interfeysini implementatsiya qiladi
(`Describe`, `Collect`). `Collect` chaqirilganda `poolSnapshot()`'ni chaqiradi va
har entry uchun `samo_backend_up` (alive→1, else 0) va `samo_active_connections` (conns)
metric'larini yozadi.

#### Status code wrapping (proxy)

`internal/proxy/recorder.go` (yangi fayl):

```go
package proxy

import "net/http"

// statusRecorder wraps http.ResponseWriter to capture the status code
// written to the client. The first WriteHeader call wins; subsequent
// calls are forwarded but the recorded status is not updated.
type statusRecorder struct {
    http.ResponseWriter
    status      int
    wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
    if !s.wroteHeader {
        s.status = code
        s.wroteHeader = true
    }
    s.ResponseWriter.WriteHeader(code)
}

// Status returns the captured status code, defaulting to 200 if WriteHeader
// was never called (Go's net/http writes 200 on first Write).
func (s *statusRecorder) Status() int {
    if !s.wroteHeader { return http.StatusOK }
    return s.status
}
```

Eslatma: `httputil.ReverseProxy` har doim `WriteHeader`'ni o'zi chaqiradi (response status'ni
proxy qilganda), shu sababli `wroteHeader=true` bo'ladi. Streaming response Flusher/Hijacker
M5 scope'idan tashqari — agar test fail bo'lsa, R10'ga qaytadi.

#### proxy.Handler signature o'zgarishi

```go
// Before (M4):
func Handler(b balancer.Balancer, logger *slog.Logger) http.Handler

// After (M5):
func Handler(b balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler
```

Implementatsiya:

```go
func Handler(b balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        be, err := b.Next(r)
        if err != nil {
            // existing 503/500 paths — no recorder call (no backend label)
            ...
            return
        }

        sr := &statusRecorder{ResponseWriter: w}
        be.IncConns()
        defer be.DecConns()
        be.ServeHTTP(sr, r)

        recorder.ObserveRequest(be.URL().String(), r.Method, sr.Status(), time.Since(start))
    })
}
```

Eslatma: balancer error path (`ErrNoAliveBackends` 503 va boshqa 500) **metric yozilmaydi**
M5'da — chunki backend label'i yo'q. M6+ da `samo_balancer_errors_total` qo'shiladi.

#### proxy.Handler chaqiruvchi joylar

- `cmd/samo/main.go` — yangilanadi (recorder yetkaziladi).
- `internal/proxy/proxy_test.go` — barcha mavjud test'lar `Handler(bal, logger, nil)` deb
  yangilanadi (recorder=nil — no-op safe).
- `test/integration/*_test.go` — integration test'larda samo binary ishga tushadi, signature
  o'zgarishi bilvosita — kompilyatsiya buzilmaydi.

#### Active checker recorder injection

`NewActiveChecker` signature kengayadi:

```go
// Before (M4):
func NewActiveChecker(cfg config.ActiveHealthConfig, pool *backend.Pool, logger *slog.Logger) *ActiveChecker

// After (M5):
func NewActiveChecker(cfg config.ActiveHealthConfig, pool *backend.Pool, logger *slog.Logger, recorder *metrics.Recorder) *ActiveChecker
```

`probe()` o'zgarmaydi qaytaradigan natija jihatidan, lekin probe'dan oldin `start := time.Now()`
va probe'dan keyin `c.recorder.ObserveHealthCheck(be.URL().String(), ok, time.Since(start))`.

`internal/health/active_test.go` — `NewActiveChecker(..., nil)` yetadi (no-op).

#### Backend recorder injection

`Backend.observe` quyidagicha kengayadi:

```go
func (b *Backend) observe(err bool) {
    if b.passive == nil { return }
    ejected, restored := b.passive.Record(err)
    if ejected {
        b.SetAlive(false)
        if b.passiveLogger != nil {
            b.passiveLogger.Warn("backend passively ejected", "backend", b.url.String())
        }
        if b.recorder != nil {
            b.recorder.ObservePassiveEjection(b.url.String())
        }
    }
    if restored {
        b.SetAlive(true)
        if b.passiveLogger != nil {
            b.passiveLogger.Info("backend passively restored", "backend", b.url.String())
        }
    }
}
```

`Backend.recorder *metrics.Recorder` field qo'shiladi. `Backend.EnablePassive` signature
kengayadi:

```go
// Before (M4):
func (b *Backend) EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger)

// After (M5):
func (b *Backend) EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger, recorder *metrics.Recorder)
```

`Pool.NewPool` signature kengayadi:

```go
// Before (M4):
func NewPool(cfgs []config.BackendConfig, errorHandler func(...), passiveCfg config.PassiveHealthConfig, logger *slog.Logger) (*Pool, error)

// After (M5):
func NewPool(cfgs []config.BackendConfig, errorHandler func(...), passiveCfg config.PassiveHealthConfig, logger *slog.Logger, recorder *metrics.Recorder) (*Pool, error)
```

#### Runtime paket (frozen)

`internal/runtime/runtime.go`:

```go
package runtime

import (
    "context"
    "sync/atomic"

    "github.com/techgurulabs/samo/internal/backend"
    "github.com/techgurulabs/samo/internal/balancer"
    "github.com/techgurulabs/samo/internal/health"
)

// Revision is an immutable snapshot of the application's mutable state.
// Each successful reload produces a new Revision and atomically swaps it.
type Revision struct {
    Pool         *backend.Pool
    Balancer     balancer.Balancer
    Checker      *health.ActiveChecker
    CheckerCancel context.CancelFunc
}

// Runtime holds the current Revision behind an atomic.Pointer.
// All readers (proxy handler, metrics collector) call Current() lock-free.
type Runtime struct {
    current atomic.Pointer[Revision]
}

// New constructs a Runtime initialized with the given revision.
func New(rev *Revision) *Runtime {
    rt := &Runtime{}
    rt.current.Store(rev)
    return rt
}

// Current returns the current revision. Never returns nil after construction.
func (r *Runtime) Current() *Revision { return r.current.Load() }

// Apply atomically swaps in a new revision and returns the previous one.
// The caller is responsible for stopping the previous revision's checker.
func (r *Runtime) Apply(rev *Revision) *Revision {
    return r.current.Swap(rev)
}
```

Test fayl `internal/runtime/runtime_test.go`:

- `TestRuntime_CurrentReturnsInitial`
- `TestRuntime_ApplySwapsAtomically`
- `TestRuntime_ConcurrentReadDuringSwap` — 100 goroutine × 1000 `Current()` chaqiruvi parallel
  20 ta `Apply`; `-race` clean; hech qachon nil; oxirgi `Current()` oxirgi `Apply`'ga teng.

#### Reloader paket (frozen)

`internal/reload/reload.go`:

```go
package reload

import (
    "context"
    "fmt"
    "log/slog"
    "os/signal"
    "syscall"

    "github.com/techgurulabs/samo/internal/backend"
    "github.com/techgurulabs/samo/internal/balancer"
    "github.com/techgurulabs/samo/internal/config"
    "github.com/techgurulabs/samo/internal/health"
    "github.com/techgurulabs/samo/internal/proxy"
    "github.com/techgurulabs/samo/internal/runtime"
    "github.com/techgurulabs/samo/internal/server"
    "github.com/techgurulabs/samo/internal/telemetry/metrics"
)

// Reloader listens for SIGHUP and rebuilds Runtime revisions on demand.
// It does not own the main process lifecycle — the caller passes a parent
// context cancelled on SIGTERM/SIGINT.
type Reloader struct {
    configPath string
    initial    *config.Config

    runtime  *runtime.Runtime
    server   *server.Server
    recorder *metrics.Recorder
    levelVar *slog.LevelVar
    logger   *slog.Logger
}

func New(
    configPath string,
    initial *config.Config,
    rt *runtime.Runtime,
    srv *server.Server,
    recorder *metrics.Recorder,
    levelVar *slog.LevelVar,
    logger *slog.Logger,
) *Reloader { ... }

// Run blocks until ctx.Done(); on each SIGHUP it triggers ReloadOnce.
// Errors are logged but never returned — reload failures keep the old config.
func (r *Reloader) Run(ctx context.Context) {
    sigCh := make(chan os.Signal, 1)
    signal.Notify(sigCh, syscall.SIGHUP)
    defer signal.Stop(sigCh)

    for {
        select {
        case <-ctx.Done(): return
        case <-sigCh:
            if err := r.ReloadOnce(ctx); err != nil {
                r.logger.Error("config reload failed", "err", err)
                r.recorder.ObserveReload(false)
            } else {
                r.logger.Info("config reloaded")
                r.recorder.ObserveReload(true)
            }
        }
    }
}

// ReloadOnce performs a single reload cycle. Exported for integration tests
// (so they can drive reloads deterministically without sending real signals).
func (r *Reloader) ReloadOnce(ctx context.Context) error { ... }
```

`ReloadOnce` algoritmi (executor aynan shu tartibda yozsin):

1. `newCfg, err := config.New(r.configPath).Load()` — qayta o'qish va validate.
   Error bo'lsa qaytarish.
2. **Diff & warn** — eski `r.initial` (yoki oxirgi muvaffaqiyatli reload natijasi — keyingi
   iteratsiyalarda `r.current *config.Config` field saqlanadi) bilan solishtirish:
   - `Server.Listen` o'zgargan bo'lsa: `slog.Warn("server.listen change requires restart, ignored")`
   - `Server.TLS.Enabled` o'zgargan bo'lsa: `slog.Warn("server.tls.enabled change requires restart, ignored")`
   - `Server.Read*/Write*/Idle*Timeout` yoki `MaxHeaderBytes`, `ShutdownTimeout` o'zgargan
     bo'lsa: warning, ignored.
   - `Telemetry.Log.Format` o'zgargan bo'lsa: warning, ignored.
   - `Telemetry.Metrics.{Enabled,Path}` o'zgargan bo'lsa: warning, ignored.
3. **Build new pool** — `backend.NewPool(newCfg.Backends, ..., newCfg.Health.Passive, r.logger,
   r.recorder)`. Error bo'lsa qaytarish (lekin atomic state'ga ta'sir yo'q).
4. **Build new balancer** — `balancer.New(newCfg.Balancer, newPool)`. Error bo'lsa qaytarish.
5. **Start new checker** — `checkerCtx, checkerCancel := context.WithCancel(ctx)` (parent ctx
   asl main ctx); `newChecker := health.NewActiveChecker(newCfg.Health.Active, newPool,
   r.logger, r.recorder)`; `newChecker.Start(checkerCtx)`.
6. **Atomic swap** — `oldRev := r.runtime.Apply(&runtime.Revision{Pool: newPool, Balancer:
   newBalancer, Checker: newChecker, CheckerCancel: checkerCancel})`.
7. **Stop old checker** — `oldRev.CheckerCancel()`; goroutine'da `oldRev.Checker.Wait()`
   chaqirish (timeout `5s`); agar deadline o'tsa `slog.Warn("old checker did not exit cleanly")`.
   `Wait()` chaqiruvi reload code path'ini blocklamasligi uchun goroutine'da.
8. **TLS cert reload** — agar `newCfg.Server.TLS.Enabled` (eski va yangi ikkalasida ham true):
   `r.server.ReloadCert(newCfg.Server.TLS.CertFile, newCfg.Server.TLS.KeyFile)` —
   agar error bo'lsa `slog.Error("tls cert reload failed", ...)`, **lekin** reload bu xato
   uchun fail deb sanalmaydi (cert o'zgarmagan bo'lishi mumkin); qaytariladi `nil` (success
   bilan davom). Eslatma: bu noaniqlik —**executor uchun aniq**: cert read fail = `error`
   qaytariladi, butun reload fail.
   - **Aniq qoida:** `newCfg.Server.TLS.Enabled==true` va eski ham true bo'lsa, cert read
     fail bo'lsa reload fail deb sanaladi. Aks holda success.
9. **Log level reload** — `level := parseLogLevel(newCfg.Telemetry.Log.Level)`;
   `r.levelVar.Set(level)`. Format fail uchun warning §1.4 §2.
10. `r.current = newCfg` — keyingi reload uchun saqlash.
11. Return `nil`.

#### Server cert reload (frozen)

`internal/server/server.go`'ga qo'shiladi:

```go
type Server struct {
    // ... existing fields
    certPtr atomic.Pointer[tls.Certificate]
}

// New (TLS path) — agar cfg.TLS.Enabled:
// 1. Initial cert/key load.
// 2. tls.Config.GetCertificate atomic pointer'dan qaytaradi.

if cfg.TLS.Enabled {
    cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
    if err != nil {
        return nil, fmt.Errorf("load cert: %w", err)
    }
    s.certPtr.Store(&cert)
    srv.TLSConfig = &tls.Config{
        MinVersion: parseMinVersion(cfg.TLS.MinVersion),
        GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
            return s.certPtr.Load(), nil
        },
    }
}

// ReloadCert reads new cert/key from disk and atomically swaps the pointer.
// Returns an error if the new files cannot be parsed; in that case the old
// certificate remains in use.
func (s *Server) ReloadCert(certFile, keyFile string) error {
    cert, err := tls.LoadX509KeyPair(certFile, keyFile)
    if err != nil {
        return fmt.Errorf("load cert: %w", err)
    }
    s.certPtr.Store(&cert)
    s.logger.Info("tls certificate reloaded", "cert", certFile)
    return nil
}
```

`ListenAndServeTLS(certFile, keyFile)` chaqiruvi `GetCertificate` borligida fayl
parametrlarini ishlatmaydi — Go stdlib TLSConfig'dagi `Certificates` yoki `GetCertificate`
mavjud bo'lsa shularni afzal ko'radi. Qoldirilgan parametrlar: `srv.ListenAndServeTLS("", "")`
ham ishlaydi (Go 1.23'da `Certificates`/`GetCertificate` mavjud bo'lsa fayl yo'lini majburlamaydi).
**Tasdiq:** `Server.Run` `tlsEnabled` bo'lsa `s.srv.ListenAndServeTLS("", "")` chaqirsin —
ya'ni cert load `New`'da bo'lib bo'ldi.

`Server` constructor signature o'zgarmaydi (cfg ichida hammasi bor); lekin `New` endi error
qaytaradi. `cmd/samo/main.go`'da error handling qo'shiladi.

#### Slog LevelVar (frozen)

`internal/telemetry/log/log.go`'ni yangilash:

```go
// New creates a configured slog logger plus a LevelVar that the caller can
// mutate at runtime to change verbosity. Returning the LevelVar is required
// so the reloader can apply log level changes without re-creating the handler.
func New(cfg config.LogConfig, w io.Writer) (*slog.Logger, *slog.LevelVar, error) {
    levelVar := new(slog.LevelVar)
    level, err := parseLevel(cfg.Level)
    if err != nil { return nil, nil, err }
    levelVar.Set(level)

    opts := &slog.HandlerOptions{Level: levelVar}

    var handler slog.Handler
    switch cfg.Format {
    case "json": handler = slog.NewJSONHandler(w, opts)
    case "text": handler = slog.NewTextHandler(w, opts)
    default:     return nil, nil, fmt.Errorf("invalid log format: %s", cfg.Format)
    }

    return slog.New(handler).With(slog.String("app", "samo")), levelVar, nil
}

func parseLevel(s string) (slog.Level, error) {
    switch s {
    case "debug": return slog.LevelDebug, nil
    case "info":  return slog.LevelInfo, nil
    case "warn":  return slog.LevelWarn, nil
    case "error": return slog.LevelError, nil
    default:      return 0, fmt.Errorf("invalid log level: %s", s)
    }
}
```

`parseLevel` exported (`ParseLevel`) qilinadi va reload'da ishlatiladi.

`internal/telemetry/log/log_test.go` yangilanadi: `New` uch qaytaradi; mavjud test'lar
moslashtiriladi; qo'shiladi `TestLevelVar_Set_AffectsHandler` — boshida `info`, `Set(Debug)`,
`logger.Debug` chiqishi.

#### Server mux (frozen)

`internal/server/server.go`'da `New`'ga `metricsHandler http.Handler` parametri qo'shiladi
(nil bo'lsa registratsiya yo'q):

```go
func New(cfg config.ServerConfig, logger *slog.Logger, proxyHandler http.Handler, metricsHandler http.Handler, metricsPath string) (*Server, error) {
    mux := http.NewServeMux()
    mux.Handle("/healthz", HealthHandler())
    if metricsHandler != nil {
        if metricsPath == "" || metricsPath == "/healthz" || metricsPath == "/" {
            return nil, fmt.Errorf("invalid metrics path: %q", metricsPath)
        }
        mux.Handle(metricsPath, metricsHandler)
    }
    mux.Handle("/", proxyHandler)
    // ... rest unchanged
}
```

Eslatma: `metricsPath` validation `config/validate.go`'da bajarilgan; bu yerda defensive check.

#### Reloadable vs non-reloadable diff jadvali

| Field                                    | Reloadable | M5 mexanizm                                      |
|------------------------------------------|------------|--------------------------------------------------|
| `server.listen`                          | Yo'q       | warn, ignor                                       |
| `server.{read,write,idle,header}Timeout` | Yo'q       | warn, ignor                                       |
| `server.shutdown_timeout`                | Yo'q       | warn, ignor                                       |
| `server.max_header_bytes`                | Yo'q       | warn, ignor                                       |
| `server.tls.enabled`                     | Yo'q       | warn, ignor                                       |
| `server.tls.cert_file`/`key_file`        | Ha         | atomic cert pointer swap                          |
| `server.tls.min_version`                 | Yo'q       | warn, ignor (TLSConfig immutable)                |
| `balancer`                               | Ha         | new balancer, new revision                        |
| `backends`                               | Ha         | new pool, new balancer, new revision              |
| `health.active.*`                        | Ha         | new checker (old cancelled)                       |
| `health.passive.*`                       | Ha         | new pool re-attaches passive trackers             |
| `telemetry.log.level`                    | Ha         | `LevelVar.Set`                                    |
| `telemetry.log.format`                   | Yo'q       | warn, ignor                                       |
| `telemetry.metrics.{enabled,path}`       | Yo'q       | warn, ignor                                       |

#### Benchmark stsenariy (frozen)

- **Mashina:** Mac M-series (yoki Linux Hetzner CX22 — agar ijaraga olish imkoni bo'lsa).
  Mashina spec'i `docs/benchmarks/m5.md` `## Environment` bo'limida yozilsin.
- **Tool:** vegeta (mavjud `test/load/` infra).
- **Backend'lar:** 3 ta `hashicorp/http-echo` Docker container, javob: `"ok"` 2-byte.
- **Load:** RR balancer, no TLS, no health check (yoki interval=10s — minimal interfere).
  Vegeta `RATE=500 DURATION=30s` (Makefile default).
- **Targets:** `test/load/targets.txt` (mavjud) — `GET http://127.0.0.1:8080/`.
- **O'lchanadigan:**
  - Achieved RPS (vegeta `requests/sec`)
  - Latency P50, P95, P99 (vegeta histogram)
  - Error rate (`success`)
  - CPU (`pidstat -p $SAMO_PID 1` o'rta 30s)
  - Memory (`pmap -x $SAMO_PID` yoki `/proc/$pid/status` `VmRSS`; macOS'da `ps -o rss=`)
- **Output formati:** `docs/benchmarks/m5.md` quyidagi struktura bilan:

```markdown
# M5 Baseline Benchmark

- **Date:** YYYY-MM-DD
- **Samo version:** <git describe>
- **Environment:** macOS / Linux, CPU model, RAM, Go 1.23.x
- **Tool:** vegeta vX.Y.Z
- **Scenario:** RR balancer, 3 echo backends, no TLS, no active health check

## Results

| Metric           | Value      |
|------------------|------------|
| Achieved RPS     | NNNN       |
| P50 latency      | X.X ms     |
| P95 latency      | X.X ms     |
| P99 latency      | X.X ms     |
| Success rate     | 100.0%     |
| CPU (avg)        | X.X cores  |
| Memory (RSS)     | XXX MB     |

## Methodology

[komponentlar, command'lar, raw report path]

## Comparison vs M3 baseline

[m3.md natijasi vs m5.md]
```

Baseline scenariy nomi: `m5-baseline-rr-3backends-30s-500rps`. Raw vegeta report
`test/load/results/m5-baseline-<timestamp>.txt`'da saqlanadi.

#### Delivery modeli

- Bitta branch `m5-observability-hot-reload`, bitta PR `main`'ga.
- Har task alohida commit (M1/M2/M3/M4 stil).
- **Tavsiya etilgan commit tartibi §6'da.**

#### Observability (M5)

- M4'da qo'shilgan barcha `slog` log'lar saqlanadi.
- Yangi `slog` event'lar:
  - `tls certificate reloaded` (info) — cert reload muvaffaqiyatli
  - `tls cert reload failed` (error)
  - `config reloaded` (info)
  - `config reload failed` (error)
  - `<field> change requires restart, ignored` (warn) — har non-reloadable field
  - `old checker did not exit cleanly` (warn) — wait timeout
- Har `/metrics` scrape'da log emit etilmaydi (volume yuqori bo'ladi).

---

## 2. Prerequisites

| Prerequisite                | Tekshirish                                    | Kutilgan                                                       |
|-----------------------------|-----------------------------------------------|----------------------------------------------------------------|
| M4 merged                   | `git log --oneline main \| head`              | `feat(m4): add health checks tls and graceful shutdown` bor    |
| Go toolchain                | `go version`                                  | `go1.23.x`                                                     |
| `golangci-lint`             | `golangci-lint --version`                     | `v1.62.0`                                                      |
| Docker + Compose v2         | `docker compose version`                      | demo va benchmark uchun                                        |
| `vegeta`                    | `vegeta -version`                             | v12.x (benchmark uchun)                                        |
| `openssl`                   | `openssl version`                             | 3.x (TLS reload integration test fallback)                    |
| `make ci` main              | `git checkout main && make ci`                | pass                                                           |
| Working dir                 | `pwd`                                         | `/Users/xbakhromjon/dev/techguru/samo`                         |
| Branch                      | `git status`                                  | clean; yangi branch `m5-observability-hot-reload`              |
| `prometheus/client_golang`  | `go list -m github.com/prometheus/client_golang 2>/dev/null` | mavjud emas — T1'da `go get` qo'shiladi          |

**Oldindan qabul qilingan qarorlar (pinned):**

| Element                                 | Qiymat                                                                | Manba                                       |
|-----------------------------------------|-----------------------------------------------------------------------|---------------------------------------------|
| Metrics library                         | `github.com/prometheus/client_golang` v1.x latest                     | DESIGN §4.8                                 |
| Endpoint location                       | Asosiy listener'da `/metrics`                                         | §1.4                                        |
| Reload signal                           | Faqat SIGHUP                                                          | §1.4                                        |
| Reload mexanizmi                        | `runtime.Runtime` atomic.Pointer revision swap                        | §1.4                                        |
| TLS cert reload                         | `tls.Config.GetCertificate` callback + atomic.Pointer                 | §1.4                                        |
| Log level reload                        | `slog.LevelVar`                                                       | §1.4                                        |
| Reloadable field'lar                    | §1.4 jadvali                                                          | §1.4                                        |
| Non-reloadable o'zgarishlar             | warn, ignor, eski qiymat saqlanadi                                    | §1.4                                        |
| Histogram bucket'lar                    | `samo_request_*`: DefBuckets; `samo_healthcheck_*`: §1.4 jadvali      | §1.4                                        |
| Path label                              | Qo'shilmaydi                                                          | §1.4                                        |
| Status label                            | To'liq raqam string                                                   | §1.4                                        |
| Error path metrika                      | M5'da yo'q (no backend label)                                         | §1.4                                        |
| poolCollector                           | Har scrape'da `Backend.Alive`/`Backend.Conns` o'qiydi                 | §1.4                                        |
| Benchmark stsenariy                     | RR + 3 echo + 30s × 500 RPS + no TLS                                  | §1.4                                        |
| Benchmark output                        | `docs/benchmarks/m5.md` (template §1.4)                               | §1.4                                        |

**Noaniqlik bo'lsa** — executor **to'xtaydi** (§7 Escalation).

---

## 3. Task breakdown

Task'lar **tartibda**. Dependencies task ID'lar bilan.

### T1 — Config types & validation (metrics)

**Goal:** `MetricsConfig` qo'shish, defaults yangilash, validate rule'lar; `prometheus/client_golang`
dep qo'shish.

**Dependencies:** yo'q.

**Steps:**

1. `go get github.com/prometheus/client_golang@latest`; `go mod tidy`; `go.mod`/`go.sum`
   commit.
2. `internal/config/config.go`'ga tip qo'shish:
   ```go
   type MetricsConfig struct {
       Enabled bool   `koanf:"enabled"`
       Path    string `koanf:"path"`
   }
   ```
   `TelemetryConfig`'ga `Metrics MetricsConfig \`koanf:"metrics"\`` field.
3. `Defaults()`'da:
   ```go
   Telemetry: TelemetryConfig{
       Log: LogConfig{Level: "info", Format: "json"},
       Metrics: MetricsConfig{Enabled: true, Path: "/metrics"},
   },
   ```
4. `internal/config/validate.go`'da:
   ```go
   if c.Telemetry.Metrics.Enabled {
       if !strings.HasPrefix(c.Telemetry.Metrics.Path, "/") {
           errs = append(errs, errors.New("telemetry.metrics.path must start with /"))
       }
       if c.Telemetry.Metrics.Path == "/healthz" || c.Telemetry.Metrics.Path == "/" {
           errs = append(errs, errors.New("telemetry.metrics.path must not collide with /healthz or /"))
       }
   }
   ```
5. `internal/config/config_test.go`'ga test'lar qo'shish:
   - `TestValidate_Metrics_Path_NotStartingSlash`
   - `TestValidate_Metrics_Path_HealthzCollision`
   - `TestValidate_Metrics_Disabled_AllowsEmptyPath` — `Enabled=false` bo'lsa path tekshirilmaydi.
   - `TestDefaults_MetricsEnabled` — default `Enabled=true`, `Path="/metrics"`.

**Files:**

- O'zgartiriladi: `go.mod`, `go.sum`, `internal/config/config.go`, `internal/config/validate.go`,
  `internal/config/config_test.go`

**Acceptance:**

- `go build ./...` toza
- `go test ./internal/config/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T2 — Metrics package (registry, recorder, pool collector)

**Goal:** `internal/telemetry/metrics/` paket — registry, recorder, pool collector, build info.

**Dependencies:** T1.

**Steps:**

1. Fayllar yaratish:
   - `internal/telemetry/metrics/registry.go` — §1.4 frozen API.
   - `internal/telemetry/metrics/recorder.go` — §1.4 frozen API.
   - `internal/telemetry/metrics/pool_collector.go` — `prometheus.Collector` impl.
   - `internal/telemetry/metrics/util.go` — `statusString(int) string` helper.
2. `Registry.New(poolSnapshot func() []PoolEntry)` ichida:
   - Yangi `prometheus.NewRegistry()` (default'larga emas — toza, `go_*` va `process_*` boshqa
     loyihalar bilan kolliziyani oldini oladi). M5'da go_/process_ metric'lar **yo'q** (M6+).
   - Counter/histogram/gauge'larni `prometheus.NewCounterVec`/`NewHistogramVec`/`NewGaugeVec`
     bilan yaratish, `prometheus.MustRegister` bilan register qilish.
   - `poolCollector{snapshot: poolSnapshot}`'ni register qilish.
   - `Recorder` struct'ini collector'larga reference bilan yaratib qaytarish.
3. `poolCollector`:
   ```go
   type poolCollector struct {
       up    *prometheus.Desc
       conns *prometheus.Desc
       snapshot func() []PoolEntry
   }

   func newPoolCollector(snapshot func() []PoolEntry) *poolCollector {
       return &poolCollector{
           up: prometheus.NewDesc("samo_backend_up", "Backend health (1=alive, 0=down)",
               []string{"backend"}, nil),
           conns: prometheus.NewDesc("samo_active_connections",
               "Active connections per backend", []string{"backend"}, nil),
           snapshot: snapshot,
       }
   }

   func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.up; ch <- c.conns }

   func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
       for _, e := range c.snapshot() {
           up := 0.0; if e.Alive { up = 1.0 }
           ch <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, up, e.URL)
           ch <- prometheus.MustNewConstMetric(c.conns, prometheus.GaugeValue, float64(e.Conns), e.URL)
       }
   }
   ```
4. `Registry.Handler()` — §1.4.
5. Test fayl `internal/telemetry/metrics/metrics_test.go`:
   - `TestRecorder_NilSafe` — `var r *Recorder; r.ObserveRequest(...)` panic yo'q.
   - `TestRecorder_ObserveRequest` — registry'da counter va histogram ko'paygan.
   - `TestRecorder_ObserveHealthCheck_PassFail` — `result` label "pass"/"fail" to'g'ri.
   - `TestRecorder_ObserveReload_SuccessFail`
   - `TestRecorder_ObservePassiveEjection`
   - `TestPoolCollector_EmitsAlivenessAndConns` — fake snapshot ikki entry; scrape natija
     `samo_backend_up{backend="..."} 1` va `samo_active_connections{backend="..."} N`.
   - `TestRegistry_HandlerServesMetrics` — `httptest.NewRecorder` orqali GET; status 200,
     `Content-Type: text/plain`, body'da `samo_requests_total` mavjud.
   - `TestStatusString_Caches` — 200, 502, 503 lar to'g'ri string.

**Files:**

- Yaratiladi: `internal/telemetry/metrics/registry.go`, `internal/telemetry/metrics/recorder.go`,
  `internal/telemetry/metrics/pool_collector.go`, `internal/telemetry/metrics/util.go`,
  `internal/telemetry/metrics/metrics_test.go`

**Acceptance:**

- `go test ./internal/telemetry/metrics/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza
- `go build ./...` toza

---

### T3 — Slog LevelVar refactor

**Goal:** `log.New` `*slog.LevelVar` qaytarsin; `ParseLevel` exported.

**Dependencies:** yo'q (T1/T2 dan mustaqil — parallel mumkin, ammo commit T2 dan keyin).

**Steps:**

1. `internal/telemetry/log/log.go`'ni §1.4 frozen API'ga ko'ra qayta yozish.
2. `internal/telemetry/log/log_test.go`:
   - Mavjud test'larni signature o'zgarishi bo'yicha moslashtirish (uchinchi qaytaruv —
     `_ = levelVar`).
   - Yangi test: `TestLevelVar_Set_AffectsHandler` — `New(cfg{Level:"info"}, buf)`,
     `levelVar.Set(slog.LevelDebug)`, `logger.Debug("x")`, buf'da `"x"` mavjud.
   - Yangi test: `TestParseLevel_AllValues` va `TestParseLevel_InvalidReturnsErr`.

**Files:**

- O'zgartiriladi: `internal/telemetry/log/log.go`, `internal/telemetry/log/log_test.go`

**Acceptance:**

- `go test ./internal/telemetry/log/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T4 — Backend & Pool recorder injection

**Goal:** `Backend.recorder`, `Backend.EnablePassive(... recorder)`, `Pool.NewPool(... recorder)`.

**Dependencies:** T2.

**Steps:**

1. `internal/backend/backend.go`:
   - `Backend` struct'ga `recorder *metrics.Recorder` field.
   - `EnablePassive` signature §1.4.
   - `observe` body §1.4.
2. `internal/backend/pool.go`:
   - `NewPool` signature §1.4 (`recorder *metrics.Recorder` qo'shildi); har `NewBackend`
     natijasida `be.EnablePassive(passiveCfg, logger, recorder)`.
3. `internal/backend/backend_test.go` va `internal/backend/passive_test.go`:
   - Barcha `NewPool(...)` chaqiruvlarini yangilash — `nil` recorder pass qilish.
   - Yangi test: `TestPassive_Eject_RecordsMetric` — fake recorder (interface yoki real
     `*Recorder` real registry bilan); eject so'ng `samo_passive_ejections_total` 1 ga oshgan.
4. `internal/backend/pool_test.go` — yangi imzo bilan moslashtirish.

**Files:**

- O'zgartiriladi: `internal/backend/backend.go`, `internal/backend/pool.go`,
  `internal/backend/backend_test.go`, `internal/backend/passive_test.go`,
  `internal/backend/pool_test.go`

**Acceptance:**

- `go test ./internal/backend/... -race -cover` pass, coverage ≥ 80%
- Mavjud test'lar buzilmaydi
- `go vet`, lint toza

---

### T5 — Active checker recorder injection

**Goal:** `NewActiveChecker(... recorder)`; har probe healthcheck metric.

**Dependencies:** T2.

**Steps:**

1. `internal/health/active.go`:
   - `ActiveChecker` struct'ga `recorder *metrics.Recorder` field.
   - `NewActiveChecker` signature §1.4.
   - `runForBackend` ichida probe oldidan `start := time.Now()`; probe natijasidan keyin
     `c.recorder.ObserveHealthCheck(be.URL().String(), ok, time.Since(start))`.
2. `internal/health/active_test.go`:
   - `NewActiveChecker(..., nil)`'ni hamma joyda ishlatish.
   - Yangi test: `TestActiveChecker_RecordsHealthCheckMetric` — real registry,
     `httptest.NewServer` 200; bir necha probe; `samo_healthcheck_total{result="pass"}` >= 1.

**Files:**

- O'zgartiriladi: `internal/health/active.go`, `internal/health/active_test.go`

**Acceptance:**

- `go test ./internal/health/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T6 — Proxy recorder injection + status wrapping

**Goal:** `proxy.Handler(... recorder)`; status code'ni capture qilib `samo_requests_*`
metrika yozish.

**Dependencies:** T2.

**Steps:**

1. `internal/proxy/recorder.go` yaratish — §1.4 `statusRecorder`.
2. `internal/proxy/proxy.go`:
   - `Handler` signature §1.4.
   - Body §1.4.
   - `UpstreamErrorHandler` — o'zgarmaydi (M5'da error path metric yo'q).
3. `internal/proxy/proxy_test.go`:
   - Mavjud test'larni `Handler(bal, logger, nil)` deb yangilash.
   - Yangi test fayl `internal/proxy/recorder_test.go`:
     - `TestStatusRecorder_DefaultsTo200` — agar WriteHeader hech qachon chaqirilmasa, `Status()==200`.
     - `TestStatusRecorder_FirstWriteHeaderWins` — 201 keyin 500; `Status()==201`.
     - `TestStatusRecorder_ForwardsToUnderlying` — underlying ResponseWriter status'ni qabul qilgan.
   - Yangi test: `TestHandler_RecordsRequestMetric` — real registry, fake balancer + fake
     backend (httptest); 1 ta GET so'rov; `samo_requests_total{backend=...,method="GET",status="200"}`
     == 1; `samo_request_duration_seconds_count == 1`.

**Files:**

- Yaratiladi: `internal/proxy/recorder.go`, `internal/proxy/recorder_test.go`
- O'zgartiriladi: `internal/proxy/proxy.go`, `internal/proxy/proxy_test.go`

**Acceptance:**

- `go test ./internal/proxy/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T7 — Server: metrics mux + TLS GetCertificate

**Goal:** `server.New` mux'iga `/metrics` qo'shadi; TLS `GetCertificate` callback va
`ReloadCert`.

**Dependencies:** T1, T2.

**Steps:**

1. `internal/server/server.go`:
   - `Server` struct'ga: `certPtr atomic.Pointer[tls.Certificate]`,
     `certFile string`, `keyFile string` (mavjud); `tlsConfig *tls.Config` (cache).
   - `New` signature §1.4 (metricsHandler + metricsPath qo'shildi); `error` qaytaradi
     (cert load fail uchun). Imzo:
     ```go
     func New(
         cfg config.ServerConfig,
         logger *slog.Logger,
         proxyHandler http.Handler,
         metricsHandler http.Handler,
         metricsPath string,
     ) (*Server, error)
     ```
   - TLS path:
     ```go
     if cfg.TLS.Enabled {
         cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
         if err != nil { return nil, fmt.Errorf("load cert: %w", err) }
         s.certPtr.Store(&cert)
         srv.TLSConfig = &tls.Config{
             MinVersion: parseMinVersion(cfg.TLS.MinVersion),
             GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
                 return s.certPtr.Load(), nil
             },
         }
     }
     ```
   - `Run` ichida TLS path: `s.srv.ListenAndServeTLS("", "")` — `GetCertificate` ishlatiladi.
   - Yangi metod `func (s *Server) ReloadCert(certFile, keyFile string) error` — §1.4.
2. `internal/server/server_test.go`:
   - Mavjud test'larni yangi imzoga moslashtirish.
   - Yangi test'lar:
     - `TestServer_MetricsEndpoint_Returns200` — `httptest`-based; metricsHandler bo'sh
       handler emas (`promhttp.HandlerFor(reg, ...)` minimal); GET `/metrics` — 200.
     - `TestServer_MetricsPathCollision_ReturnsErr` — metricsPath `/healthz` bo'lsa New error.
     - `TestServer_TLS_GetCertificate_ReloadCert` — initial cert; `ReloadCert` chaqiriladi
       boshqa cert'ga; ikkinchi handshake'da yangi cert (serial number tekshirish).
     - `TestServer_TLS_ReloadCert_BadFile_ReturnsErr_KeepsOld` — bad path, error qaytadi,
       eski cert ishlashda davom etadi.

**Files:**

- O'zgartiriladi: `internal/server/server.go`, `internal/server/server_test.go`

**Acceptance:**

- `go test ./internal/server/... -race -cover` pass, coverage ≥ 70%
- `go vet`, lint toza

---

### T8 — Runtime package

**Goal:** `internal/runtime/` — atomic revision swap.

**Dependencies:** yo'q (T1–T7 dan mustaqil — ammo commit T7 dan keyin).

**Steps:**

1. `internal/runtime/runtime.go` — §1.4 frozen API.
2. `internal/runtime/runtime_test.go`:
   - `TestRuntime_CurrentReturnsInitial`
   - `TestRuntime_ApplySwapsAtomically_ReturnsOld`
   - `TestRuntime_ConcurrentReadDuringSwap` — 100 goroutine read, 20 goroutine write, 1000
     iter; `-race` clean; `Current()` hech qachon nil emas.

**Files:**

- Yaratiladi: `internal/runtime/runtime.go`, `internal/runtime/runtime_test.go`

**Acceptance:**

- `go test ./internal/runtime/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T9 — Reloader package

**Goal:** `internal/reload/` — SIGHUP'da reload pipeline.

**Dependencies:** T1, T2, T3, T4, T5, T7, T8.

**Steps:**

1. `internal/reload/reload.go` — §1.4 frozen API.
2. `Reloader` struct'iga qo'shimcha field: `current *config.Config` — diff hisoblash uchun.
   `New`'da `current = initial`.
3. `ReloadOnce` algoritmi §1.4. Diff funksiyasi `internal/reload/diff.go`'da:
   ```go
   // diffNonReloadable returns a slice of warning strings for changed fields
   // that cannot be reloaded at runtime.
   func diffNonReloadable(old, new *config.Config) []string {
       var warns []string
       if old.Server.Listen != new.Server.Listen {
           warns = append(warns, "server.listen change requires restart, ignored")
       }
       if old.Server.TLS.Enabled != new.Server.TLS.Enabled {
           warns = append(warns, "server.tls.enabled change requires restart, ignored")
       }
       // ... barcha non-reloadable field'lar §1.4 jadvali bo'yicha
       return warns
   }
   ```
4. `Reloader.applyLogLevel(newLevel string)` — `ParseLevel` chaqiradi; error bo'lsa warn,
   eski level qoladi.
5. Test fayl `internal/reload/reload_test.go`:
   - `TestReloadOnce_NewBackend_AppliedToRuntime` — initial config 2 backend, ReloadOnce
     bilan 3 backend; `runtime.Current().Pool.Len() == 3`; eski revision'ning checker
     CheckerCancel chaqirilgan; yangi checker started.
   - `TestReloadOnce_BadYAML_KeepsOldConfig` — bad config path; error qaytaradi; runtime
     o'zgarmagan.
   - `TestReloadOnce_ValidationFail_KeepsOldConfig` — invalid balancer name; error;
     runtime o'zgarmagan.
   - `TestReloadOnce_ListenChange_WarnsButSucceeds` — server.listen o'zgargan; reload
     muvaffaqiyatli (boshqa field'lar uchun); warning log; runtime'ning serveri eski listen'da
     qoldi.
   - `TestReloadOnce_LogLevelChange_AppliesViaLevelVar` — info → debug; LevelVar `Debug`
     bo'lib o'zgardi.
   - `TestReloadOnce_TLSCertReload_FileChanged` — initial cert A; cert fayl B'ga yoziladi
     (in-place); ReloadOnce; `server.ReloadCert` chaqirilgan (mock yoki real).
   - `TestReloadOnce_TLSCertReload_BadFile_ReturnsErr` — bad cert content; error.
   - `TestRun_HandlesSIGHUP` — kanal yuboriladi (test'da `signal.Notify`'ni mock qilish
     qiyin; o'rniga `Run` ichidagi sigCh bevosita chaqiriladi yoki `ReloadOnce` test'lari
     etarli; `Run` uchun lekin yumshoq smoke: `ctx, cancel := context.WithCancel(...)`,
     `go r.Run(ctx)`, 50ms keyin cancel, qaytadi 100ms ichida).

**Files:**

- Yaratiladi: `internal/reload/reload.go`, `internal/reload/diff.go`,
  `internal/reload/reload_test.go`

**Acceptance:**

- `go test ./internal/reload/... -race -cover` pass, coverage ≥ 75%
- `go vet`, lint toza

---

### T10 — Wire everything in main

**Goal:** `cmd/samo/main.go` — metrics, runtime, reloader; har joyga to'g'ri ketma-ketlikda.

**Dependencies:** T1–T9.

**Steps:**

1. `cmd/samo/main.go`'ni yangilash (executor uchun shablon):
   ```go
   func main() {
       configPath := flag.String("config", "", "...")
       version := flag.Bool("version", false, "...")
       flag.Parse()

       if *version { fmt.Println(Version); os.Exit(0) }
       if *configPath == "" { /* error */ }

       cfg, err := config.New(*configPath).Load()
       if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }

       logger, levelVar, err := logpkg.New(cfg.Telemetry.Log, os.Stderr)
       if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
       slog.SetDefault(logger)

       // Runtime placeholder; pool/balancer/checker are wired below and stored.
       rt := runtime.New(nil) // overwritten before any reader runs

       // Metrics registry — pool snapshot reads from rt.Current().Pool.
       reg := metrics.New(func() []metrics.PoolEntry {
           rev := rt.Current()
           if rev == nil || rev.Pool == nil { return nil }
           bes := rev.Pool.Snapshot()
           out := make([]metrics.PoolEntry, 0, len(bes))
           for _, b := range bes {
               out = append(out, metrics.PoolEntry{
                   URL: b.URL().String(), Alive: b.Alive(), Conns: b.Conns(),
               })
           }
           return out
       })
       recorder := reg.Recorder()
       recorder.SetBuildInfo(Version)

       upstreamErrH := proxy.UpstreamErrorHandler(logger)
       pool, err := backend.NewPool(cfg.Backends, upstreamErrH, cfg.Health.Passive, logger, recorder)
       if err != nil { logger.Error("pool init failed", "err", err); os.Exit(1) }
       bal, err := balancer.New(cfg.Balancer, pool)
       if err != nil { logger.Error("balancer init failed", "err", err); os.Exit(1) }

       proxyHandler := proxy.Handler(bal, logger, recorder)

       ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)

       checkerCtx, checkerCancel := context.WithCancel(ctx)
       checker := health.NewActiveChecker(cfg.Health.Active, pool, logger, recorder)
       checker.Start(checkerCtx)

       rt.Apply(&runtime.Revision{
           Pool: pool, Balancer: bal, Checker: checker, CheckerCancel: checkerCancel,
       })

       var metricsHandler http.Handler
       metricsPath := cfg.Telemetry.Metrics.Path
       if cfg.Telemetry.Metrics.Enabled {
           metricsHandler = reg.Handler()
       }
       srv, err := server.New(cfg.Server, logger, proxyHandler, metricsHandler, metricsPath)
       if err != nil { logger.Error("server init failed", "err", err); os.Exit(1) }

       reloader := reload.New(*configPath, cfg, rt, srv, recorder, levelVar, logger)
       go reloader.Run(ctx)

       logger.Info("samo starting",
           "version", Version,
           "listen", cfg.Server.Listen,
           "tls", cfg.Server.TLS.Enabled,
           "metrics", cfg.Telemetry.Metrics.Enabled,
       )

       err = srv.Run(ctx)
       stop()

       // Stop current revision's checker
       cur := rt.Current()
       if cur != nil && cur.CheckerCancel != nil { cur.CheckerCancel() }
       if cur != nil && cur.Checker != nil { cur.Checker.Wait() }

       if err != nil { logger.Error("server exited", "err", err); os.Exit(1) }
       logger.Info("samo stopped cleanly")
   }
   ```

2. **Muhim ketma-ketlik:**
   - `runtime.New(nil)` — placeholder; `metrics.New`'ning `poolSnapshot` callback'i
     `rt.Current()` chaqiradi. Build paytida hech kim scrape qilmaydi, shu sababli nil
     guard yetarli (callback ichida).
   - `rt.Apply(...)` — server start'idan oldin amalga oshiriladi. `proxy.Handler` allaqachon
     `bal` reference'ini ushlab oldi (eski balancer); reload'da `proxy.Handler` o'zi
     o'zgarmaydi, balki `runtime.Current().Balancer`'ga qarab ishlashi kerak.
   - **Aniqlik:** `proxy.Handler` `b balancer.Balancer` ni qabul qiladi va shu reference'ni
     ishlatadi. Reload paytida bu reference o'zgarmaydi. Hot reload'ning balancer/backend
     o'zgarishlari **proxy handler darajasida ko'rinmaydi** — bu **noto'g'ri**.

   **TUZATISH (frozen):** `proxy.Handler` signature'ini qayta ko'rib chiqamiz —
   balancer reference o'rniga **getter** qabul qilsin:
   ```go
   func Handler(getBalancer func() balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler
   ```
   Va asosiyda:
   ```go
   proxyHandler := proxy.Handler(
       func() balancer.Balancer { return rt.Current().Balancer },
       logger, recorder,
   )
   ```

   **Bu o'zgarishni T6'ga ko'chirish kerak emas** — main.go'da o'rang. T6'da signature
   `b balancer.Balancer` qabul qilgan. Endi T10'da signature `func() balancer.Balancer`
   ga o'zgaradi.

   **Qaror (executor uchun):** T6'da signature
   `func Handler(getBalancer func() balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler`
   sifatida yozilsin (i.e. T6 boshidayoq getter shaklida). T6 test'larida ham
   `proxy.Handler(func() balancer.Balancer { return bal }, logger, nil)` deb chaqiriladi.
   Bu plan o'rniga **§1.4 frozen**'ga shu yerda qo'shiladi.

   **Frozen (override §1.4 yuqori):** `proxy.Handler` signature M5'da:
   ```go
   func Handler(getBalancer func() balancer.Balancer, logger *slog.Logger, recorder *metrics.Recorder) http.Handler
   ```

3. `slog.SetDefault(logger)` — saqlanadi.

4. `logger.Info("samo starting", ...)` — `metrics` field qo'shilgan.

**Files:**

- O'zgartiriladi: `cmd/samo/main.go`, `internal/proxy/proxy.go` (signature getter shakliga
  — T6 step'ni shu yerda yangilash), `internal/proxy/proxy_test.go`

**Acceptance:**

- `make build` toza
- `./bin/samo -config configs/example.yaml` ishga tushadi:
  - `curl http://127.0.0.1:8080/metrics` 200
  - `curl http://127.0.0.1:8080/healthz` 200
  - `curl http://127.0.0.1:8080/` (no backend) 503; metric oshmaydi
- `go vet`, lint toza

---

### T11 — Integration tests (metrics, reload, tls reload)

**Goal:** 3 ta yangi integration test fayl E2E behaviour'ni tekshiradi.

**Dependencies:** T10.

**Steps:**

1. `test/integration/metrics_test.go` (build tag `//go:build integration`):

   Subtest'lar:
   - `TestMetrics_EndpointReturns200_WithExpectedMetricFamilies`:
     - 1 ta `httptest.Server` backend, 200 response.
     - Samo binary build, ishga tushiriladi (mavjud helper `startSamoProcess`).
     - 50 ta GET `/` so'rov — har biri 200.
     - GET `/metrics` — body'da har 9 metric nomi mavjud (`samo_requests_total`,
       `samo_request_duration_seconds`, `samo_backend_up`, `samo_active_connections`,
       `samo_healthcheck_total`, `samo_healthcheck_duration_seconds`,
       `samo_config_reload_total` — to'g'ri, hech qachon reload bo'lmagan ham,
       OBJECT bo'lishi shart bo'lmasligi mumkin — **aniq:** Counter Vec hech qachon
       inc bo'lmasa, scrape'da chiqmaydi. Shu sababli `samo_config_reload_total`'ni
       `samo_passive_ejections_total`'ni body tekshiruvidan **chiqaramiz**;
       qolgan 7'ni tekshiramiz; `samo_build_info`'ni alohida tekshiramiz).
   - `TestMetrics_RequestCounterIncrements`:
     - 100 ta GET; scrape'da `samo_requests_total{...,status="200"}` parse qilinadi (regex);
       100'dan kam bo'lmaydi.
   - `TestMetrics_BackendUp_FlipsOnHealthCheck`:
     - 1 backend doim 500 `/healthz` — config'da unhealthy_threshold=2, interval=100ms.
     - 500ms kut.
     - GET `/metrics` — `samo_backend_up{backend="..."} 0` mavjud.

2. `test/integration/reload_test.go`:

   Helper: `func writeConfig(t, path, content string)` — fayl yozadi.

   Subtest'lar:
   - `TestReload_AddsBackend`:
     - tmpfile config — 1 ta backend.
     - Samo ishga tushiriladi.
     - 20 GET; `samo_requests_total` parse — backend1 ko'p oldi.
     - `writeConfig` yangi config — 2 ta backend (yangi `httptest.Server`).
     - `kill -HUP <pid>`.
     - 200ms kut.
     - 20 GET; backend2 ham trafik oldi.
     - `samo_config_reload_total{status="success"}` >= 1.
   - `TestReload_BadConfig_KeepsOld`:
     - Initial valid config; samo ishga tushdi; 5 ta so'rov OK.
     - Config'ga invalid YAML yozish.
     - `kill -HUP`.
     - 200ms kut.
     - 5 ta so'rov hali ham OK (eski config).
     - `samo_config_reload_total{status="fail"}` >= 1.
   - `TestReload_LogLevelChange`:
     - Initial `level: info`; samo ishga tushdi (stderr capture); debug log yo'q.
     - Config'ga `level: debug` yozish.
     - `kill -HUP`.
     - 1 ta GET trigger qilish (active checker debug `probe` log emit qiladi keyingi
       interval'da).
     - 1s kut; stderr'da `level=DEBUG` yoki `"probe"` debug log keladi.

3. `test/integration/tls_reload_test.go`:

   Subtest'lar:
   - `TestTLS_CertReload_OnSIGHUP`:
     - `writeIntegrationCert` (mavjud helper M4) — cert A.
     - Config TLS enabled, cert/key fayl A.
     - Samo ishga tushadi.
     - `https://...` GET orqali serial number A olinadi (`tls.ConnectionState.PeerCertificates[0].SerialNumber`).
     - cert/key fayllarini in-place B sertifikat bilan yozish (yangi serial).
     - `kill -HUP`.
     - 200ms kut.
     - Yangi `https://` GET — serial B.
   - `TestTLS_CertReload_BadFile_KeepsOld`:
     - Cert A; samo ishlamoqda.
     - cert fayl'iga yaroqsiz content yozish.
     - `kill -HUP`.
     - 200ms kut.
     - GET'da hali serial A — eski cert.
     - `samo_config_reload_total{status="fail"}` >= 1.

   **Eslatma:** in-flight TLS connection'lar buzilmasligini test qilish murakkab — M5'da
   skip; manual verification §5.

4. **Helper konsolidatsiya (ixtiyoriy lekin tavsiya):** `test/integration/helpers_test.go`'da
   `parseMetric(body, name, labels) float64` helper — Prometheus text format'idan ekstrakt qilish.

**Files:**

- Yaratiladi: `test/integration/metrics_test.go`, `test/integration/reload_test.go`,
  `test/integration/tls_reload_test.go`
- Ehtimol o'zgartiriladi: `test/integration/helpers_m4_test.go` (parseMetric helper)

**Acceptance:**

- `make test-integration` lokal pass
- CI integration job yashil
- 3 marta ketma-ket run'da flaky emas (timing kamida 5x margin)

---

### T12 — Benchmark run + docs

**Goal:** `docs/benchmarks/m5.md` — baseline natijalari.

**Dependencies:** T10.

**Steps:**

1. Lokal mashina yoki Hetzner CX22'da:
   - `make demo-up` (3 backend + samo Docker stack).
   - **Yoki** native: `make build`; 3 ta `http-echo` Docker container manual; samo native run.
   - `vegeta attack -targets=test/load/targets.txt -rate=500/s -duration=30s | tee
     test/load/results/m5-baseline-$(date -u +%Y%m%dT%H%M%SZ).bin | vegeta report >
     test/load/results/m5-baseline-$(date -u +%Y%m%dT%H%M%SZ).txt`
   - `pidstat -p $(pgrep samo) 1 30` — CPU avg.
   - Memory: macOS `ps -o rss= -p $(pgrep samo)` boshida va oxirida; Linux `cat /proc/<pid>/status | grep VmRSS`.
2. `docs/benchmarks/m5.md` yozish — §1.4 template asosida; raw report path kiritilsin.
3. `test/load/README.md`'ga m5 stsenariy ko'rsatmasi qo'shish:
   - "M5 baseline: `make demo-up && make load-test` (RATE=500 DURATION=30s default)".

**Files:**

- Yaratiladi: `docs/benchmarks/m5.md`, `test/load/results/m5-baseline-<ts>.txt`,
  `test/load/results/m5-baseline-<ts>.bin`
- O'zgartiriladi: `test/load/README.md`

**Acceptance:**

- `docs/benchmarks/m5.md` mavjud, jadval to'ldirilgan, methodology yozilgan
- Achieved RPS >= 450/s (10% margin under 500/s target), success rate 100%,
  P99 < 50ms (margin under 10ms maqsadi). Agar yetmasa — R11.

---

### T13 — ADR, example config, README, demo

**Goal:** Hujjatlar va demo stack yangilash.

**Dependencies:** T1–T12.

**Steps:**

1. `docs/adr/0005-config-hot-reload.md` yaratish. Mazmuni qisqacha:
   - **Status:** Accepted
   - **Context:** M5 hot reload talab; restart costy.
   - **Decision:** SIGHUP signal; atomic revision swap (`runtime.Runtime`); reloadable subset
     §1.4 jadvali; non-reloadable warn+ignor; TLS cert `GetCertificate` callback; log level
     `slog.LevelVar`.
   - **Alternatives considered:** fsnotify (post-MVP — ortiqcha murakkablik), full restart
     (zero-downtime emas), gRPC admin API (post-MVP).
   - **Consequences:** soddalik vs cheklangan reload subset; cert reload faqat fayl path'dan;
     in-flight reload paytida eski revision'da yakunlanadi.
   Format mavjud `0001`–`0004` bilan bir xil.

2. `configs/example.yaml`'ga blok qo'shish:
   ```yaml
   telemetry:
     log:
       level: info
       format: json
     # Prometheus metrics endpoint (M5). Default enabled at /metrics.
     # metrics:
     #   enabled: true
     #   path: /metrics
   ```

3. `deployments/docker/samo.yaml`'ga `telemetry.metrics.enabled: true` qo'shish (default
   bo'lsa ham aniq yozilsin demo aniq bo'lsin).

4. `deployments/docker/compose.yaml`'da samo container'ga `port mapping` 8080 mavjud
   bo'lsa, `/metrics` ham shu portda chiqadi — alohida port kerak emas.

5. `README.md`'da:
   - "Hozirgi holat":
     ```markdown
     - [x] M5 — Prometheus metrics, config hot reload, TLS cert reload, baseline benchmark
     ```
   - Yangi bo'lim "Metrics":
     ```markdown
     ## Metrics

     `telemetry.metrics.enabled: true` (default) bilan samo `/metrics` endpoint'ida
     Prometheus formatda metrika chiqaradi:

     - `samo_requests_total{backend,method,status}`
     - `samo_request_duration_seconds{backend,method}` (histogram)
     - `samo_backend_up{backend}`, `samo_active_connections{backend}`
     - `samo_healthcheck_total{backend,result}`, `samo_healthcheck_duration_seconds{backend}`
     - `samo_config_reload_total{status}`, `samo_passive_ejections_total{backend}`
     - `samo_build_info{version}`

     Path konfiguratsiya: `telemetry.metrics.path` (default `/metrics`).
     ```
   - Yangi bo'lim "Config hot reload":
     ```markdown
     ## Config hot reload

     `kill -HUP <pid>` — samo config faylini qayta o'qiydi. Reloadable: `backends`, `balancer`,
     `health.*`, `telemetry.log.level`, `server.tls.cert_file`/`key_file`. Boshqa o'zgarishlar
     (port, listen, tls.enabled) restart talab qiladi va warning bilan ignor qilinadi.

     Config validate fail bo'lsa, eski config saqlanadi va `samo_config_reload_total{status="fail"}`
     oshadi. Tafsilot: [`docs/adr/0005-config-hot-reload.md`](docs/adr/0005-config-hot-reload.md).
     ```
   - Yangi bo'lim "Benchmark":
     ```markdown
     ## Benchmark

     Baseline natijalari: [`docs/benchmarks/m5.md`](docs/benchmarks/m5.md).
     Lokal qayta ishga tushirish: `make demo-up && make load-test`.
     ```

**Files:**

- Yaratiladi: `docs/adr/0005-config-hot-reload.md`
- O'zgartiriladi: `configs/example.yaml`, `deployments/docker/samo.yaml`, `README.md`,
  `docs/DESIGN.md` (§4.7 va §4.8 finalizatsiya — mavjud yozuvni M5 deliverables bilan
  to'ldirish; agar §4.7 yo'q bo'lsa, `## 4.7 Config reload` bo'limi qo'shish).

**Acceptance:**

- README render to'g'ri, link'lar ishlaydi
- `./bin/samo -config configs/example.yaml` ishga tushadi
- `make demo-up` samo va 3 backend bilan ishlaydi; `curl http://127.0.0.1:8080/metrics` 200
- Roadmap indeks `docs/plans/README.md §6` jadvalida M5 row "Approved → In Progress →
  Completed" sifatida statusi yangilanadi (ushbu plan'ning frontmatter va README index).

---

## 4. Deliverables checklist

- [ ] **T1** Config types (metrics) + validation + dep update
- [ ] **T2** Metrics package (registry, recorder, pool collector) + test
- [ ] **T3** Slog LevelVar refactor + test
- [ ] **T4** Backend & Pool recorder injection
- [ ] **T5** Active checker recorder injection
- [ ] **T6** Proxy recorder injection + status wrapping (signature getter shaklida)
- [ ] **T7** Server: metrics mux + TLS GetCertificate + ReloadCert
- [ ] **T8** Runtime package (atomic revision swap)
- [ ] **T9** Reloader package (SIGHUP pipeline)
- [ ] **T10** Wire everything in `cmd/samo/main.go`
- [ ] **T11** Integration tests (metrics, reload, tls reload)
- [ ] **T12** Benchmark run + `docs/benchmarks/m5.md`
- [ ] **T13** ADR 0005, example config, README, demo
- [ ] `make ci` lokal pass
- [ ] GitHub Actions CI yashil

---

## 5. Verification (end-to-end)

```bash
# 0. Clean CI
make clean
make ci

# 1. Metrics endpoint
./bin/samo -config configs/example.yaml &
SAMO_PID=$!
sleep 1
for i in $(seq 1 100); do curl -s -o /dev/null http://127.0.0.1:8080/; done
curl -s http://127.0.0.1:8080/metrics | grep -E "^samo_(requests_total|request_duration_seconds_count|backend_up|active_connections|build_info)"
# Hammasi mavjud bo'lishi kerak
kill -TERM $SAMO_PID; wait $SAMO_PID

# 2. Hot reload — yangi backend qo'shish
cp configs/example.yaml /tmp/samo-reload.yaml
# /tmp/samo-reload.yaml'ga 3-backend qo'lda qo'shing (10003)
./bin/samo -config /tmp/samo-reload.yaml &
SAMO_PID=$!
sleep 1
# 3 backend'ga teng tushishini ko'rish
for i in $(seq 1 30); do curl -s http://127.0.0.1:8080/ -o /dev/null -w "%{http_code} "; done
echo
# /tmp/samo-reload.yaml'dan 10003-backend olib tashlash
kill -HUP $SAMO_PID
sleep 1
curl -s http://127.0.0.1:8080/metrics | grep samo_config_reload_total
# samo_config_reload_total{status="success"} >= 1
kill -TERM $SAMO_PID; wait $SAMO_PID

# 3. Hot reload — bad config keeps old
./bin/samo -config /tmp/samo-reload.yaml &
SAMO_PID=$!
sleep 1
echo "garbage: [" > /tmp/samo-reload.yaml   # buzilgan YAML
kill -HUP $SAMO_PID
sleep 1
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8080/   # 200 (eski config)
curl -s http://127.0.0.1:8080/metrics | grep 'samo_config_reload_total{status="fail"}'
kill -TERM $SAMO_PID; wait $SAMO_PID

# 4. TLS cert hot reload
mkdir -p /tmp/samo-tls
openssl req -x509 -newkey rsa:2048 -keyout /tmp/samo-tls/key.pem -out /tmp/samo-tls/cert.pem \
  -days 1 -nodes -subj "/CN=localhost.A"
cat > /tmp/samo-tls.yaml <<'YAML'
server:
  listen: ":8443"
  read_header_timeout: 5s
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 120s
  max_header_bytes: 1048576
  shutdown_timeout: 30s
  tls:
    enabled: true
    cert_file: /tmp/samo-tls/cert.pem
    key_file: /tmp/samo-tls/key.pem
    min_version: "1.2"
balancer: roundrobin
backends:
  - { url: "http://127.0.0.1:10001" }
health: { active: { enabled: false }, passive: { enabled: false } }
telemetry: { log: { level: info, format: json }, metrics: { enabled: true, path: /metrics } }
YAML
./bin/samo -config /tmp/samo-tls.yaml &
SAMO_PID=$!
sleep 1
SERIAL_A=$(echo | openssl s_client -connect 127.0.0.1:8443 -servername localhost 2>/dev/null | openssl x509 -noout -serial)
echo "before reload: $SERIAL_A"

# Cert ni yangilash (boshqa CN)
openssl req -x509 -newkey rsa:2048 -keyout /tmp/samo-tls/key.pem -out /tmp/samo-tls/cert.pem \
  -days 1 -nodes -subj "/CN=localhost.B"
kill -HUP $SAMO_PID
sleep 1
SERIAL_B=$(echo | openssl s_client -connect 127.0.0.1:8443 -servername localhost 2>/dev/null | openssl x509 -noout -serial)
echo "after  reload: $SERIAL_B"
# SERIAL_A != SERIAL_B bo'lishi kerak
kill -TERM $SAMO_PID; wait $SAMO_PID

# 5. Graceful shutdown — M4 regression
# (M4'dagi shu qadamni qaytarish — kutilgan natija o'zgarmasin)

# 6. Benchmark
make demo-up
sleep 5
make load-test  # default RATE=500 DURATION=30s
make demo-down
# Natija test/load/results/<timestamp>.txt da; qiymatlar docs/benchmarks/m5.md bilan kelishadi
```

Agar barcha qadamlar kutilgan natija chiqarsa, **M5 Completed**.

---

## 6. Commit strategiyasi

Tavsiya qilingan ketma-ketlik:

| #  | Subject                                                                         |
|----|---------------------------------------------------------------------------------|
| 1  | `feat(config): T1 metrics config + prometheus dep`                               |
| 2  | `feat(metrics): T2 registry, recorder, pool collector`                           |
| 3  | `refactor(log): T3 expose slog LevelVar for hot reload`                          |
| 4  | `feat(backend): T4 inject metrics recorder into backend and pool`                |
| 5  | `feat(health): T5 record healthcheck metrics in active checker`                  |
| 6  | `feat(proxy): T6 record request metrics with status wrapper`                     |
| 7  | `feat(server): T7 serve /metrics and reload TLS cert via GetCertificate`         |
| 8  | `feat(runtime): T8 atomic revision swap`                                         |
| 9  | `feat(reload): T9 SIGHUP-driven config hot reload`                               |
| 10 | `feat(m5): T10 wire metrics, runtime, reloader in main`                          |
| 11 | `test(integration): T11 metrics, reload, tls cert reload end-to-end`             |
| 12 | `docs(benchmarks): T12 m5 baseline benchmark results`                            |
| 13 | `docs(m5): T13 ADR 0005, example config, README, demo`                           |

Bitta branch `m5-observability-hot-reload`, bitta PR main'ga. Squash yo'q.

---

## 7. Risks & escalation

| #   | Hodisa                                                                                                  | Aksiya                                                                                       |
|-----|---------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------|
| R1  | `prometheus/client_golang` go.mod tidy paytida transitive dep konflikt qiladi                            | To'xtat, `go mod why` chiqishini xabar qil; plan update so'ra                                 |
| R2  | `httputil.ReverseProxy` streaming response'da `WriteHeader` chaqirilmaydi → status capture xato          | To'xtat, `httpsnoop` library yoki `Hijacker` interface bilan kengaytirishni so'ra             |
| R3  | poolCollector scrape paytida pool snapshot O(N) lock olib latency oshadi (N>1000)                        | M5'da scope kichik (≤10 backend); 1k+ M6+ — qayd et, harakat yo'q                             |
| R4  | Reload paytida eski checker `Wait()` deadlock (active probe `ctx.Done()`'ga javob bermaydi)              | To'xtat, `internal/health/active.go` har joyda `select { case <-ctx.Done(): return }` borligini tekshir |
| R5  | `tls.Config.GetCertificate` callback nil cert qaytarsa handshake fail                                   | `New`'da initial cert load fail bo'lsa darhol error qaytariladi; runtime'da nil bo'lmaydi      |
| R6  | Integration `reload_test.go` SIGHUP yetib bormaydi (signal race)                                         | To'xtat, `Reloader.ReloadOnce`'ni signal o'rniga to'g'ridan-to'g'ri chaqirish opsiyasini so'ra (test-only) |
| R7  | `samo_request_duration_seconds` histogram cardinality ko'p (backend × method) → memory                  | M5 scope cheklangan (3-10 backend, ~5 method); kuzatilsin                                     |
| R8  | Benchmark mashina yo'q yoki RPS 500'ga yetmaydi                                                          | Acceptance §1.3 #14 yumshatish kerak bo'lsa to'xtat, foydalanuvchi bilan kelishish so'ra      |
| R9  | TLS cert reload integration test flaky (timing — `kill -HUP` keyin TLS handshake'ga yangi cert kelmasligi) | Test'da 200ms o'rniga 500ms kut; `Reloader.ReloadOnce` to'g'ridan-to'g'ri chaqirish (signal bypass) |
| R10 | `proxy.Handler` getter signature M4 test'larida ko'p o'zgarishni talab qiladi                            | Yangi closure helper test'larda mavjud — kompilatsiya tuzatishi yetarli                       |
| R11 | Coverage target (≥80% metrics/runtime, ≥75% reload, ≥80% proxy) 5%'dan ko'p past                         | Qaysi joy test'siz ekanligini xabar qil                                                       |
| R12 | Plan'da yozilmagan fayl yoki config maydon kerak bo'lsa                                                  | To'xtat, plan update so'ra                                                                    |
| R13 | `slog.LevelVar` log_test.go'dagi mavjud assertion'larni buzadi                                           | Test'larni yangilash T3 scope'ida; lint clean'gacha                                            |
| R14 | Reload paytida atomic revision swap orasida proxy handler eski balancer'dan o'qisa, eski pool'dagi o'lik backend tanlanadi | Acceptable — eski revision'da in-flight; keyingi so'rov yangi getter'dan oladi                |
| R15 | Hetzner mashina ijaraga olishga vaqt yo'q                                                                | macOS lokal natijalarni hujjatlashtirish kifoya; methodology'da aniq mashina yozilsin           |

**Executor o'zicha qaror qabul qilmaydi.** Noaniqlik — to'xtash sababi.

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — loyiha konteksti
- [`docs/DESIGN.md §4.7–4.8`](../../DESIGN.md) — Reload va Telemetry
- [`docs/MVP-ROADMAP.md §4 M5`](../../MVP-ROADMAP.md), §5.7–5.9 — acceptance
- [`m4-health-tls-shutdown.md`](m4-health-tls-shutdown.md) — health, TLS, shutdown asoslari
- Prometheus client_golang — https://pkg.go.dev/github.com/prometheus/client_golang/prometheus
- `promhttp.HandlerFor` — https://pkg.go.dev/github.com/prometheus/client_golang/prometheus/promhttp#HandlerFor
- Go `slog.LevelVar` — https://pkg.go.dev/log/slog#LevelVar
- Go `tls.Config.GetCertificate` — https://pkg.go.dev/crypto/tls#Config.GetCertificate
- `sync/atomic.Pointer` — https://pkg.go.dev/sync/atomic#Pointer
- vegeta — https://github.com/tsenart/vegeta
- M3 baseline — [`docs/benchmarks/m3.md`](../../benchmarks/m3.md)
