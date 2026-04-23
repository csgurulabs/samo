# M4 — Health checks, TLS termination, graceful shutdown: Implementation Plan

- **Status:** Approved
- **Sana:** 2026-04-23
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`MVP-ROADMAP.md §4 M4`](../../MVP-ROADMAP.md),
  [`MVP-ROADMAP.md §5.3–5.6`](../../MVP-ROADMAP.md), [`DESIGN.md §4.6`](../../DESIGN.md),
  [`m3-balancer-algorithms.md`](m3-balancer-algorithms.md)

---

## 1. Overview

### 1.1 Maqsad

M3 oxirida 4 ta balancer ishlaydi, lekin `alive` flag hali hech qanday avtomatik mexanizm bilan o'zgarmaydi
(faqat qo'lda `SetAlive(false)` test'larda). M2'dagi graceful shutdown signal.NotifyContext + Server.Shutdown
orqali minimal ishlaydi, ammo formal integration test'i yo'q va health checker bo'lmasa hech narsani
to'xtatishga hojat yo'q. TLS umuman yo'q.

M4 oxirida:

- **Active health check** — har backend uchun alohida goroutine HTTP GET yuboradi. `unhealthy_threshold`
  ketma-ket fail → `SetAlive(false)`; `healthy_threshold` ketma-ket pass → `SetAlive(true)`.
- **Passive health check** — har backend uchun N-sampleli sliding ring; agar `min_samples` to'lsa va
  error rate `threshold`'dan katta bo'lsa → `SetAlive(false)` + quarantine timer (`ejection_duration`).
  Timer tugagach, ring tozalanib `SetAlive(true)`. Active checker uni yana buzishi mumkin.
- **TLS termination** — `server.tls.{cert_file, key_file}` berilsa, `ListenAndServeTLS` bilan TLS 1.2+
  endpoint. Berilmasa — M1/M2/M3 bilan bir xil plain HTTP.
- **Graceful shutdown** — SIGTERM/SIGINT → yangi conn qabul qilmaydi; aktiv so'rovlarni
  `server.shutdown_timeout` ichida yakunlaydi; health checker goroutine'lari `ctx.Done()`'da to'xtaydi;
  integration test drain kafolatini tekshiradi.
- Har biri uchun unit + integration test; observability `slog` log (M5 metrikasi uchun field'lar tayyor,
  `/metrics` M5'da).

### 1.2 Scope

**In-scope (M4):**

- `internal/config/`: `HealthConfig`, `ActiveHealthConfig`, `PassiveHealthConfig`, `TLSConfig` struct'lari;
  `Defaults()` yangilanadi; `Validate()` yangi maydonlar uchun rule'lar.
- `internal/backend/`: `Backend` struct'ga `passiveTracker *passiveTracker` wire; `Backend.RecordResult(ok bool)`
  metod; `Backend.Quarantine(d time.Duration)` metod (passive ishlatadi). Fayl `internal/backend/passive.go`
  yaratiladi (tracker tipi + ring buffer).
- `internal/proxy/`: handler response status va upstream error'ni passive tracker'ga uzatadi
  (`ModifyResponse` + `ErrorHandler` orqali, yoki response wrapping orqali). Aniq qo'llanish §1.4 Clarifications'da.
- `internal/health/` (yangi paket): `Checker` interface; `ActiveChecker` implementation (per-backend goroutine,
  `context.Context` cancel); `Start(ctx)` / `Wait()` API.
- `internal/server/`: TLS path — cfg'da `TLS.Enabled` bo'lsa, `ListenAndServeTLS` chaqiriladi; `crypto/tls` config
  bilan `MinVersion = TLS12`. Non-TLS yo'l saqlanadi.
- `cmd/samo/main.go`: `health.Checker`'ni yaratadi, `go checker.Start(ctx)` ishga tushiradi, pool/proxy/server
  ketma-ketligiga wire qiladi; SIGTERM'da tartibli to'xtatish.
- `configs/example.yaml`: yangi `health:` va ixtiyoriy `server.tls:` bloklari kommentariya bilan.
- `test/integration/`: `health_test.go`, `tls_test.go`, `shutdown_test.go` — E2E.
- `docs/adr/0004-health-check-design.md` — active+passive algoritm va parametr tanlovlari bo'yicha ADR.
- `README.md`: M4 checkbox, Health/TLS bo'limlari qo'shiladi.
- `deployments/docker/compose.yaml` va `deployments/docker/samo.yaml`: demo stack'da health check yoqilgan holda
  ishlashi uchun `health:` bloki qo'shiladi (TLS demo scope'dan tashqari).

**Out-of-scope (M4):**

- Prometheus `/metrics` endpoint va `samo_backend_up` gauge (M5). M4'da `slog` log'lari — asosiy observability.
- TLS cert hot reload (M5); reload SIGHUP orqali — M5.
- mTLS, SNI-based routing, client cert validation (post-MVP).
- ACME / Let's Encrypt autocert (post-MVP).
- Per-backend health check path override (M4 — faqat global `health.active.path`).
- `X-Forwarded-For` ishonchli trust list (post-MVP).
- Health check uchun maxsus HTTP client tuning (connection pooling, keep-alive pool) — oddiy
  `http.Client{Timeout}` ishlatiladi.
- Grafana dashboard (M5+).
- Config hot reload (M5).
- Circuit breaker, retry (post-MVP).

### 1.3 Acceptance (MVP-ROADMAP §4 M4 + §5.3–5.6'dan)

Milestone tayyor deb sanaladi, agar **barchasi** bajarilsa:

1. `make build` → `./bin/samo` muvaffaqiyatli.
2. Config'da `health.active.enabled: true` bilan 3 backend; 1-backend qo'lda to'xtatiladi;
   `unhealthy_threshold * interval + jitter`'dan keyin `samo` unga trafik yubormaydi (integration
   test bilan tasdiqlanadi). Backend qaytarilsa, `healthy_threshold * interval`'dan keyin trafik
   yana boshlanadi.
3. Config'da `health.passive.enabled: true` bilan 1-backend doim 500 qaytarsa, `min_samples`
   to'lgandan keyin va error rate `threshold`'dan oshgandan keyin quarantine'ga tushadi;
   `ejection_duration`'dan keyin ring tozalanib qayta eligible bo'ladi.
4. Config'da `server.tls.cert_file` va `key_file` berilsa, samo TLS 1.2+ endpoint'da eshitadi;
   `curl --cacert` bilan GET muvaffaqiyatli.
5. `kill -TERM <pid>` — samo yangi connection qabul qilmaydi, shu paytda aktiv in-flight
   so'rov `shutdown_timeout` ichida to'liq yakunlanadi (integration test `/slow?ms=500`
   endpoint bilan); health checker goroutine'lari ham toza to'xtaydi (`go test -race` panic yo'q).
6. `make ci` lokal pass (lint + vet + unit + race + build + integration).
7. GitHub Actions CI `main` branch'da yashil.
8. Yangi paketlar uchun coverage: `internal/health` ≥ 80%, `internal/backend` ≥ 80% (passive tracker
   qo'shilgandan keyin ham), `internal/config` ≥ 80%, `internal/server` ≥ 70%.
9. ADR `docs/adr/0004-health-check-design.md` yozilgan va approved.
10. README va `configs/example.yaml` yangi maydonlarni hujjatlashtiradi; `./bin/samo -config
    configs/example.yaml` yangi default'lar bilan ham ishga tushadi (backend'lar erishilmasa
    ham samo exit qilmaydi — health check passive emas active rejimda bu backend'larni
    quarantine'ga soladi, samo 503 qaytarishda davom etadi; graceful shutdown ishlaydi).

### 1.4 Frozen clarifications (2026-04-23)

Quyidagilar executor uchun **qat'iy majburiy**. Noaniqlik — to'xtash sababi (§7).

#### Config (yangi maydonlar)

- `server.tls` — ixtiyoriy. Maydonlar:
  - `enabled` (bool, default `false`)
  - `cert_file` (string, default `""`) — fayl yo'li, mutlaq yoki cwd'ga nisbatan
  - `key_file` (string, default `""`)
  - `min_version` (string, default `"1.2"`) — qo'llab-quvvatlanadi: `"1.2"`, `"1.3"`
  - `enabled: true` bo'lsa, `cert_file` va `key_file` bo'sh bo'lmasligi va fayl mavjud bo'lishi shart
    (`Validate()` `os.Stat` qiladi).
- `health` — ixtiyoriy, lekin default'lar belgilangan. Maydonlar:
  - `active`:
    - `enabled` (bool, default `true`) — M4'da health check default yoqilgan
    - `path` (string, default `"/healthz"`)
    - `interval` (duration, default `5s`, `[1s, 5m]`)
    - `timeout` (duration, default `2s`, `[100ms, interval)`) — `timeout < interval` majburiy
    - `healthy_threshold` (int, default `2`, `[1, 10]`)
    - `unhealthy_threshold` (int, default `3`, `[1, 10]`)
    - `expected_status` (int, default `200`) — faqat bitta status kodi qabul qilinadi; 2xx range M4
      scope'ida emas (keyinchalik kengaytiramiz)
  - `passive`:
    - `enabled` (bool, default `true`)
    - `window_size` (int, default `20`, `[10, 1000]`) — ring'dagi oxirgi N sample
    - `min_samples` (int, default `10`, `[1, window_size]`) — bundan kam bo'lsa hali quarantine yo'q
    - `threshold` (float64, default `0.5`, `(0, 1]`) — error rate > threshold → quarantine
    - `ejection_duration` (duration, default `30s`, `[1s, 10m]`)
  - **Validation:** `timeout < interval` va `min_samples <= window_size` shartlari Validate'da
    tekshiriladi.

#### Active health checker

- **Joylashuv:** `internal/health/active.go` (+ `internal/health/checker.go` interface va shared helper'lar).
- **Per-backend goroutine:** `len(pool.Snapshot()) == N` bo'lsa, N goroutine. Pool snapshot `Start(ctx)`da
  bir marta olinadi (M4'da hot reload yo'q).
- **HTTP Client:** har checker goroutine'i o'z `*http.Client{Timeout: cfg.Timeout}`'ini yaratadi
  (transport default, pool emas — probe yuki kam).
- **URL:** `backend.URL().String() + cfg.Path`. Agar `cfg.Path` `/` bilan boshlanmasa, `Validate`
  error beradi.
- **Request:** `http.MethodGet`, `Request.Header.Set("User-Agent", "samo-healthcheck/1")`.
- **Ketma-ketlik:** interval bo'yicha `time.NewTicker(cfg.Interval)` — birinchi probe `cfg.Interval`'dan
  keyin yuboriladi (initial tick bo'lmaydi). Backend'lar startup'da `alive=true` bilan boshlanadi
  (NewBackend default), shu sababli trafik darhol oqadi.
- **Jitter:** birinchi ticker boshlanishidan oldin `time.Sleep(rand.Intn(int(interval/10)))` —
  har backend probe'si parallel bo'lmaslik uchun. `math/rand/v2`.
- **Fail mezoni:** quyidagilardan **xohlagan biri** fail deb sanaladi:
  - `client.Do(req)` error qaytarsa (network, timeout, TLS)
  - `resp.StatusCode != cfg.ExpectedStatus`
  - `resp.Body` o'qishda error yuz bersa (tiny `io.Copy(io.Discard, resp.Body)` bilan drain)
- **Counter'lar:** checker per-backend state (`consecutivePass`, `consecutiveFail int`). Fail bo'lsa
  `consecutiveFail++`, `consecutivePass = 0`; pass bo'lsa aksincha. Threshold'ga yetganda
  `SetAlive(false/true)` va counter `0`'ga reset.
- **Initial quarantine:** M4 scope'idan tashqari — backend default `alive=true`.
- **Transition log'lari:**
  - Pass → Fail: `logger.Warn("backend unhealthy", "backend", url, "reason", ...)`
  - Fail → Pass: `logger.Info("backend healthy", "backend", url)`
  - Har probe natijasi *debug* level'da (`level=debug`): `logger.Debug("probe", "backend", url, "ok", bool, "status", code)`.
- **Context cancel:** `Start(ctx context.Context)` — context.Done'da ticker to'xtaydi, goroutine exit.
  `Checker`'ning `Wait()` metodi barcha goroutine'lar chiqishini kutadi (`sync.WaitGroup`).
- **Request context:** har probe uchun `ctx, cancel := context.WithTimeout(parentCtx, cfg.Timeout)`
  va `req.WithContext(ctx)` — graceful shutdown'da o'qish tezroq to'xtaydi.

#### Passive health checker

- **Joylashuv:** `internal/backend/passive.go` (Backend bilan tight coupling — per-backend tracker
  backend struct'i ichida yashaydi).
- **Tracker tuzilishi:**
  ```go
  type passiveTracker struct {
      mu             sync.Mutex
      cfg            config.PassiveHealthConfig
      ring           []bool // true == error; size == cfg.WindowSize
      idx            int
      filled         bool
      ejectedUntil   time.Time // zero value == not ejected
      clock          func() time.Time
  }
  ```
- **Record signature:** `tracker.Record(err bool)`. `err == true` agar so'rov fail (ErrorHandler
  yoki 5xx), aks holda `false`.
- **Eject qoidasi:** `Record` chaqirilganda:
  1. Ring'ga yozadi, `idx++` mod window_size, `filled` yangilanadi.
  2. Agar sample count < `cfg.MinSamples` → return.
  3. Error count hisoblaydi (linear scan oxirgi N sample bo'yicha).
  4. `errorRate := float64(errors) / float64(samples)`.
  5. Agar `errorRate > cfg.Threshold` va `backend.Alive()` → `backend.SetAlive(false)`,
     `tracker.ejectedUntil = clock() + cfg.EjectionDuration`, `slog.Warn("backend passively ejected",
     "backend", url, "rate", rate, "samples", samples)`.
- **Restore qoidasi:**
  - Passive tomonidan eject qilingan backend'ni active checker fail deb topsa, hech narsa
    o'zgarmaydi (alive allaqachon false).
  - `ejectedUntil` vaqti o'tgach, `tracker.checkRestore()` chaqiruvi (har Record oxirida va alohida
    periodic `Start` goroutine'da har `max(1s, ejection_duration/10)` tick'da) ring'ni tozalaydi
    (`ring = ring[:0]`, `idx=0`, `filled=false`, `ejectedUntil=time.Time{}`) va `backend.SetAlive(true)`.
  - Active checker vaqti kelib yana fail topsa, yana quarantine'ga oladi — oddiy.
  - **M4 qat'iy:** passive-ga specific alohida background goroutine — yo'q. Restore `Record`
    chaqiruvi ichida lazy sodir bo'ladi. Agar backend quarantine paytida hech qanday so'rov kelmasa,
    ejectedUntil tekshiruvi faqat Record'da bajarilmaydi, **ammo** active checker `SetAlive(true)`
    bilan o'zini tiklashi mumkin — u mustaqil. Passive kengroq recovery faqat trafik oqimida
    bajariladi. Bu acceptable — alternative goroutine M5'da metrika bilan birga.
- **Record manbai (proxy tomondan):**
  - **Error yo'li:** `backend.NewBackend`'dagi `errorHandler` wrap qilinadi — original error handler
    chaqirilishidan oldin `b.passiveTracker.Record(true)`.
  - **Response status yo'li:** `httputil.ReverseProxy.ModifyResponse` — 5xx bo'lsa `Record(true)`,
    aks holda `Record(false)`. 4xx error deb sanalmaydi (client xatosi upstream aybi emas).
  - `NewBackend`'da `ModifyResponse` wire qilinadi (yangi parametrlar qo'shilmaydi, passive tracker
    `cfg.Passive.Enabled == false` bo'lsa `nil` yoki no-op tracker bo'ladi).
- **Disabled (`enabled: false`):** `tracker` `nil`. `RecordResult` metodi nil-check bilan guard
  qilinadi. `ModifyResponse` tracker `nil` bo'lsa return qiladi.

#### TLS termination

- **Joylashuv:** `internal/server/server.go`'da `New(...)` imzosiga o'zgarish kiritilmaydi. Aksincha,
  `ServerConfig`'ga `TLS TLSConfig` field qo'shiladi va `Server.Run(ctx)` ichida branch: `cfg.TLS.Enabled`
  bo'lsa `srv.ListenAndServeTLS(certFile, keyFile)`, aks holda `srv.ListenAndServe()`.
- **`*http.Server.TLSConfig`:**
  ```go
  tlsCfg := &tls.Config{
      MinVersion: minVersionFromString(cfg.TLS.MinVersion),
      // CipherSuites: Go default (TLS 1.3 uchun ignored, 1.2 uchun Go safe default)
  }
  s.srv.TLSConfig = tlsCfg
  ```
  Min version mapping: `"1.2" -> tls.VersionTLS12`, `"1.3" -> tls.VersionTLS13`. Validate'da boshqa
  qiymat rad etiladi.
- **Cert load:** `ListenAndServeTLS(certFile, keyFile)` oddiy yo'l — M4'da pre-parse qilishga hojat
  yo'q (reload M5).
- **Cert fayl mavjudligi:** `Validate()` `os.Stat` qiladi; yo'q bo'lsa error.
- **Binding:** TLS default port avtomatik tanlanmaydi; foydalanuvchi `server.listen`'ni `":8443"`
  ga o'zi o'rnatadi. Plan default'lar'da TLS o'chirilgan.
- **HTTP→HTTPS redirect:** **yo'q** (scope'dan tashqari, post-MVP).
- **Log:** startup'da `logger.Info("samo starting", "listen", cfg.Server.Listen, "tls", cfg.Server.TLS.Enabled)`.

#### Graceful shutdown (formalizatsiya)

- **Mavjud kod:** `cmd/samo/main.go`'da `signal.NotifyContext(ctx, SIGTERM, SIGINT)` + `Server.Run(ctx)`
  ichida `srv.Shutdown(shutdownCtx)` — bu **to'g'ri** va **saqlanadi**.
- **Qo'shiladi:**
  1. `main.go`'da `checker := health.NewActiveChecker(cfg.Health.Active, pool, logger)`, `go checker.Start(ctx)`;
     ctx cancel bo'lgach `checker.Wait()` — `server.Run(ctx)` qaytgandan keyin.
  2. `server.Run` signature va semantika o'zgarmaydi; faqat `Stop` event log (`logger.Info("shutdown
     initiated", "timeout", shutdownTimeout)` shutdown boshlanishi paytida, `logger.Info("server stopped")`
     qaytganda).
- **Integration test:** test ichida samo process'ni ishga tushiradi, `/slow?ms=500` backend'ga so'rov
  yuboradi, `SIGTERM` yuboradi, kutilgan natija: so'rov 500ms'dan keyin OK bilan yakunlanadi,
  process 1s ichida exit qiladi.

#### Delivery modeli

- Bitta branch `m4-health-tls-shutdown`, bitta PR `main`'ga.
- Har task alohida commit (M1/M2/M3 stil).
- **Tavsiya etilgan commit tartibi §6'da.**

#### Observability (M4)

- Faqat `slog` — Prometheus emas. Yangi log event'lar:
  - `backend unhealthy` (warn) — state transition (active)
  - `backend healthy` (info) — state transition (active)
  - `backend passively ejected` (warn)
  - `backend passively restored` (info)
  - `probe` (debug)
  - `health checker started/stopped` (info)
  - `shutdown initiated` (info)
- Har log `"backend": url` va kerak joylarda `"reason"`, `"rate"`, `"samples"` field'lari bilan.

---

## 2. Prerequisites

| Prerequisite                 | Tekshirish                                   | Kutilgan                                                      |
|------------------------------|----------------------------------------------|---------------------------------------------------------------|
| M3 merged                    | `git log --oneline main \| head`             | `feat(m3): add balancer algorithms and benchmark skeleton` bor |
| Go toolchain                 | `go version`                                 | `go1.23.x`                                                    |
| `golangci-lint`              | `golangci-lint --version`                    | `v1.62.0`                                                     |
| Docker + Compose v2          | `docker compose version`                     | demo update uchun                                             |
| `openssl` (test cert uchun)  | `openssl version`                            | 3.x                                                           |
| `make ci` main               | `git checkout main && make ci`               | pass                                                          |
| Working dir                  | `pwd`                                        | `/Users/xbakhromjon/dev/techguru/samo`                        |
| Branch                       | `git status`                                 | clean; yangi branch `m4-health-tls-shutdown`                  |

**Oldindan qabul qilingan qarorlar (pinned):**

| Element                              | Qiymat                                                                     | Manba                 |
|--------------------------------------|----------------------------------------------------------------------------|-----------------------|
| Active defaults                      | path=/healthz, interval=5s, timeout=2s, healthy_threshold=2, unhealthy_threshold=3, expected_status=200 | §1.4                  |
| Passive defaults                     | window_size=20, min_samples=10, threshold=0.5, ejection_duration=30s       | §1.4                  |
| Per-backend probe goroutine          | Ha, alohida goroutine + jitter                                              | §1.4                  |
| HTTP client for probes               | `http.Client{Timeout}`, default transport                                   | §1.4                  |
| Passive record trigger               | ModifyResponse (5xx = err) + ErrorHandler wrap (err = true)                 | §1.4                  |
| Passive restore mexanizmi            | Lazy: Record chaqiruvida tekshirish; background goroutine yo'q              | §1.4                  |
| TLS versiyasi                        | 1.2 default, 1.3 ham valid                                                  | §1.4                  |
| TLS cert reload                      | Yo'q (M5)                                                                   | §1.4                  |
| HTTP→HTTPS redirect                  | Yo'q                                                                        | §1.4                  |
| Shutdown order                       | Server.Shutdown(ctx) → checker.Wait()                                       | §1.4                  |
| Metrics                              | Yo'q — M5                                                                   | §1.4                  |

**Noaniqlik bo'lsa** — executor **to'xtaydi** (§7 Escalation).

---

## 3. Task breakdown

Task'lar **tartibda**. Dependencies task ID'lar bilan.

### T1 — Config types & validation (health + tls)

**Goal:** Yangi config tiplarini qo'shish, defaults'ni yangilash, `Validate()` yangi rule'lar bilan
to'ldirish.

**Dependencies:** yo'q.

**Steps:**

1. `internal/config/config.go`'ga tiplarni qo'shish:
   ```go
   type HealthConfig struct {
       Active  ActiveHealthConfig  `koanf:"active"`
       Passive PassiveHealthConfig `koanf:"passive"`
   }

   type ActiveHealthConfig struct {
       Enabled            bool          `koanf:"enabled"`
       Path               string        `koanf:"path"`
       Interval           time.Duration `koanf:"interval"`
       Timeout            time.Duration `koanf:"timeout"`
       HealthyThreshold   int           `koanf:"healthy_threshold"`
       UnhealthyThreshold int           `koanf:"unhealthy_threshold"`
       ExpectedStatus     int           `koanf:"expected_status"`
   }

   type PassiveHealthConfig struct {
       Enabled          bool          `koanf:"enabled"`
       WindowSize       int           `koanf:"window_size"`
       MinSamples       int           `koanf:"min_samples"`
       Threshold        float64       `koanf:"threshold"`
       EjectionDuration time.Duration `koanf:"ejection_duration"`
   }

   type TLSConfig struct {
       Enabled    bool   `koanf:"enabled"`
       CertFile   string `koanf:"cert_file"`
       KeyFile    string `koanf:"key_file"`
       MinVersion string `koanf:"min_version"`
   }
   ```
2. `Config` struct'ga `Health HealthConfig` maydonini qo'shish (top-level, `backends` bilan bir darajada).
3. `ServerConfig` struct'ga `TLS TLSConfig` field qo'shish.
4. `Defaults()` funksiyasini yangilash — barcha maydonlar §1.4'dagi default'lar bilan. TLS disabled,
   health.active.Enabled=true, health.passive.Enabled=true.
5. `internal/config/validate.go` — yangi tekshiruvlar:
   - `Server.TLS.Enabled==true` bo'lsa:
     - `CertFile` va `KeyFile` bo'sh bo'lmasin; `os.Stat` muvaffaqiyatli
     - `MinVersion` ∈ {"1.2","1.3"}
   - `Health.Active.Enabled==true` bo'lsa:
     - `Path` `/` bilan boshlansin
     - `Interval ∈ [1s, 5m]`, `Timeout ∈ [100ms, Interval)`, `Timeout < Interval`
     - `HealthyThreshold ∈ [1, 10]`, `UnhealthyThreshold ∈ [1, 10]`
     - `ExpectedStatus ∈ [100, 599]`
   - `Health.Passive.Enabled==true` bo'lsa:
     - `WindowSize ∈ [10, 1000]`, `MinSamples ∈ [1, WindowSize]`, `MinSamples <= WindowSize`
     - `Threshold ∈ (0, 1]`
     - `EjectionDuration ∈ [1s, 10m]`
6. `internal/config/config_test.go`'ga test'lar qo'shish (har invariant uchun kamida bitta fail case
   va bitta pass case):
   - `TestValidate_TLS_*` — enabled missing cert, bad min_version, non-existent file, valid triple
   - `TestValidate_HealthActive_*` — path without /, timeout>=interval, threshold out of range,
     valid case
   - `TestValidate_HealthPassive_*` — window/min invariant, threshold out of range, valid case
   - `TestDefaults_MatchesSpec` — default'lar §1.4'ga mos

**Files:**

- O'zgartiriladi: `internal/config/config.go`, `internal/config/validate.go`, `internal/config/config_test.go`

**Acceptance:**

- `go test ./internal/config/... -race -cover` pass, coverage ≥ 80%
- `go vet`, lint toza

---

### T2 — Passive tracker on Backend

**Goal:** `internal/backend/passive.go` — tracker tipi; `Backend`'ga wire qilish; `RecordResult` va
`ModifyResponse`/`ErrorHandler` wrap'larni qo'shish.

**Dependencies:** T1.

**Steps:**

1. Fayl `internal/backend/passive.go` yaratish:
   ```go
   package backend

   import (
       "sync"
       "time"

       "github.com/techgurulabs/samo/internal/config"
   )

   // passiveTracker records per-backend request outcomes in a fixed-size ring
   // and ejects the backend when the error rate exceeds threshold.
   type passiveTracker struct {
       cfg   config.PassiveHealthConfig
       clock func() time.Time

       mu           sync.Mutex
       ring         []bool // true == error
       idx          int
       filled       bool
       ejectedUntil time.Time
   }

   func newPassiveTracker(cfg config.PassiveHealthConfig, clock func() time.Time) *passiveTracker {
       if clock == nil {
           clock = time.Now
       }
       return &passiveTracker{
           cfg:   cfg,
           clock: clock,
           ring:  make([]bool, cfg.WindowSize),
       }
   }

   // Record stores a single outcome. Returns (ejected bool, restored bool) — state transitions.
   // The caller is responsible for calling Backend.SetAlive accordingly and emitting logs.
   func (p *passiveTracker) Record(err bool) (ejected, restored bool) { ... }
   ```
2. Logika `Record`'da (pseudocode — executor aynan shu kabi yozsin):
   ```
   lock
   defer unlock

   // Step 1: restore check (lazy)
   if !p.ejectedUntil.IsZero() && p.clock().After(p.ejectedUntil) {
       p.resetLocked()
       restored = true
       // fall through — record this sample as the first post-restore sample
   }

   // Step 2: write sample
   p.ring[p.idx] = err
   p.idx = (p.idx + 1) % len(p.ring)
   if p.idx == 0 { p.filled = true }

   // Step 3: can we evaluate?
   samples := p.idx
   if p.filled { samples = len(p.ring) }
   if samples < p.cfg.MinSamples { return }
   if !p.ejectedUntil.IsZero() { return } // already ejected, waiting

   // Step 4: compute error rate
   var errs int
   for i := 0; i < samples; i++ { if p.ring[i] { errs++ } }
   rate := float64(errs) / float64(samples)
   if rate > p.cfg.Threshold {
       p.ejectedUntil = p.clock().Add(p.cfg.EjectionDuration)
       ejected = true
   }
   ```
   `resetLocked()` — ring'ni tozalab, idx=0, filled=false, ejectedUntil=zero.

3. `internal/backend/backend.go`'da:
   - `Backend` struct'ga `passive *passiveTracker` field qo'shish.
   - `NewBackend` signature'ga yangi parametr **qo'shilmaydi** — o'rniga alohida opsionalnoy
     konstruktor yoki pool darajasida wire qilish. **Tanlov:** Pool darajasida qilish tozaroq,
     chunki config pool'ga berilgan. Shuning uchun: `NewBackend` signature saqlanadi, yangi metod
     `Backend.AttachPassiveTracker(cfg, logger)` qo'shiladi va Pool konstruktor chaqiradi.
   - **Hammasidan yaxshirog'i:** `NewBackend` imzosini kengaytirish — passive config va logger'ni
     ko'ring. Ammo hozirgi kod kam o'zgarsin uchun: **yangi metod** `Backend.EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger)` — Pool konstruktor chaqiradi (§T3).
   - `ModifyResponse`'ni `NewBackend`'da oldindan wire qilish (nil-safe, passive yo'q bo'lsa no-op):
     ```go
     rp := &httputil.ReverseProxy{
         Rewrite: ..., // as before
         Transport: transport,
         ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
             b.observe(true)
             if errorHandler != nil { errorHandler(w, r, err) }
         },
         ModifyResponse: func(resp *http.Response) error {
             b.observe(resp.StatusCode >= 500)
             return nil
         },
     }
     ```
     `b` hali `new Backend{...}` qaytarilmagan bo'lsa ham closure'da reference bo'ladi — oldin
     `b := &Backend{...}` yaratib, keyin `rp`'ni build qilib, `b.proxy = rp` set qilish.
   - `Backend.observe(err bool)` private metod:
     ```go
     func (b *Backend) observe(err bool) {
         if b.passive == nil { return }
         ejected, restored := b.passive.Record(err)
         if ejected {
             b.SetAlive(false)
             if b.passiveLogger != nil {
                 b.passiveLogger.Warn("backend passively ejected",
                     "backend", b.url.String())
             }
         }
         if restored {
             b.SetAlive(true)
             if b.passiveLogger != nil {
                 b.passiveLogger.Info("backend passively restored",
                     "backend", b.url.String())
             }
         }
     }
     ```
     `b.passiveLogger *slog.Logger` — `EnablePassive`'da set qilinadi.
   - `EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger)` metodi:
     ```go
     func (b *Backend) EnablePassive(cfg config.PassiveHealthConfig, logger *slog.Logger) {
         if !cfg.Enabled { return }
         b.passive = newPassiveTracker(cfg, time.Now)
         b.passiveLogger = logger
     }
     ```

4. `internal/backend/passive_test.go` yaratish. Test'lar:
   - `TestPassive_Disabled_NoOp` — `Enabled=false` bo'lsa `Backend.observe` hech narsa qilmaydi,
     alive o'zgarmaydi.
   - `TestPassive_EjectAfterMinSamples` — window=20, min=10, threshold=0.5; 10 ta error → eject;
     alive=false; return'da `ejected=true`.
   - `TestPassive_NoEjectBelowMinSamples` — 9 ta error → hech narsa.
   - `TestPassive_NoEjectBelowThreshold` — 10 ta sample, 4 ta error (rate=0.4, threshold=0.5) →
     yo'q.
   - `TestPassive_RestoreAfterEjection` — fake clock bilan: eject, clock+=ejection_duration+1s,
     next Record → restored=true, alive=true, ring tozalangan.
   - `TestPassive_StaysEjectedUntilDeadline` — clock+=ejection_duration-1s → restored=false.
   - `TestPassive_ConcurrentRecord_Race` — 100 goroutine × 1000 Record, `-race` clean; panic yo'q.

**Files:**

- Yaratiladi: `internal/backend/passive.go`, `internal/backend/passive_test.go`
- O'zgartiriladi: `internal/backend/backend.go`, `internal/backend/backend_test.go`

**Acceptance:**

- `go test ./internal/backend/... -race -cover` pass, coverage ≥ 80%
- Mavjud `TestBackend_*` test'lar buzilmaydi
- `go vet`, lint toza

---

### T3 — Pool wire passive tracker

**Goal:** `backend.NewPool` passive config va logger ni qabul qilib, har backend'ga EnablePassive
chaqirsin.

**Dependencies:** T2.

**Steps:**

1. `internal/backend/pool.go`'da `NewPool` signature kengaytirish:
   ```go
   func NewPool(
       cfgs []config.BackendConfig,
       errorHandler func(http.ResponseWriter, *http.Request, error),
       passiveCfg config.PassiveHealthConfig,
       logger *slog.Logger,
   ) (*Pool, error)
   ```
   Oldingi chaqiruvchilar (`cmd/samo/main.go`) yangi parametrlarni uzatadi.

2. `NewPool` ichida har `NewBackend` natijasida:
   ```go
   be := NewBackend(u, c.Weight, errorHandler)
   be.EnablePassive(passiveCfg, logger)
   backends = append(backends, be)
   ```

3. `cmd/samo/main.go`'da `backend.NewPool(...)` chaqiruvini yangilash: `cfg.Health.Passive` va
   `logger` uzatiladi.

4. `internal/backend/pool_test.go` — mavjud test'larni yangi imzoga moslash (nil passive cfg yoki
   Defaults'dan bo'sh passive bilan). Hech qanday test logikasi o'zgarmasin — faqat konstruktor
   chaqiruvi.

**Files:**

- O'zgartiriladi: `internal/backend/pool.go`, `internal/backend/pool_test.go`, `cmd/samo/main.go`

**Acceptance:**

- `go test ./internal/backend/... -race` pass
- `go build ./...` toza
- `go vet`, lint toza

---

### T4 — Active health checker

**Goal:** `internal/health/` paket; per-backend probe goroutine; state transitions log'i; clean
shutdown.

**Dependencies:** T1, T2, T3.

**Steps:**

1. Fayl `internal/health/checker.go` yaratish:
   ```go
   package health

   import (
       "context"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // Checker starts background probes against a Pool and flips Backend.alive.
   type Checker interface {
       Start(ctx context.Context)
       Wait()
   }
   ```

2. Fayl `internal/health/active.go` yaratish — asosiy implementatsiya:
   ```go
   package health

   import (
       "context"
       "io"
       "log/slog"
       "math/rand/v2"
       "net/http"
       "sync"
       "time"

       "github.com/techgurulabs/samo/internal/backend"
       "github.com/techgurulabs/samo/internal/config"
   )

   type ActiveChecker struct {
       cfg      config.ActiveHealthConfig
       pool     *backend.Pool
       logger   *slog.Logger
       clock    func() time.Time
       client   *http.Client
       wg       sync.WaitGroup
   }

   func NewActiveChecker(cfg config.ActiveHealthConfig, pool *backend.Pool, logger *slog.Logger) *ActiveChecker {
       return &ActiveChecker{
           cfg:    cfg,
           pool:   pool,
           logger: logger,
           clock:  time.Now,
           client: &http.Client{Timeout: cfg.Timeout},
       }
   }

   func (c *ActiveChecker) Start(ctx context.Context) {
       if !c.cfg.Enabled {
           c.logger.Info("active health check disabled")
           return
       }
       backends := c.pool.Snapshot()
       c.logger.Info("active health check started",
           "backends", len(backends),
           "interval", c.cfg.Interval,
           "path", c.cfg.Path,
       )
       for _, be := range backends {
           c.wg.Add(1)
           go c.runForBackend(ctx, be)
       }
   }

   func (c *ActiveChecker) Wait() { c.wg.Wait() }

   func (c *ActiveChecker) runForBackend(ctx context.Context, be *backend.Backend) {
       defer c.wg.Done()
       // Jitter: [0, interval/10)
       jitter := time.Duration(rand.Int64N(int64(c.cfg.Interval / 10)))
       select {
       case <-time.After(jitter):
       case <-ctx.Done():
           return
       }

       ticker := time.NewTicker(c.cfg.Interval)
       defer ticker.Stop()

       var consecutivePass, consecutiveFail int
       url := be.URL().String() + c.cfg.Path

       for {
           select {
           case <-ctx.Done():
               c.logger.Info("active health checker stopped", "backend", be.URL().String())
               return
           case <-ticker.C:
           }

           ok := c.probe(ctx, url)
           c.logger.Debug("probe", "backend", be.URL().String(), "ok", ok)

           if ok {
               consecutiveFail = 0
               consecutivePass++
               if consecutivePass >= c.cfg.HealthyThreshold && !be.Alive() {
                   be.SetAlive(true)
                   c.logger.Info("backend healthy", "backend", be.URL().String())
                   consecutivePass = 0
               }
           } else {
               consecutivePass = 0
               consecutiveFail++
               if consecutiveFail >= c.cfg.UnhealthyThreshold && be.Alive() {
                   be.SetAlive(false)
                   c.logger.Warn("backend unhealthy", "backend", be.URL().String())
                   consecutiveFail = 0
               }
           }
       }
   }

   func (c *ActiveChecker) probe(ctx context.Context, url string) bool {
       reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
       defer cancel()
       req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
       if err != nil { return false }
       req.Header.Set("User-Agent", "samo-healthcheck/1")
       resp, err := c.client.Do(req)
       if err != nil { return false }
       defer resp.Body.Close()
       _, _ = io.Copy(io.Discard, resp.Body)
       return resp.StatusCode == c.cfg.ExpectedStatus
   }
   ```

3. Fayl `internal/health/active_test.go` yaratish. Test'lar:
   - `TestActiveChecker_Disabled_NoGoroutines`:
     - cfg.Enabled=false → Start qaytadi, Wait darhol return; no panic.
   - `TestActiveChecker_FlipsBackendUnhealthyAfterThreshold`:
     - `httptest.Server` — har so'rov 500 qaytaradi
     - interval=30ms, timeout=10ms, unhealthy_threshold=3
     - Start, 300ms kut, `be.Alive() == false`
   - `TestActiveChecker_FlipsBackendHealthyAfterRecovery`:
     - flaky backend — boshida 3 fail, keyin 2 ta 200
     - healthy_threshold=2; oxirida `be.Alive() == true`
   - `TestActiveChecker_StopsOnCtxCancel`:
     - Start, 50ms keyin cancel, Wait 100ms ichida return (deadline test)
   - `TestActiveChecker_HandlesNetworkError`:
     - backend URL `http://127.0.0.1:1` (unused port) → fail'lar ko'p bo'ladi → alive=false
   - `TestActiveChecker_HandlesTimeout`:
     - backend sleep 200ms, timeout=20ms → fail; alive=false threshold'dan keyin

**Files:**

- Yaratiladi: `internal/health/checker.go`, `internal/health/active.go`, `internal/health/active_test.go`

**Acceptance:**

- `go test ./internal/health/... -race -cover` pass, coverage ≥ 80%
- 3 marta ketma-ket run — flaky emas (timing generous — interval=30ms, wait=300ms)
- `go vet`, lint toza

---

### T5 — TLS termination in server

**Goal:** `server.TLS.Enabled==true` bo'lsa ListenAndServeTLS, aks holda ListenAndServe.

**Dependencies:** T1.

**Steps:**

1. `internal/server/server.go`'ni yangilash. `New(...)` ichida `http.Server.TLSConfig` set qilinadi
   agar cfg.TLS.Enabled:
   ```go
   if cfg.TLS.Enabled {
       srv.TLSConfig = &tls.Config{
           MinVersion: parseMinVersion(cfg.TLS.MinVersion),
       }
   }
   ```
   `parseMinVersion` — lokal helper: `"1.2"→tls.VersionTLS12`, `"1.3"→tls.VersionTLS13`; Validate
   kafolat bergan. `New` imzosi o'zgarmaydi — `cfg` hozirgi ServerConfig kengaytiriladi.

2. `Server.Run(ctx)`'ni yangilash:
   ```go
   go func() {
       var err error
       if s.tlsEnabled {
           err = s.srv.ListenAndServeTLS(s.certFile, s.keyFile)
       } else {
           err = s.srv.ListenAndServe()
       }
       if err != nil && err != http.ErrServerClosed {
           errCh <- fmt.Errorf("listen and serve: %w", err)
           return
       }
       errCh <- nil
   }()
   ```
   `Server` struct'ga `tlsEnabled bool`, `certFile, keyFile string` field'lar qo'shiladi va `New`'da
   set qilinadi.

3. Shutdown log'i:
   ```go
   case <-ctx.Done():
   }
   s.logger.Info("shutdown initiated", "timeout", s.shutdownTimeout)
   ```
   `server stopped` log — `Run` return'dan oldin (muvaffaqiyatli path).

4. `internal/server/server_test.go` — yangi test'lar:
   - `TestServer_TLS_Serves200OnHealthz` — self-signed cert generate qilib (go'ning `crypto/tls`
     test helper'i — `generate_cert.go`-style; yoki `rsa.GenerateKey` + `x509.CreateCertificate`),
     ServerConfig.TLS.Enabled=true, request `https://...` → 200. Cert/key tmp dir'da.
   - `TestServer_TLS_InvalidCertPath_ReturnsError` — validate allaqachon tekshirgan, lekin Run
     path'da cert yo'q bo'lsa Run error qaytaradi.
   - `TestServer_NonTLS_StillWorks` — regression.
   - `TestServer_ShutdownLogs` — log capture; "shutdown initiated" message bor.

**Files:**

- O'zgartiriladi: `internal/server/server.go`, `internal/server/server_test.go`

**Acceptance:**

- `go test ./internal/server/... -race -cover` pass, coverage ≥ 70%
- Mavjud server test'lari saqlanadi
- `go vet`, lint toza

---

### T6 — Wire everything in main

**Goal:** `cmd/samo/main.go` — pool (passive), checker (active), server (TLS) — hammasi to'g'ri
ketma-ketlikda.

**Dependencies:** T3, T4, T5.

**Steps:**

1. `cmd/samo/main.go`'ni yangilash (full file, order important):
   ```go
   // ... flag parsing ...
   cfg, err := config.New(*configPath).Load()
   // ... logger ...

   pool, err := backend.NewPool(cfg.Backends, upstreamErrH, cfg.Health.Passive, logger)
   // ... balancer ...
   proxyHandler := proxy.Handler(bal, logger)

   ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
   defer stop()

   checker := health.NewActiveChecker(cfg.Health.Active, pool, logger)
   checker.Start(ctx)

   srv := server.New(cfg.Server, logger, proxyHandler)
   err = srv.Run(ctx)
   stop()
   checker.Wait()

   if err != nil {
       logger.Error("server exited", "err", err)
       os.Exit(1)
   }
   logger.Info("samo stopped cleanly")
   ```

2. **Muhim ketma-ketlik:** `srv.Run` blocklaydi ctx cancel'gacha; u qaytgach (Server.Shutdown
   tugagach), biz checker.Wait'ni chaqiramiz — health goroutine'lari ctx cancel'da allaqachon
   chiqishni boshlagan, shu sababli Wait tez return qiladi. Sanity: `checker.Wait` 5s ichida
   qaytishi kerak.

3. `logger.Info("samo starting", ...)`'ga `"tls"` field qo'shish.

**Files:**

- O'zgartiriladi: `cmd/samo/main.go`

**Acceptance:**

- `make build` toza
- `./bin/samo -config configs/example.yaml` ishga tushadi (backend'lar bo'lmasa ham active check
  ularni quarantine'ga soladi; health check log'lari chiqadi; SIGTERM bilan clean exit)
- `go vet`, lint toza

---

### T7 — Integration tests (health + TLS + shutdown)

**Goal:** 3 ta yangi integration test fayl E2E behaviour'ni tekshiradi.

**Dependencies:** T1–T6.

**Steps:**

1. Fayl `test/integration/health_test.go` yaratish. Build tag `//go:build integration`.

   Subtest'lar:
   - `TestHealth_Active_QuarantinesDeadBackend`:
     - 3 ta `httptest.Server` backend boshlaydi. Backend 1'dagi `/healthz` 500 qaytaradi,
       qolganlar 200.
     - Config YAML: `active.interval=100ms, timeout=50ms, unhealthy_threshold=3,
       healthy_threshold=2`.
     - Samo ishga tushiriladi (tmp binary build, yoki mavjud `startSamo` helper — agar M3'da
       yozilgan bo'lsa reuse; bo'lmasa helper'lar `test/integration/helpers_test.go`'ga
       ko'chiriladi — bu M3 planda qoldirilgan duplicatsiyaga ruxsat, M4'da **yetarli: o'z helper**).
     - 500ms kutiladi (3 ta fail interval × 100ms + margin).
     - Samo'ga 30 so'rov yuboriladi, har response body backend nomini o'z ichiga oladi (test
       backend'lari response'da o'z addr'ini yozadi). Backend 1'dan hech kim olmaydi.
   - `TestHealth_Active_RestoresRecoveredBackend`:
     - Backend 1 boshida 500 qaytaradi, keyin runtime'da flag flip → 200.
     - 500ms kut — unhealthy; flag flip; yana 300ms kut (healthy_threshold=2 × interval=100ms +
       margin).
     - Keyin 30 so'rov — backend 1'dan ham javob keladi.
   - `TestHealth_Passive_EjectsOn5xx`:
     - Active disabled; passive enabled `window=10, min=5, threshold=0.5, ejection=2s`.
     - Backend 1 doim 500; backend 2/3 doim 200.
     - Samo'ga 20 so'rov yuboriladi (balancer roundrobin — har backend ~7 ta oladi).
     - Backend 1 passively ejected — keyingi 15 so'rovda backend 1'ga hech narsa tushmaydi
       (alive=false, balancer skip qiladi).
     - 2.5s kut — ejection tugagan; lekin passive restore faqat Record'da bo'ladi — shu sababli
       1 ta request yuboriladi (route qaysi backend'ga borishi muhim emas; alive check ikkinchi
       balancer iteratsiyasida amal qiladi). Keyin 20 so'rov — backend 1'ga qaytgan (still
       500, qayta ejected bo'ladi — test faqat restore ham ishlashini tekshiradi; keyingi eject
       text'i kerak emas).
     - Assertion: "backend 1 restored (alive==true) after ejection expires" — `ejection_duration`
       o'tganidan keyin bitta trafik olgan va birinchi Record'da restore bo'lgan.

2. Fayl `test/integration/tls_test.go` yaratish.

   Subtest'lar:
   - `TestTLS_ServesHTTPS`:
     - Self-signed cert tmp'da generate qilinadi (`openssl` yoki Go'ning `crypto/x509` bilan —
       Go yo'lini afzal ko'ring, chunki CI'da openssl yo'qligiga kafolat yo'q).
     - Config `server.tls.enabled=true`, `cert_file`/`key_file` tmp'dagi, 1 ta backend (real
       httptest.NewServer).
     - Samo ishga tushiriladi, `https://127.0.0.1:<port>/` ga `http.Client` + `InsecureSkipVerify`
       bilan GET yuboriladi → 200.
   - `TestTLS_RejectsTLS11`:
     - Samo min_version=1.2; client `tls.Config{MaxVersion: tls.VersionTLS11}` — handshake fail.
     - Ba'zi Go versiyalarida TLS 1.1 client endi butunlay yo'q bo'lishi mumkin; agar shunday
       bo'lsa, **skip** qil `testing.T.Skipf("Go TLS stack removed 1.1 support")` va eslatma yoz.

3. Fayl `test/integration/shutdown_test.go` yaratish.

   Subtest'lar:
   - `TestShutdown_DrainsInflightRequest`:
     - Backend `httptest.NewServer` — `/slow` handler 500ms sleep, keyin `200 OK slow-done`.
     - Samo ishga tushiriladi.
     - Goroutine 1: GET `/slow` ga so'rov yuboradi; response kelsa kanalga natija yuboradi.
     - 100ms kut (so'rov backend'da).
     - Samo process'ga SIGTERM yuboriladi.
     - Goroutine 1'dan 2s ichida `200 OK slow-done` kelishi kutiladi. Kelsa — drain OK.
     - Samo process exit code 0.
   - `TestShutdown_ClosesHealthGoroutines`:
     - Config active enabled, 3 backend.
     - Samo ishga tushiriladi, 200ms kut (health check goroutine'lari aylanib ketgan).
     - SIGTERM; samo 1s ichida exit.
     - Stderr log'da "active health checker stopped" message borligini tekshirish (log capture
       via cmd.Stderr pipe).

4. Helper'larni `test/integration/helpers_test.go`'ga konsolidatsiya qilish:
   - Agar `proxy_test.go` (M2) va `balancers_test.go` (M3)'da `startSamo`, `repoRoot`,
     `buildSamoBinary` duplicatsiya bo'lsa, **M4 task'i: ko'chirib oling**.
   - Agar duplicatsiya aniq va executor buni qilish vaqti yetarli bo'lmasa, yangi helper'lar
     `test/integration/helpers_m4_test.go`'da qabul qilinadi. **Qaror:** birinchi yo'l —
     konsolidatsiya tavsiya, ammo ikkinchisi acceptable.

**Files:**

- Yaratiladi: `test/integration/health_test.go`, `test/integration/tls_test.go`,
  `test/integration/shutdown_test.go`
- Ehtimol o'zgartiriladi: `test/integration/helpers_test.go`, `test/integration/proxy_test.go`,
  `test/integration/balancers_test.go` (agar konsolidatsiya)

**Acceptance:**

- `make test-integration` lokal pass
- CI integration job yashil
- 3 marta ketma-ket run'da flaky emas

---

### T8 — ADR, example config, README, demo stack

**Goal:** Hujjatlar va demo.

**Dependencies:** T1–T7.

**Steps:**

1. Fayl `docs/adr/0004-health-check-design.md` yaratish. Mazmuni qisqacha: qaror (active +
   passive ikkalasi, simple ring tracker, no Prometheus), alternativlar (Envoy outlier detection,
   EWMA), trade-off (soddalik vs accuracy). Format mavjud `0001-*.md` bilan bir xil.

2. `configs/example.yaml`'ga yangi bloklar qo'shish (kommentariya bilan):
   ```yaml
   server:
     listen: ":8080"
     # ... existing ...
     # TLS termination (M4). Default disabled.
     # tls:
     #   enabled: true
     #   cert_file: /etc/samo/tls/cert.pem
     #   key_file:  /etc/samo/tls/key.pem
     #   min_version: "1.2"   # yoki "1.3"

   # ... balancer, backends ...

   # Health check (M4). Default'lar — production uchun maqbul.
   health:
     active:
       enabled: true
       path: /healthz
       interval: 5s
       timeout: 2s
       healthy_threshold: 2
       unhealthy_threshold: 3
       expected_status: 200
     passive:
       enabled: true
       window_size: 20
       min_samples: 10
       threshold: 0.5
       ejection_duration: 30s
   ```

3. `deployments/docker/samo.yaml`'ga shu `health:` bloki qo'shish — demo backend'larda `/healthz`
   javob berishini ta'minlash uchun `compose.yaml` backend image'ini (`hashicorp/http-echo`)
   tekshirish — echo `/healthz` ga ham 200 qaytaradi, shu sababli hech qanday o'zgartirish
   kerak emas. Faqat `samo.yaml`'da health block. Agar echo `/healthz`'ga 200 qaytarmasa,
   `expected_status` yoki `path`'ni echo default'iga moslash — executor demo stack'ni `demo-up`
   qilib tekshiradi. Agar fail bo'lsa eslatma: path'ni `"/"`'ga o'zgartir yoki `expected_status`'ni
   echo qaytaradigan qiymatga.

4. `README.md`'da:
   - "Hozirgi holat" bo'limi:
     ```markdown
     - [x] M4 — Health (active+passive), TLS termination, graceful shutdown
     ```
   - Yangi bo'lim "Health checks":
     ```markdown
     ## Health checks

     Samo ikki turdagi health check'ni qo'llab-quvvatlaydi:

     - **Active** — har backend'ga interval'da HTTP GET. Konsekutiv `unhealthy_threshold` fail
       → backend quarantine (`alive=false`). `healthy_threshold` pass → qaytarish.
     - **Passive** — oxirgi `window_size` so'rov natijalari ring'da. Agar minimum sample to'lsa
       va error rate `threshold`'dan oshsa → `ejection_duration` davomida quarantine.

     Konfiguratsiya: [`configs/example.yaml`](configs/example.yaml) `health:` bloki.
     ```
   - Yangi bo'lim "TLS":
     ```markdown
     ## TLS

     `server.tls.enabled: true` bo'lsa Samo `cert_file` va `key_file` bilan HTTPS eshitadi.
     Min versiya `1.2` yoki `1.3`. Cert hot reload — M5.
     ```
   - Yangi bo'lim "Graceful shutdown":
     ```markdown
     ## Graceful shutdown

     `SIGTERM` yoki `SIGINT` — yangi conn qabul qilinmaydi, aktiv so'rovlar
     `server.shutdown_timeout` ichida yakunlanadi, health checker goroutine'lari to'xtaydi,
     process exit 0 bilan chiqadi.
     ```

**Files:**

- Yaratiladi: `docs/adr/0004-health-check-design.md`
- O'zgartiriladi: `configs/example.yaml`, `deployments/docker/samo.yaml`, `README.md`

**Acceptance:**

- README render to'g'ri, link'lar ishlaydi
- `./bin/samo -config configs/example.yaml` ishga tushadi
- `make demo-up` samo va 3 backend bilan ishlaydi; `curl /healthz` 200 qaytaradi; `demo-logs`'da
  health check log'lari ko'rinadi (`probe` debug faqat `log.level: debug` bilan — default `info`'da
  ko'rinmaydi; `backend unhealthy` agar real unhealthy bo'lsa)

---

## 4. Deliverables checklist

- [ ] **T1** Config types (health, tls) + validation + test
- [ ] **T2** Passive tracker on Backend + test
- [ ] **T3** Pool wire passive tracker
- [ ] **T4** Active health checker (`internal/health/`) + test
- [ ] **T5** TLS termination in server + test
- [ ] **T6** Wire everything in `cmd/samo/main.go`
- [ ] **T7** Integration tests (health, TLS, shutdown)
- [ ] **T8** ADR 0004, example config, README, demo samo.yaml
- [ ] `make ci` lokal pass
- [ ] GitHub Actions CI yashil

---

## 5. Verification (end-to-end)

```bash
# 0. Clean CI
make clean
make ci

# 1. Active health — backend'ni o'chirib trafik qaytishini ko'rish
# Terminal A: 3 backend (echo) ishga tushirish
python3 -m http.server 10001 &   # yoki oddiy echo server'lar
python3 -m http.server 10002 &
python3 -m http.server 10003 &

# Terminal B: samo (yangi config)
cat > /tmp/samo-health.yaml <<'YAML'
server:
  listen: ":8080"
  read_header_timeout: 5s
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 120s
  max_header_bytes: 1048576
  shutdown_timeout: 30s
balancer: roundrobin
backends:
  - { url: "http://127.0.0.1:10001", weight: 1 }
  - { url: "http://127.0.0.1:10002", weight: 1 }
  - { url: "http://127.0.0.1:10003", weight: 1 }
health:
  active:
    enabled: true
    path: /
    interval: 1s
    timeout: 500ms
    healthy_threshold: 2
    unhealthy_threshold: 2
    expected_status: 200
  passive:
    enabled: true
    window_size: 10
    min_samples: 5
    threshold: 0.5
    ejection_duration: 10s
telemetry:
  log: { level: info, format: json }
YAML
./bin/samo -config /tmp/samo-health.yaml &
SAMO_PID=$!
sleep 3
# Terminal A: backend 2'ni to'xtat (port 10002)
# ... (fg python3 10002; Ctrl+C)
sleep 3
# Samo log'ida: "backend unhealthy" backend 10002 uchun chiqqan bo'ladi
# 20 so'rov yuboring — 10002'ga tushmaydi
for i in $(seq 1 20); do curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8080/; done
# Hammasi 200 bo'lishi kerak (10001 va 10003)

# Backend 2'ni qaytaring
python3 -m http.server 10002 &
sleep 3
# Log'da "backend healthy" — trafik qaytadi

# Graceful shutdown
kill -TERM $SAMO_PID
wait $SAMO_PID
echo "exit=$?"  # 0 bo'lishi kerak

# 2. TLS — self-signed cert bilan HTTPS
openssl req -x509 -newkey rsa:2048 -keyout /tmp/samo.key -out /tmp/samo.crt \
  -days 1 -nodes -subj "/CN=localhost"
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
    cert_file: /tmp/samo.crt
    key_file: /tmp/samo.key
    min_version: "1.2"
balancer: roundrobin
backends:
  - { url: "http://127.0.0.1:10001" }
health: { active: { enabled: false }, passive: { enabled: false } }
telemetry: { log: { level: info, format: json } }
YAML
./bin/samo -config /tmp/samo-tls.yaml &
SAMO_PID=$!
sleep 1
curl -sk https://127.0.0.1:8443/ -o /dev/null -w "%{http_code}\n"   # 200
kill -TERM $SAMO_PID; wait $SAMO_PID

# 3. Shutdown drain
# (test ichida avtomatik — integration test yetarli)

# 4. Demo stack
make demo-down
make demo-up
sleep 5
curl -s http://127.0.0.1:8080/healthz
# samo log'larida "active health check started" va "probe" (debug) — agar
# demo config'da log.level=debug bo'lsa
make demo-down
```

Agar barcha qadamlar kutilgan natija chiqarsa, **M4 Completed**.

---

## 6. Commit strategiyasi

Tavsiya qilingan ketma-ketlik:

| # | Subject                                                                 |
|---|-------------------------------------------------------------------------|
| 1 | `feat(config): T1 health and TLS config types + validation`              |
| 2 | `feat(backend): T2 passive health tracker`                               |
| 3 | `feat(backend): T3 wire passive tracker into pool`                       |
| 4 | `feat(health): T4 active health checker`                                 |
| 5 | `feat(server): T5 TLS termination`                                       |
| 6 | `feat(m4): T6 wire health checker and TLS in main`                       |
| 7 | `test(integration): T7 health, tls, shutdown end-to-end`                 |
| 8 | `docs(m4): T8 ADR, example config, README, demo samo.yaml`               |

Bitta branch `m4-health-tls-shutdown`, bitta PR main'ga. Squash yo'q.

---

## 7. Risks & escalation

| #   | Hodisa                                                                                                | Aksiya                                                                          |
|-----|-------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------|
| R1  | Active checker integration test flaky (timing — interval'ga yaqin assertion)                          | To'xtat, interval/wait'larni kamida 5x margin bilan qayta ko'rib chiqishni so'ra |
| R2  | Passive tracker concurrent test panic (ring race)                                                     | To'xtat, mutex'ni qayta tekshirishni so'ra                                       |
| R3  | TLS self-signed cert Go stdlib bilan generate qilish murakkab                                         | To'xtat, `crypto/x509` + `crypto/rsa` bilan minimal snippet so'ra (executor uchun tayyor template kerak) |
| R4  | `go test -race` passive+active test'larda race topadi                                                 | To'xtat, data flow'ni qayta tekshir; Backend.passive'ga access sync.Mutex yoki atomic bilan himoyalanmagan joylar |
| R5  | Demo stack (`http-echo`) `/healthz`'ga 200 qaytarmaydi                                                | `samo.yaml`'da `path: "/"` va `expected_status: 200` ishlatilsin (echo `/` uchun 200 qaytaradi) |
| R6  | Integration helper duplicatsiyasi (M2/M3/M4)                                                          | M4 scope'ida helper konsolidatsiyasi tavsiya, lekin majburiy emas; M4'da yangi helper ham maqbul |
| R7  | `ListenAndServeTLS` Go 1.23'da cert fayl o'zgarmasligi talab qiladi — hot reload yo'q                 | Kutilgan — M4'da reload yo'q, M5                                                 |
| R8  | `cmd/samo/main.go` checker.Wait() deadlock bo'lsa (goroutine ctx cancel'ga javob bermasa)             | To'xtat, `active.go` `select { case <-ctx.Done(): }` har joyda borligini tekshir |
| R9  | Plan'da yozilmagan fayl yoki config maydon kerak bo'lsa                                               | To'xtat, plan update so'ra                                                       |
| R10 | Coverage target (≥80% health/backend/config, ≥70% server) 5%'dan ko'p past                            | Qaysi joy test'siz ekanligini xabar qil                                          |
| R11 | Passive tracker `Record` chaqiruvi proxy hot path'da qo'shimcha latency keltirib chiqarsa (profiling) | Kutilgan minimal — 1 lock + 20 element scan per request; ogohlantirish kerak bo'lsa ADR'da qayd et |

**Executor o'zicha qaror qabul qilmaydi.** Noaniqlik — to'xtash sababi.

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — loyiha konteksti
- [`docs/DESIGN.md §4.6`](../../DESIGN.md) — Health checker skelet
- [`docs/MVP-ROADMAP.md §4 M4`](../../MVP-ROADMAP.md), §5.3–5.6 — acceptance
- [`m2-reverse-proxy-core.md`](m2-reverse-proxy-core.md) — Backend/Pool pattern
- [`m3-balancer-algorithms.md`](m3-balancer-algorithms.md) — integration test va helper stili
- Envoy outlier detection — https://www.envoyproxy.io/docs/envoy/latest/intro/arch_overview/upstream/outlier
- Go TLS best practices — https://pkg.go.dev/crypto/tls#Config
- `httputil.ReverseProxy.ModifyResponse` — https://pkg.go.dev/net/http/httputil#ReverseProxy
- `net/http.Server.Shutdown` — https://pkg.go.dev/net/http#Server.Shutdown
