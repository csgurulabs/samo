# M2 — Reverse proxy core: Implementation Plan

- **Status:** Approved
- **Sana:** 2026-04-22
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`MVP-ROADMAP.md §4 M2`](../../MVP-ROADMAP.md), [
  `DESIGN.md`](../../DESIGN.md) §4.4–4.5, §5, §6, [`ADR-0002`](../../adr/0002-http-library-choice.md), [
  `ADR-0003`](../../adr/0003-config-format-and-loader.md), [`M1 plan`](m1-foundation.md)

---

## 1. Overview

### 1.1 Maqsad

M2 — Samo'ning haqiqiy reverse proxy qobiliyatiga ega bo'lishi. M1 oxirida binary `/healthz` qaytargan. M2 oxirida:

- YAML config'dan ≥1 ta backend URL o'qiladi
- Round Robin balancer so'rovlarni teng taqsimlaydi
- `httputil.ReverseProxy` orqali backend'ga forward qilinadi
- `/healthz` lokal holda qolaveradi (backend'ga uzatilmaydi)
- Backend mavjud bo'lmasa 503 qaytariladi
- `go test -race ./...` toza; integration test 3 backend bilan teng taqsimlashni tasdiqlaydi

### 1.2 Scope

**In-scope (M2):**

- `internal/backend/` — `Backend` type, `Pool` container, URL/weight parse, `alive` flag
- `internal/balancer/` — `Balancer` interface, `roundrobin` implementation, registry funksiyasi
- `internal/proxy/` — `Handler(balancer, pool, logger)` — HTTP handler
- `internal/config/` — `BackendConfig`, top-level `Backends []BackendConfig`, `Balancer string` maydonlari;
  validation kengaytirish
- `internal/server/` — `New()` signature'iga `http.Handler` qo'shiladi (proxy handler shu yerdan keladi); `/healthz` +
  catch-all routing
- `cmd/samo/main.go` — wiring: config → pool → balancer → proxy handler → server
- Unit test'lar: backend pool, balancer RR (concurrency bilan), proxy handler (`httptest` bilan)
- Integration test: 3 ta `httptest.Server` backend, real binary, curl, distribution tekshiruvi
- `configs/example.yaml` — `backends` va `balancer` bloklari
- README yangilanishi: M2 checkbox va yangi config misoli

**Out-of-scope (M2):**

- Health check (M4) — M2'da `alive` doim `true`, qo'lda flag qo'yilmaydi
- TLS (M4)
- Config hot reload (M5)
- Prometheus metrics endpoint (M5)
- Middleware registry & chain (ADR-0001) — M5'da, birinchi real middleware (logging) qo'shilgan paytda
- Least Conn / Weighted RR / IP Hash (M3)
- Retry / timeout policy'lar (timeout'lar faqat backend `Transport` darajasida default qiymatda)
- Active connection counter (M3'da LeastConn qo'shilganda)
- Request ID generation (M5 bilan birga)
- SNI / mTLS / HTTP/2
- Admin port ajratish

### 1.3 Acceptance (MVP-ROADMAP §4 M2'dan)

Milestone tayyor deb sanaladi, agar **barchasi** bajarilsa:

1. `make build` muvaffaqiyatli `./bin/samo` yaratadi
2. 3 ta backend e'lon qilingan config bilan `./bin/samo -config <file>` xatosiz ishga tushadi
3. 3000 ta `curl` (yoki ekvivalent) har backend'ga **~1000 ± 5%** so'rov yuboradi (round robin teng taqsimlash)
4. `/healthz` lokal — status 200, body `{"status":"ok"}`, backend'ga forward qilinmaydi (backend access log'ida yo'q)
5. Config'da `backends: []` (bo'sh) bo'lsa, startup xatosi (non-zero exit)
6. Barcha backend'lar erishib bo'lmaydigan bo'lsa, mijoz 503 + `Retry-After: 5` oladi
7. `make ci` lokal pass (lint + unit + race + integration + build)
8. GitHub Actions CI main branch'ga push'dan keyin yashil

### 1.4 Frozen clarifications (2026-04-22)

- **Transport strategiyasi:** har `Backend` o'zining `*http.Transport` va `*httputil.ReverseProxy` instance'iga ega.
  DESIGN.md §4.5 tanlovi; open question §12.5 shu bilan hal qilindi (MVP uchun).
- **Balancer registry:** M2'da `switch`-based factory (`balancer.New(name, pool)`) — faqat `"roundrobin"` qabul
  qiladi. Post-MVP'da plugin registry kerak bo'lsa alohida ADR ochiladi.
- **Default balancer:** agar config'da `balancer` maydoni bo'sh bo'lsa, `"roundrobin"` qo'llaniladi.
- **Backend identifikatsiyasi:** log'da va test'larda backend "kalit"i — URL string (masalan
  `http://127.0.0.1:10001`). Alohida `name` maydoni M2'da qo'shilmaydi (post-MVP).
- **Routing:** bitta global "default" pool — barcha yo'llar (except `/healthz`) shu pool'ga. Host/path-based routing
  post-MVP.
- **`alive` holati:** M2'da default `true`, hech qachon false bo'lmaydi (health check M4'da). `Balancer.Next` barcha
  backend'lar `alive == false` bo'lsa `ErrNoAliveBackends` qaytaradi — proxy handler 503 javob beradi. Shu holatni
  test qilish uchun `Backend.SetAlive(false)` exported helper bo'ladi.
- **Retry:** **yo'q**. Backend xato qaytarsa yoki yetilmasa, shu javob mijozga uzatiladi (5xx stream), `ReverseProxy`
  `ErrorHandler` 502 beradi. Retry logic M4+.
- **Timeout'lar (Transport):**
  - `DialContext` timeout: `5s`
  - `TLSHandshakeTimeout`: `5s`
  - `IdleConnTimeout`: `90s`
  - `ExpectContinueTimeout`: `1s`
  - `MaxIdleConns`: `1024`
  - `MaxIdleConnsPerHost`: `256`
  - `ResponseHeaderTimeout`: **belgilanmaydi (0)** — post-MVP
  - `ForceAttemptHTTP2`: `false` (M2 faqat HTTP/1.1)
- **Proxy error response:** `ReverseProxy.ErrorHandler` — status `502 Bad Gateway`, body `bad gateway\n`, log'da
  `err` + backend URL.
- **No-backend response:** status `503 Service Unavailable`, header `Retry-After: 5`, body `no backends available\n`.
- **X-Forwarded-\*:** `httputil.ReverseProxy.Rewrite` (Go 1.20+) ishlatiladi. `SetXForwarded()` yordamchi. Spoofing
  himoyasi (trusted proxy list) post-MVP.
- **Context cancel:** `r.Context()` proxy ichida qayta ishlatiladi — mijoz disconnect qilsa backend so'rov ham
  bekor bo'ladi (Go default).
- **Delivery modeli:** bitta branch `m2-reverse-proxy-core`, bitta merge. Har task alohida commit (M1 bilan bir xil).

---

## 2. Prerequisites

Executor boshlashdan oldin tekshiradi:

| Prerequisite             | Tekshirish                               | Kutilgan                                             |
|--------------------------|------------------------------------------|------------------------------------------------------|
| M1 milestone bajarilgan  | `git log --oneline main -- cmd internal` | M1 commit'lari ko'rinadi; `./bin/samo -version` OK   |
| Go toolchain             | `go version`                             | `go1.23.x`                                           |
| Git                      | `git --version`                          | 2.30+                                                |
| Make                     | `make --version`                         | GNU Make 3.8+                                        |
| `golangci-lint`          | `golangci-lint --version`                | `v1.62.0`                                            |
| `make ci` (main)         | `git checkout main && make ci`           | pass                                                 |
| Working directory        | `pwd`                                    | `/Users/xbakhromjon/dev/techguru/samo`               |
| Branch                   | `git status`                             | clean; yangi branch `m2-reverse-proxy-core` yaratish |

**Oldindan qabul qilingan qarorlar (pinned):**

| Element                         | Qiymat                                   | Manba                   |
|---------------------------------|------------------------------------------|-------------------------|
| Backend transport               | har backend alohida `*http.Transport`    | Bu plan §1.4, DESIGN §4.5 |
| Default balancer nomi           | `roundrobin`                             | Bu plan §1.4            |
| Balancer factory                | `balancer.New(name string, p *Pool)`     | Bu plan §1.4            |
| Proxy no-backend status         | `503`, `Retry-After: 5`                  | Bu plan §1.4            |
| Proxy upstream error status     | `502`                                    | Bu plan §1.4            |
| Retry                           | **yo'q** (M4+)                           | Bu plan §1.4            |
| Health check                    | **yo'q** (M4)                            | Bu plan §1.4            |
| Active conn counter             | **yo'q** (M3)                            | Bu plan §1.4            |
| Dial/TLS handshake timeout      | `5s`                                     | Bu plan §1.4            |
| Idle conn timeout               | `90s`                                    | Bu plan §1.4            |
| Max idle conns (total)          | `1024`                                   | Bu plan §1.4            |
| Max idle conns per host         | `256`                                    | Bu plan §1.4            |
| Healthz path (self-check)       | `/healthz` (M1 bilan bir xil)            | M1 plan                 |
| Example config listen port      | `:8080`                                  | M1                      |
| Integration test backend count  | `3`                                      | MVP-ROADMAP M2          |
| Integration test request count  | `3000` (har backend ~1000)               | Bu plan                 |
| Distribution tolerance          | `±5%` (952–1048 bandagi)                 | Bu plan                 |

**Noaniqlik bo'lsa** — executor **to'xtaydi** va foydalanuvchi bilan kelishadi (§7 Escalation).

---

## 3. Task breakdown

Task'lar **tartibda** bajariladi. `Dependencies` maydonidagi task ID'lar oldin bajarilgan bo'lishi shart.

### T1 — Config schema kengaytirish

**Goal:** `BackendConfig`, top-level `Backends []BackendConfig`, va `Balancer string` maydonlarini qo'shish;
validation'da URL va mavjudlik tekshiruvi.

**Dependencies:** yo'q (M1'ning `internal/config/`'i ustiga ishlaydi).

**Steps:**

1. `internal/config/config.go`'ni o'zgartirish:
    - `Config` struct'ga quyidagi maydonlar qo'shiladi (YAML kalitlari aniq):
      ```go
      type Config struct {
          Server    ServerConfig    `koanf:"server"`
          Telemetry TelemetryConfig `koanf:"telemetry"`
          Balancer  string          `koanf:"balancer"`   // YANGI
          Backends  []BackendConfig `koanf:"backends"`   // YANGI
      }
      ```
    - Yangi `BackendConfig` struct:
      ```go
      type BackendConfig struct {
          URL    string `koanf:"url"`
          Weight int    `koanf:"weight"`
      }
      ```
    - `Defaults()` funksiyasida:
      - `Balancer: "roundrobin"`
      - `Backends: nil` (validation majburiy bo'lishini ushlasin)
      - `BackendConfig` default weight = `1` — defaults *global* yo'q, **per-entry default** loader'da
        (§T1.step3) qo'yiladi

2. `internal/config/validate.go`'ni kengaytirish. Mavjud `Validate()`'ga qo'shiladigan tekshiruvlar (
   `errors.Join` bilan):
    - `len(c.Backends) > 0` — aks holda `errors.New("backends: at least one required")`
    - `c.Balancer != ""` — agar bo'sh bo'lsa (loader defaulti bajarmaganda) error. Loader to'g'ri ishlasa
      bu holat yuz bermaydi, lekin validation darajasida majburiy.
    - `c.Balancer` quyidagilardan biri: `{"roundrobin"}` — M2'da faqat shu. Boshqa qiymat →
      `fmt.Errorf("balancer: unsupported %q (allowed: roundrobin)", c.Balancer)`
    - Har `BackendConfig` (index `i`) uchun:
      - `b.URL != ""` — aks holda `fmt.Errorf("backends[%d].url: required", i)`
      - `u, err := url.Parse(b.URL)` — xato → `fmt.Errorf("backends[%d].url: %w", i, err)`
      - `u.Scheme` ∈ `{"http", "https"}` — aks holda
        `fmt.Errorf("backends[%d].url: scheme must be http or https (got %q)", i, u.Scheme)`
      - `u.Host != ""` — aks holda `fmt.Errorf("backends[%d].url: host required", i)`
      - `b.Weight >= 1` va `b.Weight <= 1000` — aks holda
        `fmt.Errorf("backends[%d].weight: must be in [1, 1000] (got %d)", i, b.Weight)`
    - Duplicate URL tekshiruvi: ikki backend bir xil URL'ga ega bo'lmasin (map bilan). Aks holda
      `fmt.Errorf("backends: duplicate url %q at indexes %d and %d", url, i, j)`

3. `internal/config/loader.go`'ni yangilash — **BackendConfig per-entry weight defaulti**:
    - `Unmarshal`'dan keyin, `Validate`'dan oldin:
      ```go
      for i := range cfg.Backends {
          if cfg.Backends[i].Weight == 0 {
              cfg.Backends[i].Weight = 1
          }
      }
      ```
    - Sabab: weight config'da yozilmasa (koanf default qo'llamaydi per-entry) 1 bo'lsin.

4. `internal/config/config_test.go`'ga test'lar qo'shish (mavjud test'lar buzilmaydi):
    - `TestDefaults_BalancerRoundRobin` — `Defaults().Balancer == "roundrobin"`
    - `TestLoader_Load_WithBackends` — `testdata/with_backends.yaml`, 2 ta backend
    - `TestLoader_BackendWeightDefaultsToOne` — YAML'da `weight` yo'q, load'dan keyin `Weight == 1`
    - `TestValidate_NoBackends` — `Backends: nil` → error contains `"at least one"`
    - `TestValidate_InvalidBackendURL` — URL `"://bad"` → error
    - `TestValidate_BackendURLWithoutScheme` — `"localhost:8080"` → error (scheme yo'q)
    - `TestValidate_UnsupportedBalancer` — `Balancer: "leastconn"` → error contains `"unsupported"`
    - `TestValidate_DuplicateBackendURL` — ikki bir xil URL → error
    - `TestValidate_BackendWeightTooLarge` — `weight: 5000` → error
    - Har test table-driven yoki atomic — M1 stilida.

5. `internal/config/testdata/with_backends.yaml` yaratish:
   ```yaml
   server:
     listen: ":8080"
   telemetry:
     log:
       level: info
       format: json
   balancer: roundrobin
   backends:
     - url: "http://127.0.0.1:10001"
       weight: 1
     - url: "http://127.0.0.1:10002"
   ```

**Files:**

- O'zgartiriladi: `internal/config/config.go`, `internal/config/validate.go`, `internal/config/loader.go`,
  `internal/config/config_test.go`
- Yaratiladi: `internal/config/testdata/with_backends.yaml`

**Acceptance:**

- `go build ./internal/config/...` xatosiz
- `go test ./internal/config/... -race -cover` pass, coverage ≥ 75%
- `TestValidate_*` test'lar yuqoridagi barcha negative case'larni qamrab oladi

**Escalation trigger:** agar `koanf` per-entry default qo'llashning boshqa idiomatic yo'li aniqlansa va bu §T1.step3'
dagi post-`Unmarshal` loop'ni olib tashlashni talab qilsa — to'xtat, planda yangilash so'ra.

---

### T2 — Backend type va Pool

**Goal:** `internal/backend/` — thread-safe `Backend` struct, `Pool` konteyner va konstruktor.

**Dependencies:** T1.

**Steps:**

1. Fayl `internal/backend/backend.go` yaratish:

   ```go
   package backend

   import (
       "net/http"
       "net/http/httputil"
       "net/url"
       "sync/atomic"
       "time"
   )

   // Backend represents a single upstream target.
   type Backend struct {
       url    *url.URL
       weight int
       alive  atomic.Bool
       proxy  *httputil.ReverseProxy
   }

   // NewBackend builds a Backend from a parsed URL and weight.
   // The caller guarantees u is non-nil and weight >= 1.
   func NewBackend(u *url.URL, weight int, errorHandler func(http.ResponseWriter, *http.Request, error)) *Backend {
       transport := &http.Transport{
           DialContext: (&net.Dialer{
               Timeout:   5 * time.Second,
               KeepAlive: 30 * time.Second,
           }).DialContext,
           TLSHandshakeTimeout:   5 * time.Second,
           IdleConnTimeout:       90 * time.Second,
           ExpectContinueTimeout: 1 * time.Second,
           MaxIdleConns:          1024,
           MaxIdleConnsPerHost:   256,
           ForceAttemptHTTP2:     false,
       }
       rp := &httputil.ReverseProxy{
           Rewrite: func(r *httputil.ProxyRequest) {
               r.SetURL(u)
               r.SetXForwarded()
           },
           Transport:    transport,
           ErrorHandler: errorHandler,
       }
       b := &Backend{url: u, weight: weight, proxy: rp}
       b.alive.Store(true)
       return b
   }

   // URL returns the backend's target URL (read-only, do not mutate).
   func (b *Backend) URL() *url.URL { return b.url }

   // Weight returns the configured weight.
   func (b *Backend) Weight() int { return b.weight }

   // Alive reports whether the backend is currently considered alive.
   func (b *Backend) Alive() bool { return b.alive.Load() }

   // SetAlive sets the alive flag. Exported so health checkers (M4) and tests can flip it.
   func (b *Backend) SetAlive(v bool) { b.alive.Store(v) }

   // ServeHTTP forwards the request to this backend via the internal ReverseProxy.
   func (b *Backend) ServeHTTP(w http.ResponseWriter, r *http.Request) { b.proxy.ServeHTTP(w, r) }
   ```

   **Import ro'yxati:** `net`, `net/http`, `net/http/httputil`, `net/url`, `sync/atomic`, `time`.

2. Fayl `internal/backend/pool.go` yaratish:

   ```go
   package backend

   import (
       "errors"
       "net/http"
       "net/url"
       "sync"

       "github.com/techgurulabs/samo/internal/config"
   )

   // ErrEmptyPool is returned by NewPool if no backends are provided.
   var ErrEmptyPool = errors.New("backend: pool must contain at least one backend")

   // Pool holds an immutable-for-M2 slice of backends.
   // The RWMutex is included now so that M5 hot reload can swap the slice atomically.
   type Pool struct {
       mu       sync.RWMutex
       backends []*Backend
   }

   // NewPool builds a Pool from BackendConfig entries. It parses URLs and wires
   // ReverseProxy instances via NewBackend. errorHandler is passed through unchanged.
   func NewPool(cfgs []config.BackendConfig, errorHandler func(http.ResponseWriter, *http.Request, error)) (*Pool, error) {
       if len(cfgs) == 0 {
           return nil, ErrEmptyPool
       }
       backends := make([]*Backend, 0, len(cfgs))
       for i, c := range cfgs {
           u, err := url.Parse(c.URL)
           if err != nil {
               return nil, fmt.Errorf("backend[%d]: parse url: %w", i, err)
           }
           backends = append(backends, NewBackend(u, c.Weight, errorHandler))
       }
       return &Pool{backends: backends}, nil
   }

   // Snapshot returns the current backend slice. The caller must not mutate it.
   // The returned slice shares storage with the pool — RLock is held only for the copy.
   func (p *Pool) Snapshot() []*Backend {
       p.mu.RLock()
       defer p.mu.RUnlock()
       out := make([]*Backend, len(p.backends))
       copy(out, p.backends)
       return out
   }

   // Len returns the number of backends.
   func (p *Pool) Len() int {
       p.mu.RLock()
       defer p.mu.RUnlock()
       return len(p.backends)
   }
   ```

   **Import qo'shish:** `fmt` (error wrap uchun).

3. Fayl `internal/backend/backend_test.go` yaratish. Test'lar:
    - `TestNewBackend_AliveByDefault` — yangi backend `.Alive() == true`
    - `TestSetAlive_RaceFree` — `-race` ostida 100 goroutine `SetAlive(true/false)` chaqiradi, panic yo'q
    - `TestBackend_ServeHTTP_Forwards` — `httptest.NewServer`'ga forward qiladi, response status body tekshiriladi

4. Fayl `internal/backend/pool_test.go` yaratish. Test'lar:
    - `TestNewPool_Empty` — `nil` yoki `[]` → `ErrEmptyPool`
    - `TestNewPool_InvalidURL` — URL `"://bad"` → error
    - `TestNewPool_TwoBackends_Snapshot` — 2 config → `Snapshot()` len 2, URL'lar tartibda
    - `TestPool_Snapshot_Isolated` — snapshot'ni o'zgartirish pool'ga ta'sir qilmaydi (copy semantics)
    - `TestPool_Len` — config'dagi miqdor bilan mos

**Files:**

- Yaratiladi: `internal/backend/backend.go`, `internal/backend/pool.go`, `internal/backend/backend_test.go`,
  `internal/backend/pool_test.go`

**Acceptance:**

- `go test ./internal/backend/... -race -cover` pass, coverage ≥ 80%
- `go vet ./internal/backend/...` toza
- `golangci-lint run ./internal/backend/...` 0 issue

**Escalation trigger:** agar koanf yoki Go 1.23 `httputil.ProxyRequest.Rewrite` API kodni kompilatsiya qilmasa — to'xtat.

---

### T3 — Balancer interface va Round Robin

**Goal:** `internal/balancer/` — `Balancer` interface, `roundrobin` implementatsiyasi, factory `New(name, pool)`.

**Dependencies:** T2.

**Steps:**

1. Fayl `internal/balancer/balancer.go` yaratish:

   ```go
   package balancer

   import (
       "errors"
       "fmt"
       "net/http"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // ErrNoAliveBackends is returned by Balancer.Next when no backend in the pool is alive.
   var ErrNoAliveBackends = errors.New("balancer: no alive backends")

   // Balancer selects a backend for a given request.
   // Implementations must be safe for concurrent use by multiple goroutines.
   type Balancer interface {
       Next(r *http.Request) (*backend.Backend, error)
       Name() string
   }

   // New constructs a Balancer by name. Supported names (M2): "roundrobin".
   func New(name string, pool *backend.Pool) (Balancer, error) {
       switch name {
       case "roundrobin":
           return NewRoundRobin(pool), nil
       default:
           return nil, fmt.Errorf("balancer: unsupported %q", name)
       }
   }
   ```

2. Fayl `internal/balancer/roundrobin.go` yaratish:

   ```go
   package balancer

   import (
       "net/http"
       "sync/atomic"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // RoundRobin picks the next alive backend using an atomic counter.
   // If alive backends are sparse it probes up to len(backends) slots before giving up.
   type RoundRobin struct {
       pool    *backend.Pool
       counter atomic.Uint64
   }

   // NewRoundRobin constructs a RoundRobin balancer.
   func NewRoundRobin(pool *backend.Pool) *RoundRobin {
       return &RoundRobin{pool: pool}
   }

   // Name implements Balancer.
   func (rr *RoundRobin) Name() string { return "roundrobin" }

   // Next implements Balancer. It advances the counter and scans forward at most
   // len(backends) times to find an alive backend.
   func (rr *RoundRobin) Next(_ *http.Request) (*backend.Backend, error) {
       snap := rr.pool.Snapshot()
       n := len(snap)
       if n == 0 {
           return nil, ErrNoAliveBackends
       }
       start := rr.counter.Add(1) - 1
       for i := uint64(0); i < uint64(n); i++ {
           b := snap[int((start+i)%uint64(n))]
           if b.Alive() {
               return b, nil
           }
       }
       return nil, ErrNoAliveBackends
   }
   ```

3. Fayl `internal/balancer/balancer_test.go` yaratish. Test'lar:
    - `TestNew_UnknownName` — `New("leastconn", p)` → error contains `"unsupported"`
    - `TestNew_RoundRobin` — `New("roundrobin", p)` → non-nil, `.Name() == "roundrobin"`

4. Fayl `internal/balancer/roundrobin_test.go` yaratish. Test'lar (har biri `-race` ostida pass):
    - `TestRoundRobin_EmptyPool` — pool bo'sh bo'lsa (mock; lekin `NewPool` empty'ni rad etadi, shuning uchun
      internal "testPool" qurish kerak) — nol-backend snapshot → `ErrNoAliveBackends`.
      **Eslatma:** amaliy yo'l — `backend.NewPool` bilan 1 backend yaratib, `SetAlive(false)` chaqirish.
    - `TestRoundRobin_AllDead` — 3 backend, hammasiga `SetAlive(false)` → `ErrNoAliveBackends`
    - `TestRoundRobin_Distribution` — 3 backend, 3000 `Next()` chaqiruv serial, har backend ~1000 (tolerance ±5%
      — count ∈ [950, 1050])
    - `TestRoundRobin_SkipsDead` — 3 backend, middle'ini `SetAlive(false)`, 2000 `Next()` — faqat live
      ikkitasi tanlanadi, har biri ~1000
    - `TestRoundRobin_Concurrent` — 10 goroutine × 10000 `Next()` (total 100k), har backend ≈ 33333,
      tolerance ±2% — `-race` clean
    - `TestRoundRobin_SingleBackend` — 1 backend, 100 chaqiruv — barchasi shu backend

**Files:**

- Yaratiladi: `internal/balancer/balancer.go`, `internal/balancer/roundrobin.go`,
  `internal/balancer/balancer_test.go`, `internal/balancer/roundrobin_test.go`

**Acceptance:**

- `go test ./internal/balancer/... -race -cover` pass, coverage ≥ 85%
- `go vet` va `golangci-lint` toza
- `TestRoundRobin_Concurrent` `-race` bilan pass qiladi

**Escalation trigger:** agar distribution tolerance ±5% (serial) yoki ±2% (concurrent) barqaror muvaffaqiyatsiz
bo'lsa — to'xtat, counter semantikasini qayta ko'rib chiqishni so'ra.

---

### T4 — Proxy handler

**Goal:** `internal/proxy/` — `http.Handler` ishlab chiqaradigan konstruktor. No-backend va upstream error
holatlarini hal qiladi, log yozadi.

**Dependencies:** T2, T3.

**Steps:**

1. Fayl `internal/proxy/proxy.go` yaratish:

   ```go
   package proxy

   import (
       "errors"
       "log/slog"
       "net/http"

       "github.com/techgurulabs/samo/internal/balancer"
   )

   // Handler builds an http.Handler that balances requests across the pool.
   // logger is used for warn/error log lines; must be non-nil.
   func Handler(b balancer.Balancer, logger *slog.Logger) http.Handler {
       return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
           be, err := b.Next(r)
           if err != nil {
               if errors.Is(err, balancer.ErrNoAliveBackends) {
                   logger.Warn("no alive backends",
                       "method", r.Method,
                       "path", r.URL.Path,
                       "remote", r.RemoteAddr,
                   )
                   w.Header().Set("Retry-After", "5")
                   http.Error(w, "no backends available", http.StatusServiceUnavailable)
                   return
               }
               logger.Error("balancer error",
                   "err", err,
                   "method", r.Method,
                   "path", r.URL.Path,
               )
               http.Error(w, "internal balancer error", http.StatusInternalServerError)
               return
           }
           be.ServeHTTP(w, r)
       })
   }

   // UpstreamErrorHandler returns a ReverseProxy error handler that logs and replies 502.
   // It is wired into each Backend at construction time (see backend.NewBackend).
   func UpstreamErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
       return func(w http.ResponseWriter, r *http.Request, err error) {
           logger.Error("upstream error",
               "err", err,
               "method", r.Method,
               "path", r.URL.Path,
               "remote", r.RemoteAddr,
           )
           http.Error(w, "bad gateway", http.StatusBadGateway)
       }
   }
   ```

2. Fayl `internal/proxy/proxy_test.go` yaratish. Test'lar (`httptest` bilan):
    - `TestHandler_ForwardsToBackend` — 1 ta `httptest.Server`, 200 qaytaradi; handler orqali so'rov yuborilsa,
      response body mos
    - `TestHandler_DistributesAcrossBackends` — 3 `httptest.Server`, har biri o'z ID'sini body'ga yozadi;
      handler'ga 300 so'rov, har backend ~100 (tolerance ±10%)
    - `TestHandler_NoAliveBackends` — pool'ning barcha backend'lariga `SetAlive(false)`; status 503,
      `Retry-After: 5` header, body contains `"no backends available"`
    - `TestHandler_ReturnsToClient5xxFromBackend` — backend 500 qaytaradi; handler 500 uzatadi
      (ErrorHandler chaqirilmaydi, chunki `http.StatusInternalServerError` — `ReverseProxy` uchun xato emas)
    - `TestHandler_BackendUnreachable_ReturnsBadGateway` — backend URL `http://127.0.0.1:1` (yopiq);
      handler 502, log'da `"upstream error"`
    - `TestUpstreamErrorHandler_WritesBadGateway` — to'g'ridan-to'g'ri chaqiriladi, `httptest.NewRecorder`
      bilan tekshiriladi

   **Logger test'larda:** `slog.New(slog.NewTextHandler(io.Discard, nil))` yoki `bytes.Buffer` (agar log
   tarkibini tasdiqlash kerak bo'lsa).

**Files:**

- Yaratiladi: `internal/proxy/proxy.go`, `internal/proxy/proxy_test.go`

**Acceptance:**

- `go test ./internal/proxy/... -race -cover` pass, coverage ≥ 80%
- `go vet` va `golangci-lint` toza

---

### T5 — Server integratsiyasi

**Goal:** `internal/server/server.go`'ni proxy handler qabul qiladigan qilib yangilash. `/healthz` lokal qoladi;
hamma boshqa yo'l proxy handler'ga o'tadi.

**Dependencies:** T4.

**Steps:**

1. `internal/server/server.go`'ning `New` signature'ini o'zgartirish:

   ```go
   // New creates a new HTTP server. proxyHandler handles all paths except /healthz.
   func New(cfg config.ServerConfig, logger *slog.Logger, proxyHandler http.Handler) *Server {
       mux := http.NewServeMux()
       mux.Handle("/healthz", HealthHandler())
       mux.Handle("/", proxyHandler)
       // ... qolgan kod M1 bilan bir xil
   }
   ```

    - `mux.Handle("/", proxyHandler)` — Go's `ServeMux` rule'lariga ko'ra `/healthz` eksakt match g'olib bo'ladi,
      qolgan hammasi proxy'ga o'tadi.

2. `internal/server/server_test.go`'ni yangilash:
    - Mavjud `TestHealthHandler_*` test'lari — o'zgarmaydi.
    - Mavjud `TestServer_Run_ShutdownOnContextCancel` va `TestServer_Run_PortAlreadyInUse` —
      `New`'ga uchinchi argument sifatida `nopHandler` uzatiladi:
      ```go
      var nopHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
          http.Error(w, "nop", http.StatusNotImplemented)
      })
      ```
    - Yangi test: `TestServer_RoutesHealthzLocally_NotToProxy`:
        - proxyHandler — counter tutadigan handler (invoked counter)
        - `New(cfg, logger, proxyHandler)` yaratiladi; server ishga tushiriladi (yoki `httptest.NewRecorder`
          bilan `srv.srv.Handler.ServeHTTP` chaqiriladi — exported emas, shuning uchun `httptest.NewServer` orqali
          full start'da test)
        - `GET /healthz` — counter 0, status 200, body `{"status":"ok"}`
        - `GET /anything/else` — counter 1
        - `POST /healthz` — counter 0, status 405

**Files:**

- O'zgartiriladi: `internal/server/server.go`, `internal/server/server_test.go`

**Acceptance:**

- `go test ./internal/server/... -race -cover` pass, coverage ≥ 75%
- Mavjud test'lar ham (yangi signature bilan) pass
- `go vet ./...` va lint toza

**Escalation trigger:** agar `ServeMux` `/healthz` vs `/` priority'si kutilmagan holda ishlasa
(yangi Go version quirk), to'xtat.

---

### T6 — Main binary wiring

**Goal:** `cmd/samo/main.go`'da pool → balancer → proxy handler → server zanjirini tuzish.

**Dependencies:** T1, T2, T3, T4, T5.

**Steps:**

1. `cmd/samo/main.go`'ni yangilash. Import'larga qo'shish:

   ```go
   "github.com/techgurulabs/samo/internal/backend"
   "github.com/techgurulabs/samo/internal/balancer"
   "github.com/techgurulabs/samo/internal/proxy"
   ```

2. `main()` ichida, `logger` yaratilgandan keyin (server.New chaqirilgunicha):

   ```go
   upstreamErrH := proxy.UpstreamErrorHandler(logger)
   pool, err := backend.NewPool(cfg.Backends, upstreamErrH)
   if err != nil {
       logger.Error("pool init failed", "err", err)
       os.Exit(1)
   }
   bal, err := balancer.New(cfg.Balancer, pool)
   if err != nil {
       logger.Error("balancer init failed", "err", err)
       os.Exit(1)
   }
   logger.Info("pool and balancer ready",
       "backends", len(cfg.Backends),
       "balancer", bal.Name(),
   )
   proxyHandler := proxy.Handler(bal, logger)

   srv := server.New(cfg.Server, logger, proxyHandler)
   ```

3. Qolgan qism M1 bilan bir xil.

**Files:**

- O'zgartiriladi: `cmd/samo/main.go`

**Acceptance:**

- `go build -o bin/samo ./cmd/samo` muvaffaqiyatli
- Import cycle yo'q (`go vet ./...` pass)
- `./bin/samo -version` "dev" chiqaradi (M1 smoke saqlangan)

---

### T7 — Example config yangilash

**Goal:** `configs/example.yaml`'ga ikkita placeholder backend va balancer bloki qo'shish; qolgan qismi M1 bilan
bir xil qoladi.

**Dependencies:** T1.

**Steps:**

1. `configs/example.yaml`'ni **to'liq** quyidagi mazmun bilan almashtirish:

   ```yaml
   # Samo — example configuration (M2)
   # Default qiymatlar bu yerda ko'rsatilgan. Env overlay namunasi:
   # SAMO_SERVER__LISTEN=:9090 ./bin/samo -config configs/example.yaml

   server:
     listen: ":8080"
     read_header_timeout: 5s
     read_timeout: 30s
     write_timeout: 30s
     idle_timeout: 120s
     max_header_bytes: 1048576
     shutdown_timeout: 30s

   # Balancing algoritmi. M2'da qo'llab-quvvatlanadi: roundrobin
   balancer: roundrobin

   # Upstream backend'lar ro'yxati. Har biri URL + optional weight (default: 1).
   # Demo uchun mahalliy echo server'lar. O'z muhitingizga moslang.
   backends:
     - url: "http://127.0.0.1:10001"
       weight: 1
     - url: "http://127.0.0.1:10002"
       weight: 1

   telemetry:
     log:
       level: info
       format: json
   ```

**Files:**

- O'zgartiriladi: `configs/example.yaml`

**Acceptance:**

- `./bin/samo -config configs/example.yaml` ishga tushadi (backend'lar yetilmasa ham — M2'da health check yo'q,
  shuning uchun startup fail bo'lmaydi; birinchi so'rov 502 oladi, lekin bu kutilgan)
- `curl http://127.0.0.1:8080/healthz` → 200 `{"status":"ok"}`

---

### T8 — Integration test: 3 backend distribution

**Goal:** Real binary + 3 `httptest.Server` backend bilan round robin distribution end-to-end tasdiqlansin.

**Dependencies:** T6, T7.

**Steps:**

1. Fayl `test/integration/proxy_test.go` yaratish. Birinchi qator `//go:build integration`, keyin bo'sh qator.
   Package `integration_test`. Mazmun:

   ```go
   //go:build integration

   package integration_test

   import (
       "context"
       "fmt"
       "io"
       "net"
       "net/http"
       "net/http/httptest"
       "os"
       "os/exec"
       "path/filepath"
       "sync/atomic"
       "syscall"
       "testing"
       "time"
   )

   func TestProxy_RoundRobin_ThreeBackends(t *testing.T) {
       // 1. Start 3 backends, each counts requests into a shared array.
       var counts [3]atomic.Int64
       backends := make([]*httptest.Server, 3)
       for i := 0; i < 3; i++ {
           i := i
           backends[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
               counts[i].Add(1)
               fmt.Fprintf(w, "backend-%d", i)
           }))
           t.Cleanup(backends[i].Close)
       }

       // 2. Pick free port for samo.
       lst, err := net.Listen("tcp", "127.0.0.1:0")
       if err != nil { t.Fatal(err) }
       addr := lst.Addr().String()
       lst.Close()

       // 3. Build binary into t.TempDir() so repo bin/ is untouched.
       tmp := t.TempDir()
       binPath := filepath.Join(tmp, "samo")
       buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/samo")
       buildCmd.Dir = repoRoot(t)
       if out, err := buildCmd.CombinedOutput(); err != nil {
           t.Fatalf("build failed: %v\n%s", err, out)
       }

       // 4. Render config file in tmp.
       cfg := fmt.Sprintf(`
   server:
     listen: "%s"
   balancer: roundrobin
   backends:
     - url: "%s"
     - url: "%s"
     - url: "%s"
   telemetry:
     log:
       level: warn
       format: json
   `, addr, backends[0].URL, backends[1].URL, backends[2].URL)

       cfgPath := filepath.Join(tmp, "samo.yaml")
       if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil { t.Fatal(err) }

       // 5. Launch samo.
       ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
       defer cancel()
       cmd := exec.CommandContext(ctx, binPath, "-config", cfgPath)
       var stderr strings.Builder
       cmd.Stderr = &stderr
       if err := cmd.Start(); err != nil { t.Fatal(err) }
       t.Cleanup(func() {
           _ = cmd.Process.Signal(syscall.SIGTERM)
           _ = cmd.Wait()
       })

       // 6. Wait for readiness.
       url := "http://" + addr + "/healthz"
       ready := false
       for i := 0; i < 30; i++ {
           resp, err := http.Get(url)
           if err == nil && resp.StatusCode == 200 {
               resp.Body.Close()
               ready = true
               break
           }
           time.Sleep(100 * time.Millisecond)
       }
       if !ready {
           t.Fatalf("samo did not become ready\nlogs:\n%s", stderr.String())
       }

       // 7. Fire 3000 requests to a non-healthz path.
       client := &http.Client{Timeout: 2 * time.Second}
       const total = 3000
       for i := 0; i < total; i++ {
           resp, err := client.Get("http://" + addr + "/")
           if err != nil { t.Fatalf("req %d: %v", i, err) }
           body, _ := io.ReadAll(resp.Body)
           resp.Body.Close()
           if resp.StatusCode != 200 {
               t.Fatalf("req %d: status %d body=%s", i, resp.StatusCode, body)
           }
       }

       // 8. Assert distribution. Each backend ~1000 ±5% → [950, 1050].
       for i := 0; i < 3; i++ {
           c := counts[i].Load()
           if c < 950 || c > 1050 {
               t.Errorf("backend %d got %d requests; want within [950, 1050]", i, c)
           }
       }

       // 9. Ensure /healthz did not hit any backend.
       // (If any backend received a /healthz call, it is logged by the handler already — counts
       // include /healthz calls too if they were forwarded. To be precise, we only fired / calls
       // after the /healthz readiness probe, so counts reflect only / requests.)

       t.Logf("counts: %d %d %d", counts[0].Load(), counts[1].Load(), counts[2].Load())
   }

   // repoRoot walks up from the working directory to find go.mod.
   func repoRoot(t *testing.T) string {
       t.Helper()
       dir, err := os.Getwd()
       if err != nil { t.Fatal(err) }
       for {
           if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
               return dir
           }
           parent := filepath.Dir(dir)
           if parent == dir { t.Fatal("go.mod not found") }
           dir = parent
       }
   }
   ```

   **Import'lar:** yuqoridagi ro'yxatga `"strings"` qo'shish.

2. Agar `test/integration/healthz_test.go` (M1) `repoRoot` helper'ni allaqachon e'lon qilgan bo'lsa, bu faylda
   qayta e'lon qilmaslik: `repoRoot` faqat bitta faylda qoladi. Tekshirish: M1 plan'da bu helper yo'q — M1
   integration test binary'ni to'g'ridan-to'g'ri `go build -o bin/samo-test ./cmd/samo` bilan quradi.
   **Kelishilgan yechim:** M1 stilini qo'llaymiz — `buildCmd.Dir` `repoRoot(t)` o'rniga test ichida `".."`
   relative path bilan topiladi. **Aniq yo'l:**

   ```go
   buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/samo")
   buildCmd.Dir = "../.."  // test/integration/ → repo root
   ```

   `repoRoot` helper'i yuqoridagi kod blokidan olib tashlanadi. Qayta yozilgan variant:

   ```go
   buildCmd.Dir = "../.."
   ```

   Import'dan `filepath` kerakli qoladi (tempdir yo'llari uchun).

3. Test tugagach, `t.Cleanup` SIGTERM yuboradi; `cmd.Wait()` exit kutadi. Timeout'dan oshsa
   `cancel()` SIGKILL beradi.

**Files:**

- Yaratiladi: `test/integration/proxy_test.go`

**Acceptance:**

- `make test-integration` lokal'da pass (M1'dagi healthz test ham pass qilaveradi)
- `go test -tags=integration -count=1 ./test/integration/...` pass
- Test barqaror — 3 marta ketma-ket chaqirilsa hech biri flaky emas. Agar flaky bo'lsa §7 R5'ga ko'ra to'xtat.

---

### T9 — README yangilash

**Goal:** Hozirgi holat checkbox'larini va qisqa M2 namunasini yangilash.

**Dependencies:** T1–T8.

**Steps:**

1. `README.md` ichida "Hozirgi holat" bo'limini yangilash:
   ```markdown
   - [x] M1 — Foundation: binary ishga tushadi, `/healthz` endpoint
   - [x] M2 — Reverse proxy core: round robin balancer, backend pool
   - [ ] M3 — Balancer algorithms
   - [ ] M4 — Health + TLS
   - [ ] M5 — Observability + hot reload
   ```

2. "Konfiguratsiya" bo'limidan keyin yangi kichik bo'lim qo'shish:

   ```markdown
   ## Reverse proxy (M2)

   `configs/example.yaml` ichida `backends` ro'yxati va `balancer` maydoni e'lon qilinadi:

       balancer: roundrobin
       backends:
         - url: "http://127.0.0.1:10001"
         - url: "http://127.0.0.1:10002"

   M2'da faqat `roundrobin` algoritmi mavjud. Qo'shimcha algoritmlar M3 doirasida keladi.
   `/healthz` lokal samo tomonidan javob beriladi va backend'ga uzatilmaydi.
   Barcha backend'lar ishlamasa, mijoz `503 Service Unavailable` + `Retry-After: 5` oladi.
   ```

**Files:**

- O'zgartiriladi: `README.md`

**Acceptance:**

- Har komand copy-paste qilinganda ishlaydi
- Checkbox va bo'lim matnlari Markdown'da to'g'ri render bo'ladi

---

## 4. Deliverables checklist

Executor har task tugagach `[x]` qiladi. Milestone tayyor bo'lganda hammasi belgilangan:

- [ ] **T1** Config schema (`Backends`, `Balancer`, validation, testdata)
- [ ] **T2** Backend + Pool (`internal/backend/`, test'lar)
- [ ] **T3** Balancer interface + Round Robin (`internal/balancer/`, test'lar)
- [ ] **T4** Proxy handler (`internal/proxy/`, test'lar)
- [ ] **T5** Server integratsiyasi (`/healthz` lokal, catch-all proxy)
- [ ] **T6** Main binary wiring
- [ ] **T7** `configs/example.yaml` yangilangan
- [ ] **T8** Integration test: 3 backend distribution (`test/integration/proxy_test.go`)
- [ ] **T9** README yangilangan
- [ ] `make ci` lokal pass (lint + unit + race + integration + build)
- [ ] GitHub Actions CI main branch'da yashil (merge'dan keyin)

---

## 5. Verification (end-to-end)

Milestone acceptance'ni tasdiqlash uchun **aynan shu ketma-ketlik**:

```bash
# 0. Clean CI
make clean
make ci

# 1. Start 3 local echo backends (3 terminal yoki alohida bash job)
python3 -c "
import http.server, socketserver, sys
p=int(sys.argv[1])
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.end_headers()
        self.wfile.write(f'backend-{p}\n'.encode())
    def log_message(self,*a): pass
socketserver.TCPServer(('127.0.0.1',p),H).serve_forever()
" 10001 &
B1=$!
python3 -c "..." 10002 &   # yuqoridagini 10002 bilan
B2=$!
python3 -c "..." 10003 &   # yuqoridagini 10003 bilan
B3=$!
trap "kill $B1 $B2 $B3 2>/dev/null" EXIT

# 2. Uchta backend ro'yxatli konfig yoz (tmp)
cat > /tmp/samo-m2.yaml <<'YAML'
server:
  listen: ":8080"
balancer: roundrobin
backends:
  - url: "http://127.0.0.1:10001"
  - url: "http://127.0.0.1:10002"
  - url: "http://127.0.0.1:10003"
telemetry:
  log:
    level: info
    format: json
YAML

# 3. Samo'ni ishga tushir
./bin/samo -config /tmp/samo-m2.yaml &
SAMO=$!
sleep 1

# 4. Healthz
curl -fsS -o /dev/null -w "healthz=%{http_code}\n" http://127.0.0.1:8080/healthz
# kutilgan: healthz=200

# 5. 3000 ta so'rov, har backend ~1000
for i in $(seq 1 3000); do curl -fsS http://127.0.0.1:8080/ >> /tmp/samo-dist.log; done
sort /tmp/samo-dist.log | uniq -c
# kutilgan (taxminan):
#    1000 backend-10001
#    1000 backend-10002
#    1000 backend-10003

# 6. Barcha backend'larni o'chir, 503 bo'lishini tekshir
kill $B1 $B2 $B3
sleep 1
curl -o /dev/null -w "status=%{http_code} retry=%{header_json}\n" http://127.0.0.1:8080/
# kutilgan: status=502 (Transport dial xato → ErrorHandler 502).
# 503 faqat hamma Backend `alive=false` bo'lganda; M2'da alive doim true,
# shuning uchun amaliy holat 502. Bu kutilgan.

# 7. Graceful shutdown
kill -TERM $SAMO
wait $SAMO
echo "exit code: $?"
# kutilgan: 0
```

**Eslatma:** §5 qadami 6 kutilgani 502 — chunki M2'da health check yo'q va `alive` doim `true`. 503 yo'li
`SetAlive(false)` chaqiriladigan test ichida qamrab olingan (T3, T4). M4'da health check qo'shilganda
end-to-end 503 stsenariysi ham tekshiriladi.

Agar barcha step'lar kutilgan natija chiqarsa, **M2 Completed**.

---

## 6. Commit strategiyasi

- Har task bitta commit (Conventional Commits): `feat(backend): T2 pool and Backend type`, ...
- Commit message'lar inglizcha (loyiha standarti)
- Task ID subject'da majburiy
- **Squash yo'q** — tarix saqlanadi
- Bitta branch `m2-reverse-proxy-core`, bitta PR main'ga

Tavsiya qilingan commit ketma-ketligi:

| # | Subject                                                       |
|---|---------------------------------------------------------------|
| 1 | `feat(config): T1 add backends and balancer schema`           |
| 2 | `feat(backend): T2 Backend type and Pool container`           |
| 3 | `feat(balancer): T3 balancer interface and round robin`       |
| 4 | `feat(proxy): T4 reverse proxy handler with error handling`   |
| 5 | `feat(server): T5 wire proxy handler into mux`                |
| 6 | `feat(cmd): T6 wire pool, balancer and proxy in main`         |
| 7 | `chore(configs): T7 example with backends and balancer`       |
| 8 | `test(integration): T8 round robin distribution across 3 backends` |
| 9 | `docs(readme): T9 mark M2 complete and document proxy config` |

---

## 7. Risks & escalation

Executor quyidagi hollarda **to'xtab, foydalanuvchiga murojaat qiladi**:

| #  | Hodisa                                                                                       | Aksiya                                                                               |
|----|----------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------|
| R1 | `httputil.ProxyRequest.Rewrite` Go 1.23'da API mos kelmasa yoki `SetXForwarded` mavjud emas  | To'xtat, API'ni xabar qil, fallback strategiyani so'ra                               |
| R2 | `ServeMux` `/healthz` vs `/` priority kutilmagan tartibda ishlasa                            | To'xtat, `http.ServeMux` pattern precedence'ini xabar qil                            |
| R3 | RR distribution tolerance (±5% serial / ±2% concurrent) barqaror fail bo'lsa                 | Counter semantikasini ortiqcha to'xtat, plan o'zgartirishini so'ra                   |
| R4 | koanf `Unmarshal` per-entry backend weight'ni noto'g'ri mapping qilsa                        | Aniq holatni xabar qil, manual loop alternativini so'ra (allaqachon T1.step3 shuni qamraydi, lekin yangi quirk bo'lsa) |
| R5 | Integration test flaky (3 ketma-ket run'dan ≥1 tasi fail)                                    | Log yig', flaky sababini tushuntir, plan update so'ra                                |
| R6 | `make ci` lokal pass qilsa-da GitHub Actions fail bo'lsa                                     | Log yig', xabar qil, fix strategiyasi so'ra                                          |
| R7 | Plan'da yozilmagan config maydon yoki fayl kerak bo'lsa                                      | To'xtat, plan update so'ra                                                           |
| R8 | Coverage target'lari (T1: 75%, T2: 80%, T3: 85%, T4: 80%) 5%'dan ko'p past bo'lsa            | Qaysi joy test'siz ekanligini xabar qil, task kengaytirish so'ra                     |
| R9 | M1 acceptance regress qilinsa (masalan `TestServer_Run_PortAlreadyInUse` fail)               | To'xtat, regress manba'ini xabar qil                                                 |

**Executor o'zicha qaror qabul qilmaydi.** Noaniqlik — to'xtash sababi.

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — loyiha konteksti, tech tanlovlar
- [`docs/DESIGN.md §4.4–4.5`](../../DESIGN.md) — Balancer va Backend pool arxitekturasi
- [`docs/DESIGN.md §5`](../../DESIGN.md) — Request lifecycle
- [`docs/DESIGN.md §6`](../../DESIGN.md) — Concurrency model
- [`docs/MVP-ROADMAP.md §4 M2`](../../MVP-ROADMAP.md) — M2 deliverables va acceptance
- [`docs/adr/0002-http-library-choice.md`](../../adr/0002-http-library-choice.md) — `net/http` tanlovi
- [`docs/plans/milestones/m1-foundation.md`](m1-foundation.md) — oldingi milestone template va
  integration test stili
- Go `net/http/httputil` — https://pkg.go.dev/net/http/httputil
- `httputil.ProxyRequest.Rewrite` (Go 1.20+) — https://pkg.go.dev/net/http/httputil#ProxyRequest
- Conventional Commits — https://www.conventionalcommits.org/
