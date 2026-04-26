# Samo — Architecture Design

> **Status:** Draft v0.1 — 2026-04-21
> **Owner:** Bakhrom
> **Scope:** MVP (Oy 1-5) arxitekturasi, post-MVP kengayish nuqtalari bilan
> **Bog'liq hujjatlar:** [`MVP-ROADMAP.md`](MVP-ROADMAP.md), `CLAUDE.md`

---

## 1. Overview

Samo — Go tilida yozilgan L7 HTTP reverse proxy / load balancer. Client'dan so'rov qabul qiladi, middleware chain orqali o'tkazadi, load balancing algoritmi bilan backend tanlaydi va so'rovni forward qiladi. Health check backend holatini kuzatadi, metrics/log hamma qatlamdan yig'iladi.

**Core qiymat:** plugin/middleware arxitekturasi birinchi kundan — keyinchalik API Gateway va WAF feature'lari middleware sifatida qo'shiladi, core o'zgartirilmaydi.

---

## 2. Design goals & non-goals

### Goals
- **Correctness first:** edge case'lar (slow client, backend timeout, partial write) to'g'ri hal qilinsin
- **Observability from day 1:** log/metric har qatlamda
- **Extensible via middleware:** Samo core + middleware chain = barcha advanced feature'lar shunga joylashadi
- **Zero-downtime ops:** graceful shutdown, config hot reload
- **Idiomatic Go:** `net/http`, `context`, interfaces — minimal dependency

### Non-goals (MVP'da)
- Nginx/Envoy performance paritet — MVP'da 30k RPS yetarli, optimizatsiya keyinroq
- HTTP/3, QUIC
- L4 (TCP) balancing
- Service discovery (Consul, etcd integration) — static config'dan boshlaymiz
- Distributed coordination (cluster mode) — single-node
- Admin UI / dashboard — keyin API Gateway bosqichida

---

## 3. High-level architecture

```
                  ┌──────────────────────────────────────────┐
                  │                  Samo                    │
                  │                                          │
  client ──TLS──▶ │  Listener ─▶ Router ─▶ Middleware chain  │
                  │                               │          │
                  │                               ▼          │
                  │                          Balancer        │
                  │                               │          │
                  │                               ▼          │
                  │                       Backend pool ◀──── │◀── Health checker
                  │                               │          │
                  │                               ▼          │
                  │                           HTTP client ───┼──▶ backend
                  │                                          │
                  │  Config manager ─┬──▶ (reload)           │
                  │                  │                       │
                  │  Telemetry ◀─────┴── metrics/logs/trace  │
                  └──────────────────────────────────────────┘
                                     │
                                     ▼
                               Prometheus / stdout
```

---

## 4. Komponentlar

### 4.1 Listener (`internal/server/`)
- `net/http.Server` — HTTP/1.1 (MVP), TLS termination
- Timeouts: `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` — config'dan
- Graceful shutdown: `Server.Shutdown(ctx)` aktiv so'rovlarni yakunlaydi

### 4.2 Router (`internal/router/`)
- MVP'da sodda: bitta "default" route → bitta backend pool
- Post-MVP: host/path-based routing (`api.example.com/v1/*` → pool A)
- Interface'ga asoslangan — keyin kengaytirish oson

### 4.3 Middleware chain (`internal/middleware/`)

Har middleware — `func(http.Handler) http.Handler` shaklida (idiomatic Go).

```go
type Middleware func(next http.Handler) http.Handler
```

Chain config tartibida tuziladi:

```
Listener → logging → metrics → recovery → [user middlewares] → proxy → backend
```

MVP'da: `logging`, `metrics`, `recovery`.
Post-MVP: `auth`, `ratelimit`, `waf`, `transform` — hammasi shu interfeysga mos.

**Konfiguratsiya:** YAML'da middleware ro'yxati tartibi bo'yicha yuklanadi.

### 4.4 Balancer (`internal/balancer/`)

```go
type Balancer interface {
    Next(r *http.Request, pool *Pool) (*Backend, error)
    Name() string
}
```

MVP implementations:
- `roundrobin.go` — atomic counter
- `leastconn.go` — backend'lardagi aktiv conn counter
- `weighted.go` (stretch) — weighted RR
- `iphash.go` (stretch) — `X-Forwarded-For` yoki `RemoteAddr` hash

Config'da algoritm tanlanadi:
```yaml
balancer: leastconn
```

### 4.5 Backend pool (`internal/backend/`)

```go
type Backend struct {
    URL         *url.URL
    Weight      int
    alive       atomic.Bool
    activeConns atomic.Int64
    proxy       *httputil.ReverseProxy
}

type Pool struct {
    backends []*Backend
    mu       sync.RWMutex  // faqat config reload uchun
}
```

- Har `Backend` — o'z `httputil.ReverseProxy` instance'i (transport tuning uchun)
- Aktiv conn — atomic, lock-free hot path
- Pool list — RWMutex, faqat config reload'da yoziladi

### 4.6 Health checker (`internal/health/`)

- **Active:** har backend uchun goroutine, interval'da HTTP GET; N consecutive fail → `alive = false`; M consecutive pass → `alive = true`
- **Passive:** moving window'da error rate; threshold oshsa → quarantine
- Balancer `Next()`'da faqat `alive == true` backend'lar tanlanadi

```go
type Checker interface {
    Start(ctx context.Context, pool *Pool)
    Stop()
}
```

### 4.7 Config reload (`internal/config/`, `internal/runtime/`, `internal/reload/`)

- YAML loader (`koanf`) startup va SIGHUP paytida bir xil validation yo'lidan o'tadi.
- Hot reload: SIGHUP → config qayta o'qiladi → validation → yangi pool/balancer/checker quriladi → `runtime.Runtime` atomic revision swap qiladi.
- Proxy har so'rov boshida current revision balancer'ini oladi; in-flight so'rovlar eski revision'da yakunlanadi.
- Reloadable: `backends`, `balancer`, `health.*`, `telemetry.log.level`, `server.tls.cert_file`/`key_file`.
- Non-reloadable: `server.listen`, timeout'lar, `server.tls.enabled`, `server.tls.min_version`, `telemetry.log.format`, `telemetry.metrics.*`; warning bilan ignor qilinadi.
- TLS cert reload `tls.Config.GetCertificate` callback va atomic cert pointer orqali ishlaydi.

```yaml
# configs/example.yaml
server:
  listen: ":8443"
  tls:
    cert: /etc/samo/cert.pem
    key:  /etc/samo/key.pem

balancer: leastconn

backends:
  - url: http://10.0.0.1:8080
    weight: 1
  - url: http://10.0.0.2:8080
    weight: 2

health:
  active:
    path: /healthz
    interval: 5s
    timeout: 2s
    healthy_threshold: 2
    unhealthy_threshold: 3

middlewares:
  - logging
  - metrics
  - recovery

telemetry:
  metrics:
    path: /metrics
  log:
    level: info
    format: json
```

### 4.8 Telemetry (`internal/telemetry/`)

- **Logging:** `log/slog`; `slog.LevelVar` orqali log level runtime'da hot reload qilinadi.
- **Metrics:** `prometheus/client_golang`; `/metrics` asosiy listener'da `/healthz` yonida.
- **Tracing:** post-MVP (`go.opentelemetry.io/otel`)

M5 pinned metrikalar:
- `samo_requests_total{backend,method,status}` — counter
- `samo_request_duration_seconds{backend,method}` — histogram
- `samo_backend_up{backend}` — gauge (0/1)
- `samo_active_connections{backend}` — gauge
- `samo_healthcheck_total{backend,result}` — counter
- `samo_healthcheck_duration_seconds{backend}` — histogram
- `samo_config_reload_total{status}` — counter (success/fail)
- `samo_passive_ejections_total{backend}` — counter
- `samo_build_info{version}` — gauge

---

## 5. Request lifecycle

```
1. client → TLS handshake (Listener)
2. http.Server request object yaratadi → middleware chain'ga uzatadi
3. logging middleware: request ID generate, start time capture
4. metrics middleware: active conn +1, request counter
5. recovery middleware: panic bo'lsa 502 qaytaradi, log'ga yozadi
6. proxy handler:
   a. Balancer.Next(req, pool) → Backend tanlanadi
   b. Backend alive emas bo'lsa → keyingi backend
   c. Backend.proxy.ServeHTTP(w, r) → httputil.ReverseProxy
   d. Backend request forward qiladi, response stream qaytaradi
7. response client'ga stream qilinadi
8. Middleware chain teskari tartibda: metrics (latency histogram), logging (status, duration)
```

**Xato stsenariylari:**
- Balancer hech qaysi alive backend topmasa → 503
- Backend timeout → 504 (retry post-MVP)
- Backend 5xx → passive health check counter oshiriladi
- Panic → 502 + log (recovery middleware)

---

## 6. Concurrency model

- **Listener:** `http.Server` goroutine-per-connection (Go standard)
- **Balancer hot path:** atomic (RR counter, leastconn compare) — lock yo'q
- **Pool read:** `sync.RWMutex` — `RLock` hot path'da (minimal overhead)
- **Pool write:** `Lock` faqat config reload paytida
- **Health check:** har backend uchun alohida goroutine, `context.Context` orqali cancel
- **Metrics:** `prometheus/client_golang` ichida thread-safe

**Race condition'lardan himoya:**
- CI'da `go test -race ./...` majburiy
- Config reload atomic swap (pointer o'zgartirish)
- Backend `alive` — `atomic.Bool`

---

## 7. Extensibility — plugin/middleware arxitekturasi

**Maqsad:** API Gateway va WAF feature'lari core'ga tegmay qo'shilsin.

**Yondashuv:** standard `http.Handler` middleware pattern (idiomatic Go, plugin framework shart emas).

```go
// internal/middleware/registry.go
type Factory func(cfg map[string]any) (Middleware, error)

var registry = map[string]Factory{}

func Register(name string, f Factory) { registry[name] = f }
func Build(name string, cfg map[string]any) (Middleware, error) { ... }
```

Har middleware o'zini `init()`'da ro'yxatga oladi:

```go
// internal/middleware/ratelimit/ratelimit.go
func init() {
    middleware.Register("ratelimit", New)
}
```

Config'da:

```yaml
middlewares:
  - name: ratelimit
    config:
      rps: 100
      burst: 200
```

**Afzalligi:** Go'ning dynamic plugin (`plugin` package) ishlatilmaydi — compile-time linking, oddiy, cross-platform.

---

## 8. Xato qaytarish va fallback

| Stsenariy | Javob | Log | Metric |
|---|---|---|---|
| Hech qaysi alive backend | 503 + `Retry-After: 5` | warn | `requests_total{status="503"}` |
| Backend connect timeout | 504 | warn | `backend_connect_errors_total` |
| Backend read timeout | 504 | warn | `backend_read_errors_total` |
| Backend 5xx | 5xx stream qilinadi | info | passive counter oshadi |
| Panic in middleware | 502 | error + stack | `panic_total` |
| Config reload fail | eski config ishlaydi | error | `config_reload_total{status="fail"}` |

---

## 9. Security considerations (MVP darajasida)

- **TLS:** faqat 1.2+ (1.3 default), zaif cipher suite'lar o'chirilgan
- **Headers:** `X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto` — append/set (spoofing'dan himoya — trusted proxy list post-MVP)
- **Request size limits:** `MaxHeaderBytes`, body size limit middleware (post-MVP)
- **Slow client:** `ReadTimeout`, `IdleTimeout` — config'dan
- **Admin endpoint:** `/metrics` — faqat internal network'ga bind qilish tavsiya (config'da alohida listener)

WAF-level himoya — alohida bosqichda (post-API-Gateway).

---

## 10. Deployment (MVP)

- **Binary:** `go build -o samo ./cmd/samo`
- **Docker:** `Dockerfile` (scratch yoki distroless base); multi-stage build
- **Demo:** `docker-compose.yaml` — Samo + 2 ta backend (sodda echo server)
- **K8s/Helm:** post-MVP (portfolio uchun optional)

---

## 11. Repo layout (CLAUDE.md'ga havola)

To'liq struktura `CLAUDE.md` §"Repo struktura" bo'limida. Qisqa:

```
cmd/samo/            - main
internal/
  server/            - Listener
  router/            - Router
  middleware/        - Middleware chain + registry
    logging/
    metrics/
    recovery/
  balancer/          - RR, LeastConn, WRR, IPHash
  backend/           - Pool, Backend
  health/            - Active + passive checkers
  config/            - YAML loader + hot reload
  telemetry/         - slog, prometheus, (otel post-MVP)
pkg/                 - public API (keyin kerak bo'lsa)
configs/             - example.yaml
deployments/docker/  - Dockerfile, docker-compose
test/integration/
test/load/
docs/                - MVP-ROADMAP.md, DESIGN.md, adr/, benchmarks/
```

---

## 12. Open questions

Quyidagilar alohida ADR'larda hal qilinadi:

1. **HTTP library:** `net/http` vs `fasthttp` — ADR-0002
2. **Config loader:** `koanf` vs `viper` — ADR-0003
3. **Middleware registry vs explicit list:** compile-time vs config-driven — ADR-0001
4. **Request ID format:** UUID v4 vs ULID vs short random — ADR-0004 (keyinroq)
5. **Backend connection pooling:** bir `Transport` hamma backend'larga vs har backend alohida — benchmark natijalariga qarab

---

## 13. O'zgartirish tarixi

| Sana | Versiya | Muallif | Izoh |
|---|---|---|---|
| 2026-04-21 | 0.1 | Bakhrom | Dastlabki draft — MVP uchun high-level arch |
