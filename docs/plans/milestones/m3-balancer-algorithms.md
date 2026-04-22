# M3 — Balancer algorithms: Implementation Plan

- **Status:** Approved
- **Sana:** 2026-04-22
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`MVP-ROADMAP.md §4 M3`](../../MVP-ROADMAP.md),
  [`DESIGN.md §4.4`](../../DESIGN.md), [`m2-reverse-proxy-core.md`](m2-reverse-proxy-core.md)

---

## 1. Overview

### 1.1 Maqsad

M2'da bitta `roundrobin` algoritmi ishlaydi. M3 oxirida:

- **Least Connections** (majburiy) — eng kam aktiv connection'li backend tanlanadi
- **Weighted Round Robin** (smooth WRR, Nginx stilida) — backend `weight` field'i haqiqiy kuch kasb etadi
- **IP Hash** — bir xil client IP doim bir xil backend'ga (sticky session'ning sodda varianti)
- Har biri config orqali tanlanadi (`balancer: leastconn` kabi)
- Har biri uchun unit test va integration test
- `test/load/` — vegeta-based benchmark skeleton, `make load-test`
- `Backend` struct'iga `activeConns atomic.Int64` va Inc/Dec metodlari qo'shiladi; proxy handler wrap qiladi

### 1.2 Scope

**In-scope (M3):**

- `internal/backend/`: `Backend.activeConns` (`atomic.Int64`), `IncConns`/`DecConns`/`Conns` metodlari
- `internal/proxy/`: `Handler` ichida `be.IncConns()` / `defer be.DecConns()` wrap
- `internal/balancer/`: yangi fayllar — `leastconn.go`, `weighted.go`, `iphash.go` (har biri `_test.go` bilan)
- `internal/balancer/balancer.go`: factory `switch`'ga 3 ta `case` qo'shish
- `internal/config/validate.go`: balancer allow-list kengaytirish (`roundrobin`, `leastconn`, `weighted`, `iphash`)
- `configs/example.yaml`: kommentariyaga algoritm ro'yxati
- `test/integration/balancers_test.go`: har 4 algoritm uchun E2E test (3 backend bilan, kutilgan distribution)
- `test/load/`: `targets.txt`, `README.md`, `Makefile` `load-test` target — `vegeta` CLI orqali baseline
- `docs/benchmarks/m3.md`: birinchi baseline natijasi (RPS, p50, p99)
- `README.md`: M3 checkbox, qo'llab-quvvatlanadigan algoritmlar ro'yxati

**Out-of-scope (M3):**

- Health check (M4) — `alive` flag baribir `true` bo'ladi (M4'gacha test'da qo'lda `SetAlive(false)`)
- TLS, graceful reload (M4/M5)
- Prometheus metrics (M5) — active conn counter bor, lekin u `/metrics` orqali publish qilinmaydi
- Consistent hashing ring (agar IP Hash oddiy `hash % N` bilan yetarli bo'lmasa — post-MVP)
- `X-Forwarded-For` ishonchli manba sifatida ishlatish — M3 faqat `r.RemoteAddr`'dan IP oladi
- Dynamic weight update (weight hot reload M5'da)
- Benchmark kengaytirilgan stsenariylari (burst, soak, chaos) — faqat bitta baseline run M3'da

### 1.3 Acceptance (MVP-ROADMAP §4 M3 + §5'dan)

Milestone tayyor deb sanaladi, agar **barchasi** bajarilsa:

1. `make build` → `./bin/samo` muvaffaqiyatli
2. `balancer: leastconn` bilan config ishga tushadi; unit test'lar atomic counter bilan distribution'ni tasdiqlaydi
3. `balancer: weighted` bilan 3 backend weights `[1, 2, 3]`, 6000 so'rov → ratio taxminan `1:2:3`
   (backend counts `[1000±5%, 2000±5%, 3000±5%]`)
4. `balancer: iphash` bilan bir xil `RemoteAddr`'dan kelgan 1000 so'rov bir xil backend'ga; 3 ta turli
   RemoteAddr — har birining javobi bir xil backend (idempotent mapping)
5. `make ci` lokal pass (lint + unit + race + integration + build)
6. GitHub Actions CI main branch'da yashil
7. `make load-test` vegeta orqali 30 soniyalik test yuradi, natijalar `docs/benchmarks/m3.md`'da
   (RPS ≥ 5000 lokal mac M3 uchun baseline — real maqsad 30k post-M5; M3'da faqat skelet ishlashi)
8. Unknown balancer nomi (`balancer: foo`) startup'da validation error'i — M2 xatti-harakati saqlanadi

### 1.4 Frozen clarifications (2026-04-22)

- **Balancer nomlari (config'da):** `roundrobin`, `leastconn`, `weighted`, `iphash`. Aliases yo'q.
- **Default balancer:** `roundrobin` (M2 bilan bir xil).
- **LeastConn tie-break:** eng kichik aktiv conn'li backend bir nechta bo'lsa, **slice tartibidagi birinchisi**
  tanlanadi. Random emas — deterministic test uchun.
- **Weighted algorithm:** **smooth Weighted Round Robin** (Nginx stilida).
  Davlat: har balancer instance'ida per-backend `currentWeight []int64`, muvofiqlik `sync.Mutex` bilan.
  Pseudo-code:
  ```
  Next():
      lock
      totalWeight = sum(weights)
      for i, b: currentWeight[i] += weight[i]
      pick i with max currentWeight (tie: first index); skip non-alive
      currentWeight[picked] -= totalWeight (faqat alive'lar summasini emas — klassik SWRR)
      unlock
      return backends[picked]
  ```
  Non-alive skip: SWRR'ning klassik versiyasi alive filter qilmaydi. Biz modifikatsiya qilamiz:
  currentWeight o'sadi har iteratsiyada, pick faqat alive ichidan, tanlangan'dan totalWeight (all) ayriladi.
- **Weighted: faqat alive yo'q bo'lsa** → `ErrNoAliveBackends`.
- **IP Hash algorithm:**
  1. `host, _, _ := net.SplitHostPort(r.RemoteAddr)` — IP qism ajratiladi; agar parse fail bo'lsa, to'liq
     `r.RemoteAddr` string qolaveradi.
  2. `alive := filter(pool, alive==true)` — faqat alive'lar.
  3. `h := fnv.New32a(); h.Write([]byte(host)); idx := h.Sum32() % uint32(len(alive))`
  4. `return alive[idx]`. Agar `len(alive) == 0` → `ErrNoAliveBackends`.
  - Natija: alive set o'zgarmaguncha bir xil IP → bir xil backend. Alive set o'zgarsa stickiness buziladi
    (rebalance) — MVP acceptable.
- **IP manbasi:** faqat `r.RemoteAddr`. `X-Forwarded-For` header inobatga olinmaydi (trusted proxy list yo'q).
- **Active conn tracking joyi:** `internal/backend/backend.go` ichida `activeConns atomic.Int64` + `IncConns()`,
  `DecConns()`, `Conns()` metodlari. Proxy handler quyidagicha o'raydi:
  ```go
  be.IncConns()
  defer be.DecConns()
  be.ServeHTTP(w, r)
  ```
- **LeastConn **bo'lmasa ham** counter tracking:** Aktiv conn har 4 algoritm uchun incremenet/decrement qilinadi
  (bepul observability — M5 metrikasi uchun ham foydali). Overhead minimal: 2 ta atomic op per request.
- **Benchmark tool:** `vegeta` (`github.com/tsenart/vegeta/v12`) — CLI binary sifatida o'rnatiladi, loyiha
  `go.mod`'iga qo'shilmaydi (tool-dep emas).
- **Benchmark rate:** 500 qps, 30s davomi → 15k total. Lokal Mac'da ishonchli baseline. Maqsad raqam emas,
  skelet ishlashi va natijaning hujjatlanishi.
- **Benchmark backend'lari:** `deployments/docker/compose.yaml` (demo stack) ishlatiladi. `load-test` target
  demo'ni ishga tushirilganini ko'radi (`curl /healthz`); yo'q bo'lsa `make demo-up` o'zi chaqirmaydi —
  README'da qo'lda qadam.
- **Distribution test tolerance'lari:**
  - LeastConn unit test: concurrent 10 goroutine × 1000 iter; min/max counter farqi oralig'i dokumented
    (tie-break + atomic race, ±5%)
  - WRR unit test: 6000 iter, weights `[1, 2, 3]` → counts `[1000±5%, 2000±5%, 3000±5%]`
  - IP Hash unit test: 3 turli IP, 100 iter har biri, deterministic — count 100/100/100 exact
- **Delivery modeli:** bitta branch `m3-balancer-algorithms`, bitta merge. Har task alohida commit (M1/M2 stil).

---

## 2. Prerequisites

| Prerequisite                 | Tekshirish                                   | Kutilgan                                                      |
|------------------------------|----------------------------------------------|---------------------------------------------------------------|
| M2 merged                    | `git log --oneline main \| head`             | `feat(m2): implement reverse proxy core` bor                  |
| Demo task tayyor (optional)  | `ls deployments/docker/compose.yaml`         | Mavjud yoki alohida branch'da                                 |
| Go toolchain                 | `go version`                                 | `go1.23.x`                                                    |
| `golangci-lint`              | `golangci-lint --version`                    | `v1.62.0`                                                     |
| `vegeta` CLI                 | `vegeta --version`                           | `v12.x` (`go install github.com/tsenart/vegeta/v12@latest`)   |
| Docker + Compose v2          | `docker compose version`                     | benchmark uchun demo stack ishlatiladi                        |
| `make ci` main               | `git checkout main && make ci`               | pass                                                          |
| Working dir                  | `pwd`                                        | `/Users/xbakhromjon/dev/techguru/samo`                        |
| Branch                       | `git status`                                 | clean; yangi branch `m3-balancer-algorithms` yaratish         |

**Oldindan qabul qilingan qarorlar (pinned):**

| Element                          | Qiymat                                                  | Manba                 |
|----------------------------------|---------------------------------------------------------|-----------------------|
| Qo'llab-quvvatlanadigan nomlar    | `roundrobin`, `leastconn`, `weighted`, `iphash`         | Bu plan §1.4          |
| Default balancer                  | `roundrobin`                                            | M2                    |
| Weighted algorithm                | smooth WRR (Nginx) + sync.Mutex                         | Bu plan §1.4          |
| LeastConn tie-break               | slice order birinchi                                    | Bu plan §1.4          |
| IP hash funksiyasi                | FNV-1a 32-bit, `net.SplitHostPort(r.RemoteAddr)`        | Bu plan §1.4          |
| Active conn tracking              | Har request — `Inc` → `defer Dec`                       | Bu plan §1.4          |
| Benchmark tool                    | vegeta v12 CLI                                          | Bu plan §1.4          |
| Benchmark rate × duration         | 500 qps × 30s                                           | Bu plan §1.4          |
| Benchmark backend'lari            | Docker demo stack (3 echo)                              | Bu plan §1.4          |

**Noaniqlik bo'lsa** — executor **to'xtaydi** (§7 Escalation).

---

## 3. Task breakdown

Task'lar **tartibda**. Dependencies task ID'lar bilan.

### T1 — Active connection counter on Backend

**Goal:** `Backend`'ga `activeConns atomic.Int64` qo'shish, Inc/Dec/Conns metodlari va test.

**Dependencies:** yo'q.

**Steps:**

1. `internal/backend/backend.go`'ni yangilash:
    - `Backend` struct'ga yangi field:
      ```go
      activeConns atomic.Int64
      ```
    - Yangi metodlar:
      ```go
      // IncConns increments the active connection counter and returns the new value.
      func (b *Backend) IncConns() int64 { return b.activeConns.Add(1) }

      // DecConns decrements the active connection counter and returns the new value.
      func (b *Backend) DecConns() int64 { return b.activeConns.Add(-1) }

      // Conns reports the current active connection count.
      func (b *Backend) Conns() int64 { return b.activeConns.Load() }
      ```
    - `NewBackend`'da explicit initsializatsiya **shart emas** — `atomic.Int64` zero-value 0.

2. `internal/backend/backend_test.go`'ga test'lar qo'shish:
    - `TestBackend_Conns_ZeroOnInit` — yangi backend `Conns() == 0`
    - `TestBackend_IncDec_RoundTrip` — 5 marta Inc, 5 marta Dec → 0
    - `TestBackend_IncDec_Concurrent` — 100 goroutine, har biri 1000 Inc+Dec, `-race` ostida yakunda
      `Conns() == 0` (balance)
    - `TestBackend_Inc_ReturnsNewValue` — Inc natijasi monotonic

**Files:**

- O'zgartiriladi: `internal/backend/backend.go`, `internal/backend/backend_test.go`

**Acceptance:**

- `go test ./internal/backend/... -race -cover` pass, coverage ≥ 80%
- Mavjud `TestBackend_*` test'lari buzilmaydi
- `go vet` va lint toza

---

### T2 — Proxy handler wire Inc/Dec

**Goal:** Har request'da Backend'ning aktiv conn counter'i o'sadi va kamayadi.

**Dependencies:** T1.

**Steps:**

1. `internal/proxy/proxy.go`'da `Handler` funksiyasi ichida `be.ServeHTTP(w, r)` chaqiruvidan oldin:
   ```go
   be.IncConns()
   defer be.DecConns()
   be.ServeHTTP(w, r)
   ```
   Boshqa hech narsa o'zgarmaydi.

2. `internal/proxy/proxy_test.go`'ga yangi test:
    - `TestHandler_TracksActiveConns`:
        - 1 ta `httptest.Server` backend, handler ichida `time.Sleep(50ms)` bilan sekinlashtiriladi
        - 10 goroutine concurrent so'rov yuboradi
        - Parallel goroutine har 10ms'da `pool.Snapshot()[0].Conns()` o'qiydi (kanalga yuboradi)
        - Test tugagach: kuzatilgan max Conns ≥ 2 (10 concurrent bo'lsa kamida 2 parallel), yakuniy Conns == 0
        - `-race` ostida flaky bo'lmasligi kerak — 50ms sleep buni ta'minlaydi

**Files:**

- O'zgartiriladi: `internal/proxy/proxy.go`, `internal/proxy/proxy_test.go`

**Acceptance:**

- `go test ./internal/proxy/... -race -cover` pass, coverage ≥ 80%
- Mavjud test'lar saqlanadi
- `TestHandler_TracksActiveConns` 3 marta ketma-ket run qilinsa hech biri fail bo'lmaydi

---

### T3 — Least Connections balancer

**Goal:** `leastconn` algoritmi + factory + validation.

**Dependencies:** T1, T2.

**Steps:**

1. Fayl `internal/balancer/leastconn.go` yaratish:

   ```go
   package balancer

   import (
       "net/http"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // LeastConn picks the alive backend with the smallest active connection count.
   // Ties are broken by slice order (first match wins) for deterministic behavior.
   type LeastConn struct {
       pool *backend.Pool
   }

   // NewLeastConn constructs a LeastConn balancer.
   func NewLeastConn(pool *backend.Pool) *LeastConn { return &LeastConn{pool: pool} }

   // Name implements Balancer.
   func (lc *LeastConn) Name() string { return "leastconn" }

   // Next implements Balancer.
   func (lc *LeastConn) Next(_ *http.Request) (*backend.Backend, error) {
       snap := lc.pool.Snapshot()
       var pick *backend.Backend
       var minConns int64
       for _, b := range snap {
           if !b.Alive() {
               continue
           }
           c := b.Conns()
           if pick == nil || c < minConns {
               pick = b
               minConns = c
           }
       }
       if pick == nil {
           return nil, ErrNoAliveBackends
       }
       return pick, nil
   }
   ```

2. `internal/balancer/balancer.go` factory'ga qo'shish:
   ```go
   case "leastconn":
       return NewLeastConn(pool), nil
   ```
   `switch` statement o'zini ostida yangi case'ni `"roundrobin"`'dan keyin qo'yish. `default` o'zgarmaydi.

3. `internal/config/validate.go`'da balancer allow-list'ni yangilash. Mavjud:
   ```go
   // allowed: "roundrobin"
   ```
   O'rniga:
   ```go
   // allowed: "roundrobin", "leastconn", "weighted", "iphash"
   ```
   Va shartli tekshiruv:
   ```go
   switch c.Balancer {
   case "roundrobin", "leastconn", "weighted", "iphash":
       // ok
   default:
       errs = append(errs, fmt.Errorf(
           "balancer: unsupported %q (allowed: roundrobin, leastconn, weighted, iphash)", c.Balancer))
   }
   ```

4. `internal/config/config_test.go` — mavjud `TestValidate_UnsupportedBalancer` endi `"foo"` kabi noma'lum nom
   bilan ishlashi kerak (`"leastconn"` endi valid). Tekshir va kerak bo'lsa nomni o'zgartir (`"leastconn"` →
   `"foo"`). Yangi test qo'shish:
    - `TestValidate_AllBalancerNamesAllowed` — `roundrobin`, `leastconn`, `weighted`, `iphash` — har birida
      xato yo'q (boshqa maydonlar valid)

5. Fayl `internal/balancer/leastconn_test.go` yaratish. Test'lar:
    - `TestLeastConn_PicksBackendWithMinConns`:
        - 3 backend yaratilib, `IncConns` bilan manual populate: `[5, 2, 8]`
        - `Next()` → 2-backend (index 1) tanlanishi kerak
    - `TestLeastConn_TieBreakFirstInOrder`:
        - conns `[3, 3, 3]` → 0-backend tanlanadi
    - `TestLeastConn_SkipsDeadBackends`:
        - conns `[1, 0, 2]`, backend 1'ga `SetAlive(false)` → 0-backend tanlanadi (1 < 2)
    - `TestLeastConn_AllDead`:
        - barchasi `alive=false` → `ErrNoAliveBackends`
    - `TestLeastConn_Concurrent_Race`:
        - 3 backend, 10 goroutine, har biri 1000 marta:
          ```
          b, _ := lc.Next(r)
          b.IncConns()
          time.Sleep(1µs)
          b.DecConns()
          ```
        - `-race` ostida clean, panic yo'q; hammasi yakunda `Conns() == 0`

**Files:**

- Yaratiladi: `internal/balancer/leastconn.go`, `internal/balancer/leastconn_test.go`
- O'zgartiriladi: `internal/balancer/balancer.go`, `internal/config/validate.go`,
  `internal/config/config_test.go`

**Acceptance:**

- `go test ./internal/balancer/... -race -cover` pass, coverage ≥ 85%
- `go test ./internal/config/... -race` pass
- `go vet`, lint toza

---

### T4 — Weighted Round Robin balancer

**Goal:** Smooth WRR (Nginx algoritmi), backend `weight` field'i hisobga olinadi.

**Dependencies:** T3 (factory/validation pattern takrorlanadi).

**Steps:**

1. Fayl `internal/balancer/weighted.go` yaratish:

   ```go
   package balancer

   import (
       "net/http"
       "sync"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // Weighted implements smooth Weighted Round Robin (Nginx algorithm).
   // It is safe for concurrent use. Weight comes from each Backend.Weight().
   type Weighted struct {
       pool *backend.Pool

       mu             sync.Mutex
       currentWeights []int64
       backends       []*backend.Backend
       totalWeight    int64
   }

   // NewWeighted constructs a Weighted balancer. It snapshots the pool once at
   // construction; M3 has no hot reload, so backends list is stable for the
   // lifetime of the balancer. Hot reload (M5) will re-initialise the balancer.
   func NewWeighted(pool *backend.Pool) *Weighted {
       snap := pool.Snapshot()
       cw := make([]int64, len(snap))
       var total int64
       for _, b := range snap {
           total += int64(b.Weight())
       }
       return &Weighted{
           pool:           pool,
           backends:       snap,
           currentWeights: cw,
           totalWeight:    total,
       }
   }

   // Name implements Balancer.
   func (w *Weighted) Name() string { return "weighted" }

   // Next implements Balancer.
   func (w *Weighted) Next(_ *http.Request) (*backend.Backend, error) {
       w.mu.Lock()
       defer w.mu.Unlock()

       if len(w.backends) == 0 {
           return nil, ErrNoAliveBackends
       }

       pickIdx := -1
       var maxCW int64
       for i, b := range w.backends {
           w.currentWeights[i] += int64(b.Weight())
           if !b.Alive() {
               continue
           }
           if pickIdx == -1 || w.currentWeights[i] > maxCW {
               pickIdx = i
               maxCW = w.currentWeights[i]
           }
       }

       if pickIdx == -1 {
           return nil, ErrNoAliveBackends
       }

       w.currentWeights[pickIdx] -= w.totalWeight
       return w.backends[pickIdx], nil
   }
   ```

2. `internal/balancer/balancer.go` factory'ga:
   ```go
   case "weighted":
       return NewWeighted(pool), nil
   ```

3. Fayl `internal/balancer/weighted_test.go` yaratish. Test'lar:
    - `TestWeighted_DistributionMatchesWeights`:
        - 3 backend, weights `[1, 2, 3]`, 6000 `Next()` chaqiruv (serial)
        - Har backend counts: `[~1000, ~2000, ~3000]` tolerance ±5% (`count ∈ [950, 1050]`, `[1900, 2100]`,
          `[2850, 3150]`)
    - `TestWeighted_SmoothOrder`:
        - Weights `[1, 2, 3]`, birinchi 6 ta pick ketma-ketligi `[2, 1, 2, 0, 1, 2]` yoki standart SWRR natijasi.
          **Aniq kutilgan:** [referens implementation](https://github.com/nginx/nginx/blob/master/src/http/modules/ngx_http_upstream_random_module.c) emas — quyidagi deterministic SWRR:
        - Iteratsiya manually hisoblanadi. Test'da avval bitta backend oxirgi 6 iter'da qancha marta chiqqanini
          tekshirish kifoya (count bilan ishlash, ketma-ketlik emas — qat'iy ketma-ketlik test noaniq bo'ladi).
        - **Aniq assertion:** 6 iter natijasida backend tartibi `[b2, b1, b2, b0, b1, b2]` yoki ekvivalent; test
          quyidagicha yoziladi: har backend counts `[1, 2, 3]` bo'lishi kerak 6 iter'da.
    - `TestWeighted_SkipsDeadBackends`:
        - 3 backend weights `[1, 2, 3]`, backend 2'ga `SetAlive(false)`
        - 3000 iter → kutilgan counts `[~1000, ~2000, 0]` (backend 2 hech qachon tanlanmaydi)
    - `TestWeighted_AllDead` — `ErrNoAliveBackends`
    - `TestWeighted_EmptyPool` — (holatni tiklash uchun 0 backend'li pool emas; NewPool bu'ni rad etadi —
      skip, yoki `Weighted`'ga `nil` slice uzatib test qilish) — **skip**, NewPool kafolat beradi.
    - `TestWeighted_Concurrent`:
        - 3 backend weights `[1, 1, 1]`, 10 goroutine × 3000 `Next()` → har backend ~10000 (±2%)
        - `-race` clean

**Files:**

- Yaratiladi: `internal/balancer/weighted.go`, `internal/balancer/weighted_test.go`
- O'zgartiriladi: `internal/balancer/balancer.go`

**Acceptance:**

- `go test ./internal/balancer/... -race -cover` pass, coverage ≥ 85%
- `TestWeighted_DistributionMatchesWeights` 3 marta ketma-ket run — hech biri flaky emas
- `go vet`, lint toza

**Escalation trigger:** agar SWRR counts tolerance'dan tashqari bo'lsa (noto'g'ri algoritm), to'xtat.

---

### T5 — IP Hash balancer

**Goal:** Client IP bo'yicha deterministic backend tanlash.

**Dependencies:** T3.

**Steps:**

1. Fayl `internal/balancer/iphash.go` yaratish:

   ```go
   package balancer

   import (
       "hash/fnv"
       "net"
       "net/http"

       "github.com/techgurulabs/samo/internal/backend"
   )

   // IPHash maps a client IP to a backend via FNV-1a % alive_count.
   // Stickiness is preserved while the alive set is stable; a membership
   // change re-maps some clients. M3 uses only r.RemoteAddr — no X-Forwarded-For.
   type IPHash struct {
       pool *backend.Pool
   }

   // NewIPHash constructs an IPHash balancer.
   func NewIPHash(pool *backend.Pool) *IPHash { return &IPHash{pool: pool} }

   // Name implements Balancer.
   func (h *IPHash) Name() string { return "iphash" }

   // Next implements Balancer.
   func (h *IPHash) Next(r *http.Request) (*backend.Backend, error) {
       snap := h.pool.Snapshot()
       alive := snap[:0]
       for _, b := range snap {
           if b.Alive() {
               alive = append(alive, b)
           }
       }
       if len(alive) == 0 {
           return nil, ErrNoAliveBackends
       }

       key := clientIP(r.RemoteAddr)
       hh := fnv.New32a()
       _, _ = hh.Write([]byte(key))
       idx := hh.Sum32() % uint32(len(alive))
       return alive[idx], nil
   }

   // clientIP extracts the host portion of RemoteAddr.
   // If SplitHostPort fails (no port), returns the input unchanged.
   func clientIP(remoteAddr string) string {
       host, _, err := net.SplitHostPort(remoteAddr)
       if err != nil {
           return remoteAddr
       }
       return host
   }
   ```

   **Eslatma:** `alive := snap[:0]` — snap pool'dan nusxa, uni qayta ishlatish xavfsiz (Pool.Snapshot copy
   qaytaradi). Yangi allocation bo'lmaydi.

2. `internal/balancer/balancer.go` factory'ga:
   ```go
   case "iphash":
       return NewIPHash(pool), nil
   ```

3. Fayl `internal/balancer/iphash_test.go` yaratish. Test'lar:
    - `TestIPHash_SameIPSameBackend`:
        - 3 backend, `r.RemoteAddr = "10.0.0.1:12345"`, 100 chaqiruv — barchasi bir xil backend
    - `TestIPHash_DifferentIPsDistributed`:
        - 3 backend, 300 turli IP (10.0.0.1 .. 10.0.1.44) — har backend'ga ≥ 50 so'rov tushadi (uniform emas,
          lekin non-zero — tolerance ±40% chunki kichik bucket'da FNV collision)
    - `TestIPHash_MalformedRemoteAddr`:
        - `r.RemoteAddr = "no-port"` (port yo'q) → hech qanday error, deterministic mapping
    - `TestIPHash_SkipsDeadBackends`:
        - 3 backend, `SetAlive(false)` backend 0, oldin `backend 0`'ga yo'naltirilgan IP endi boshqa backend'ga
    - `TestIPHash_AllDead` → `ErrNoAliveBackends`
    - `TestIPHash_Concurrent`:
        - 10 goroutine × 1000 Next() — `-race` clean

**Files:**

- Yaratiladi: `internal/balancer/iphash.go`, `internal/balancer/iphash_test.go`
- O'zgartiriladi: `internal/balancer/balancer.go`

**Acceptance:**

- `go test ./internal/balancer/... -race -cover` pass, coverage ≥ 85%
- `go vet`, lint toza

---

### T6 — Integration tests per algorithm

**Goal:** Har 4 algoritm real binary + 3 backend bilan E2E tekshirilsin. M2'ning
`test/integration/proxy_test.go`'siga parallel ravishda.

**Dependencies:** T3, T4, T5.

**Steps:**

1. Fayl `test/integration/balancers_test.go` yaratish. Build tag `//go:build integration`. Package
   `integration_test`. Har subtest alohida samo process ishga tushiradi (config farq qiladi).

   Subtest ro'yxati:
    - `TestLeastConn_AllBackendsReceiveTraffic` — 3 backend, 300 so'rov; hech bo'lmasa har backend ≥ 50 so'rov
      (LeastConn lokal backend'lar bir xil latency'da deyarli RR'ga teng)
    - `TestWeighted_RatioMatchesWeights` — weights `[1, 2, 3]`, 3000 so'rov; counts `[500±10%, 1000±10%,
      1500±10%]`
    - `TestIPHash_SameClientSameBackend` — 300 so'rov bir xil source port'dan (test Go HTTP client'i default
      bir xil LocalAddr'dan yuboradi); kutilgan — hamma so'rov bitta backend'ga

2. Reusable helper funksiyalar (faylning yuqorisida):
    - `startSamo(t *testing.T, configYAML string) (listenAddr string, stopFn func())` — tmp bin build, tmp cfg
      yozish, process ishga tushirish, readiness probe, `t.Cleanup`'da SIGTERM
    - `repoRoot(t *testing.T) string` — M2'dagi `buildCmd.Dir = "../.."` yondashuvidan farqli, reusable

   **Qayd:** agar `test/integration/proxy_test.go`'dagi (M2) helper'lar duplicatsiyaga olib kelsa, helper'larni
   yangi fayl `test/integration/helpers_test.go` ichiga ko'chirish **va** M2 faylini refactor qilish —
   **alohida task**. M3 scope'ida: yangi faylda o'z helper'larini yozish, duplicatsiya qabul.

3. Har subtest config YAML template:
   ```yaml
   server:
     listen: "%s"
   balancer: %s
   backends:
     - url: "%s"
       weight: %d
     - url: "%s"
       weight: %d
     - url: "%s"
       weight: %d
   telemetry:
     log:
       level: warn
       format: json
   ```

**Files:**

- Yaratiladi: `test/integration/balancers_test.go`

**Acceptance:**

- `make test-integration` lokal pass
- CI integration job yashil
- 3 marta ketma-ket run'da flaky emas

---

### T7 — Benchmark skeleton (vegeta)

**Goal:** `test/load/` — vegeta-based baseline benchmark + Makefile target.

**Dependencies:** T1–T6 (kod tayyor bo'lishi kerak — bench tayyor kod ustida yuradi).

**Steps:**

1. Fayl `test/load/targets.txt` yaratish. **Mazmuni aynan:**

   ```
   GET http://127.0.0.1:8080/
   ```

2. Fayl `test/load/README.md` yaratish. **Mazmuni aynan:**

   ```markdown
   # Samo — load test skeleton

   Minimal vegeta-based baseline. M3 skelet — kengaytirilgan stsenariylar keyingi milestone'larda.

   ## Talablar

   - Samo + 3 ta backend ishga tushgan bo'lsin. Eng oson yo'l:

         make demo-up

   - `vegeta` CLI (go install github.com/tsenart/vegeta/v12@latest)

   ## Ishga tushirish

       make load-test

   ## Parametrlar

   Default: 500 qps, 30 soniya, `GET /`. O'zgartirish:

       RATE=1000 DURATION=60s make load-test

   ## Natija

   `docs/benchmarks/m3.md` faylida baseline hujjatlashtirilgan. Har run natijasi stdout'ga va
   `test/load/results/` papkasiga yoziladi (gitignored).
   ```

3. Fayl `test/load/results/.gitkeep` yaratish. `.gitignore`'ga qatorlar qo'shish:
   ```
   test/load/results/*
   !test/load/results/.gitkeep
   ```

4. `Makefile`'ga target qo'shish (mavjud `demo-*` target'laridan keyin):

   ```makefile
   RATE      ?= 500
   DURATION  ?= 30s
   LOAD_OUT  := test/load/results/$(shell date -u +%Y%m%dT%H%M%SZ).txt

   load-test: ## Vegeta-based baseline benchmark (500 qps × 30s default)
   	@command -v vegeta >/dev/null || { echo "vegeta not installed: go install github.com/tsenart/vegeta/v12@latest"; exit 1; }
   	@mkdir -p test/load/results
   	@echo "Rate: $(RATE) qps, Duration: $(DURATION)"
   	@echo "Make sure 'make demo-up' is running."
   	vegeta attack \
   	  -rate=$(RATE) \
   	  -duration=$(DURATION) \
   	  -targets=test/load/targets.txt \
   	  | tee $(LOAD_OUT).bin \
   	  | vegeta report -type=text \
   	  | tee $(LOAD_OUT)
   ```

   `.PHONY` yangilanadi: `load-test` qo'shiladi.

5. Fayl `docs/benchmarks/m3.md` yaratish. **Template mazmuni:**

   ```markdown
   # M3 Baseline Benchmark

   > Birinchi baseline, M3 tugagan paytdagi holat. Maqsad — skelet ishlashi, raqam emas.

   ## Konfiguratsiya

   - Samo: M3 build (Docker Compose demo stack)
   - Backendlar: 3 × `hashicorp/http-echo` (local Docker network)
   - Balancer: `roundrobin`
   - Vegeta: `vegeta v12.x`
   - Rate: 500 qps
   - Duration: 30s
   - Klient: localhost loop (host == Samo)

   ## Hardware

   - <to'ldirilsin: Mac model, CPU, RAM>

   ## Natija

   ```
   <vegeta report to'liq matni bu yerga yozilsin>
   ```

   ## Izohlar

   - Lokal loop benchmark real production raqamlarini aks ettirmaydi
   - M5 Prometheus metrics va M5 tuned run real raqamlarni beradi
   - Post-M5 maqsad: 30k RPS (MVP-ROADMAP §6.1)
   ```

   **Eslatma:** Executor `make load-test` bir marta run qiladi, `<to'ldirilsin>` va `<vegeta report>` qismlarni
   haqiqiy natijalar bilan almashtiradi.

**Files:**

- Yaratiladi: `test/load/targets.txt`, `test/load/README.md`, `test/load/results/.gitkeep`,
  `docs/benchmarks/m3.md`
- O'zgartiriladi: `Makefile`, `.gitignore`

**Acceptance:**

- `make load-test` (demo up ekanida) 30 soniyada yakunlanadi, stdout'da vegeta report
- `docs/benchmarks/m3.md`'da to'ldirilgan natija (hardware + report)
- `git status` — faqat `m3.md` natijasi qaytgan (results/ gitignored)

---

### T8 — Example config + README

**Goal:** Config misoli algoritm variantlarini ko'rsatsin; README M3 checkbox yangi.

**Dependencies:** T3, T4, T5.

**Steps:**

1. `configs/example.yaml`'da balancer sharhi yangilanadi. M2 versiyasidagi:
   ```yaml
   # Balancing algoritmi. M2'da qo'llab-quvvatlanadi: roundrobin
   balancer: roundrobin
   ```
   Yangi:
   ```yaml
   # Balancing algoritmi. Qo'llab-quvvatlanadi: roundrobin, leastconn, weighted, iphash
   # - roundrobin: atomic counter, backend'lar orasida teng
   # - leastconn:  eng kam aktiv connection'li backend
   # - weighted:   smooth WRR, per-backend `weight` maydoniga qarab
   # - iphash:     r.RemoteAddr → backend (sticky)
   balancer: roundrobin
   ```

2. `README.md` yangilash:
    - "Hozirgi holat":
      ```markdown
      - [x] M3 — Balancer algorithms: leastconn, weighted, iphash + benchmark skeleton
      ```
    - "Reverse proxy (M2)" bo'limi nomini "Reverse proxy & balancers" ga o'zgartirish, matnni kengaytirish:
      ```markdown
      ## Reverse proxy & balancers

      Qo'llab-quvvatlanadigan algoritmlar:

      - `roundrobin` — atomic counter, teng taqsimlash (M2)
      - `leastconn` — eng kam aktiv connection (M3)
      - `weighted` — per-backend `weight` bo'yicha SWRR (M3)
      - `iphash` — `r.RemoteAddr` sticky mapping (M3)

      Konfiguratsiya namunasi: [`configs/example.yaml`](configs/example.yaml).
      `/healthz` lokal samo tomonidan javob beriladi. Barcha backend'lar ishlamasa — 503 + `Retry-After: 5`.
      ```
    - "Demo" bo'limi (agar mavjud bo'lsa) o'zgarmaydi
    - Yangi bo'lim "Load test" qo'shish (Test bo'limidan keyin):
      ```markdown
      ## Load test

      Minimal baseline (vegeta):

          make demo-up
          make load-test

      Batafsil: [`test/load/README.md`](test/load/README.md).
      ```

**Files:**

- O'zgartiriladi: `configs/example.yaml`, `README.md`

**Acceptance:**

- README render to'g'ri, link'lar ishlaydi
- `./bin/samo -config configs/example.yaml` ishga tushadi (sharhlar YAML'ga ta'sir qilmaydi)

---

## 4. Deliverables checklist

- [ ] **T1** Backend active conn counter + test
- [ ] **T2** Proxy handler Inc/Dec wire
- [ ] **T3** LeastConn (impl + factory + validation + test)
- [ ] **T4** Weighted RR (impl + factory + test)
- [ ] **T5** IP Hash (impl + factory + test)
- [ ] **T6** Integration test per algorithm
- [ ] **T7** Benchmark skeleton + `docs/benchmarks/m3.md` to'ldirilgan
- [ ] **T8** Example config + README yangilangan
- [ ] `make ci` lokal pass
- [ ] `make load-test` lokal run yakunlangan va hujjatlangan
- [ ] GitHub Actions CI yashil

---

## 5. Verification (end-to-end)

```bash
# 0. Clean CI
make clean
make ci

# 1. LeastConn smoke
cat > /tmp/samo-lc.yaml <<'YAML'
server:
  listen: ":8080"
balancer: leastconn
backends:
  - url: "http://127.0.0.1:10001"
  - url: "http://127.0.0.1:10002"
  - url: "http://127.0.0.1:10003"
telemetry:
  log: { level: warn, format: json }
YAML
# Demo stack yoki 3 ta lokal echo... (demo-up tavsiya)
make demo-up
./bin/samo -config /tmp/samo-lc.yaml &
# NB: demo-up samo'ni o'zi ishga tushiradi — bu yerda ikkinchi samo bo'lmaydi.
# Aslida: demo stack'dagi samo-ni o'z config bilan ishlatish uchun samo.yaml'ni
# o'zgartirish kerak. Soddalashtirish: 4 ta E2E config'ni demo stack bilan emas,
# compose-dan tashqari 3 ta echo server bilan tekshir (M2 verification kabi).

# 2. Weighted ratio
cat > /tmp/samo-wr.yaml <<'YAML'
server: { listen: ":8080" }
balancer: weighted
backends:
  - { url: "http://127.0.0.1:10001", weight: 1 }
  - { url: "http://127.0.0.1:10002", weight: 2 }
  - { url: "http://127.0.0.1:10003", weight: 3 }
telemetry: { log: { level: warn, format: json } }
YAML
./bin/samo -config /tmp/samo-wr.yaml &
sleep 1
for i in $(seq 1 6000); do curl -s http://127.0.0.1:8080/; done \
  | sort | uniq -c
# kutilgan (±5%):
#    1000 backend-10001
#    2000 backend-10002
#    3000 backend-10003
kill %1

# 3. IP Hash
cat > /tmp/samo-ih.yaml <<'YAML'
server: { listen: ":8080" }
balancer: iphash
backends:
  - { url: "http://127.0.0.1:10001" }
  - { url: "http://127.0.0.1:10002" }
  - { url: "http://127.0.0.1:10003" }
telemetry: { log: { level: warn, format: json } }
YAML
./bin/samo -config /tmp/samo-ih.yaml &
sleep 1
for i in $(seq 1 300); do curl -s http://127.0.0.1:8080/; done \
  | sort | uniq -c
# kutilgan: bitta backend — 300, qolganlar — 0 (bir xil client IP/port)
kill %1

# 4. Benchmark
make demo-down   # tozalash
make demo-up
make load-test
cat docs/benchmarks/m3.md   # natija yozilganini tekshirish
make demo-down
```

Agar barcha qadamlar kutilgan natija chiqarsa, **M3 Completed**.

---

## 6. Commit strategiyasi

Tavsiya qilingan ketma-ketlik:

| # | Subject                                                                   |
|---|---------------------------------------------------------------------------|
| 1 | `feat(backend): T1 active connection counter`                              |
| 2 | `feat(proxy): T2 track active connections per request`                     |
| 3 | `feat(balancer): T3 least connections algorithm`                           |
| 4 | `feat(balancer): T4 smooth weighted round robin`                           |
| 5 | `feat(balancer): T5 ip hash`                                               |
| 6 | `test(integration): T6 balancer algorithms end-to-end`                     |
| 7 | `test(load): T7 vegeta baseline skeleton`                                  |
| 8 | `docs: T8 document balancer options and load test flow`                    |

Bitta branch `m3-balancer-algorithms`, bitta PR main'ga. Squash yo'q.

---

## 7. Risks & escalation

| #  | Hodisa                                                                                             | Aksiya                                                         |
|----|----------------------------------------------------------------------------------------------------|----------------------------------------------------------------|
| R1 | SWRR counts tolerance (±5%) barqaror muvaffaqiyatsiz bo'lsa                                        | To'xtat, algoritm referens bilan taqqoslash so'ra              |
| R2 | LeastConn concurrent test flaky (atomic race natijada dedupe fail)                                 | To'xtat, timing'ni qayta ko'rib chiqish so'ra                  |
| R3 | IP Hash stickiness Go HTTP client'ning source port o'zgarishi sabab buzilsa                        | Kutilgan — test'da bitta `http.Client` (keep-alive) ishlatish; yana fail bo'lsa xabar qil |
| R4 | `vegeta` CLI mavjud bo'lmasa                                                                       | `make load-test` aniq error beradi; executor o'rnatishni so'rashi mumkin |
| R5 | Active conn tracking proxy test'ni flaky qilsa                                                     | Timing'ni qaytadan ko'rib chiqishni so'ra                      |
| R6 | M2 regress — `roundrobin` distribution test endi fail bo'lsa                                       | To'xtat, counter tracking ta'siri haqida xabar qil             |
| R7 | Plan'da yozilmagan fayl yoki config maydon kerak bo'lsa                                            | To'xtat, plan update so'ra                                     |
| R8 | Coverage target (≥85% balancer, ≥80% backend/proxy) 5%'dan ko'p past                               | Qaysi joy test'siz ekanligini xabar qil                        |
| R9 | `make load-test` natija 500 qps'ga yetmasa (lokal Mac bog'liq)                                     | Kutilgan — raqam M3 acceptance emas; natijani baribir hujjatla |

**Executor o'zicha qaror qabul qilmaydi.** Noaniqlik — to'xtash sababi.

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — loyiha konteksti
- [`docs/DESIGN.md §4.4`](../../DESIGN.md) — Balancer interfeys
- [`docs/MVP-ROADMAP.md §4 M3`](../../MVP-ROADMAP.md), §5.1–5.2 — acceptance
- [`m2-reverse-proxy-core.md`](m2-reverse-proxy-core.md) — Backend/Pool va factory pattern
- Nginx smooth WRR — https://nginx.org/en/docs/http/ngx_http_upstream_module.html#server
- SWRR algoritm tushuntirish — https://www.tenable.com/blog/understanding-smooth-weighted-round-robin
- Vegeta CLI — https://github.com/tsenart/vegeta
- FNV-1a — https://pkg.go.dev/hash/fnv
