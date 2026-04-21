# Samo MVP Roadmap & Scope

> **Status:** Draft v0.1 — 2026-04-21 \
> **Owner:** Bakhrom \
> **Muddat:** Oy 1-5 (MVP) · Diplom himoyasi — Oy 12

---

## 1. Maqsad va kontekst

Samo — Go tilida yozilayotgan L7 HTTP load balancer. Ushbu hujjat **MVP (Minimum Viable Product)** bosqichining aniq scope'ini, deliverables'ini, acceptance criteria va risklarni qamrab oladi.

**Nima uchun kerak:**

- **Scope creep**'dan himoya — MVP'ga nima kiradi va nima kirmaydi, oldindan yozilgan
- **Diplom rahbari** bilan muhokama uchun tayanch hujjat
- **Keyingi design doc'lar** (`DESIGN.md`, ADR'lar) uchun asos
- **Vaqtni baholash** — har milestone aniq deliverables bilan belgilangan

**Loyiha konteksti:** `CLAUDE.md` (12 oylik umumiy plan, tech choices, repo struktura). Bu hujjat `CLAUDE.md`'ni to'ldiradi — takrorlamaydi.

---

## 2. MVP ta'rifi (Definition of Done)

MVP **tayyor** deb sanaladi, agar quyidagi mezonlar birgalikda bajarilsa:

1. **Funksional:** Samo binary 2+ backend'li config bilan ishlaydi, har 4 load balancing algoritmidan **kamida 2 tasi** ishlab turadi (RR + Least Conn — majburiy)
2. **Reliability:** active health check orqali o'chgan backend avtomatik rotatsiyadan olib tashlanadi; graceful shutdown in-flight so'rovlarni yakunlaydi
3. **Security:** TLS termination ishlaydi (TLS 1.2+ server-side)
4. **Observability:** Prometheus `/metrics` endpoint'ida asosiy metrikalar chiqadi (RPS, latency histogram, backend health), structured log (`slog`) ishlaydi
5. **Quality:** `go test -race ./...` pass; package-level unit test coverage ≥ 70%; integration test'lar kritik yo'llarni qamrab oladi
6. **Ops:** binary `Makefile` orqali build qilinadi; GitHub Actions CI (lint + test + build) yashil; bitta namunaviy `configs/example.yaml` bor
7. **Benchmark:** M5 oxirida **1 ta load test stsenariy** o'tkazilgan, natijalar `docs/benchmarks/`'da

---

## 3. Scope

### 3.1 In-scope (MVP)

| Feature | Tavsif |
|---|---|
| HTTP/1.1 reverse proxy | `net/http` ustida, transport tuning |
| Round Robin balancer | Thread-safe, backend ro'yxati config'dan |
| Least Connections balancer | Atomic counter bilan active conn tracking |
| Active health check | HTTP probe (GET /healthz), interval config'dan |
| Passive health check | Error rate threshold → backend quarantine |
| TLS termination | Server-side, cert/key fayl yo'llaridan |
| Graceful shutdown | SIGTERM → drain → exit |
| Config loader | YAML (`koanf`) |
| Config hot reload | SIGHUP yoki fsnotify (M5'da) |
| Structured logging | `log/slog`, JSON output |
| Prometheus metrics | `/metrics` endpoint, asosiy counter/histogram |
| Unit + integration test | Unit har package uchun; integration alohida tag bilan |
| Namunaviy config | `configs/example.yaml` |
| CI pipeline | GitHub Actions: lint + test + build |

**Stretch (agar vaqt bo'lsa):**

- Weighted Round Robin
- IP Hash balancer

### 3.2 Out-of-scope (post-MVP)

Quyidagilar **MVP'ga kirmaydi** — Oy 6+ da ko'rib chiqiladi:

- HTTP/2 support
- WebSocket proxying
- Circuit breaker
- Retry + timeout policy (asosiy timeout'lardan tashqari)
- Sticky session
- OpenTelemetry tracing
- Grafana dashboards (MVP'da faqat raw metrics)
- mTLS
- SNI-based routing
- API Gateway layer (JWT, rate limit, admin API)
- WAF
- SMPP-aware routing (diplom novelty — M10+ da)
- Helm chart, production K8s manifests

---

## 4. Milestones

### M1 — Foundation (Oy 1)

**Deliverables:**
- Repo skeleton (`cmd/samo/`, `internal/`, `configs/`, `Makefile`, `go.mod`)
- GitHub Actions CI (lint: `golangci-lint`, test, build)
- Config loader skeleton (YAML parsing)
- Structured logging (`slog` JSON handler, level config'dan)
- Sodda HTTP listener (`:8080` → `/healthz` 200 OK)
- README.md (build va run ko'rsatmalari)

**Acceptance:** `make build && ./bin/samo -config configs/example.yaml` ishlaydi, `curl /healthz` `200 OK` qaytaradi; CI yashil.

### M2 — Reverse proxy core (Oy 2)

**Deliverables:**
- `internal/proxy/` — `httputil.ReverseProxy` ustiga sodda wrapper
- `internal/balancer/` interface + Round Robin implementation
- `internal/backend/` — backend pool, thread-safe
- Unit test'lar (proxy, balancer, backend pool)

**Acceptance:** 3 ta backend bilan config'da Samo ishlayapti, so'rovlar teng taqsimlanadi (`go test -race` pass).

### M3 — Balancer algoritmlar (Oy 3)

**Deliverables:**
- Least Connections (majburiy)
- Weighted Round Robin (stretch)
- IP Hash (stretch)
- Benchmark skelet (`test/load/`) — 1 ta vegeta yoki k6 script

**Acceptance:** har algoritm uchun unit test; algoritmlar config orqali tanlanadi; benchmark skript ishlaydi.

### M4 — Health check + TLS (Oy 4)

**Deliverables:**
- Active health check (HTTP probe, interval/timeout config'dan)
- Passive health check (error rate threshold → quarantine)
- TLS termination (cert/key fayllar orqali)
- Graceful shutdown (SIGTERM handling, in-flight request drain)

**Acceptance:** backend'ni qo'lda o'chirganda Samo uni rotatsiyadan olib tashlaydi va qaytarganda qaytaradi; HTTPS endpoint ishlaydi; `kill -TERM` aktiv so'rovlarni yakunlaydi.

### M5 — Observability + hot reload (Oy 5)

**Deliverables:**
- Prometheus metrics (`/metrics`): RPS counter, latency histogram, backend up/down gauge, active conn gauge
- Config hot reload (SIGHUP yoki fsnotify)
- Integration test suite (proxy → backend → health check → config reload)
- Birinchi benchmark natijalari (`docs/benchmarks/m5.md`)

**Acceptance:** `curl /metrics` da asosiy metrikalar; config o'zgarsa restart'siz yangilanadi; benchmark hujjatlashtirilgan.

---

## 5. Feature list & acceptance criteria

Har feature uchun uch qatlam mezon: **Funksional**, **Test**, **Observability**.

### 5.1 Round Robin balancer
- **Funksional:** N ta backend o'rtasida teng taqsimlash; backend quarantine'da bo'lsa o'tkazib yuborish
- **Test:** unit test coverage ≥ 80%; `go test -race` pass; 3 backend bilan 10k so'rov yuborilsa, har biriga ~3333 tushishi
- **Observability:** har request uchun `backend=<addr>` log field; backend tanlash count metric

### 5.2 Least Connections balancer
- **Funksional:** eng kam aktiv connection'li backend tanlanadi; atomic counter orqali
- **Test:** unit test + concurrent request test (`-race`)
- **Observability:** backend'larning aktiv connection gauge metric

### 5.3 Active health check
- **Funksional:** har backend uchun HTTP GET (config'dagi path) interval'da; 3 ketma-ket fail → quarantine; 2 ketma-ket pass → qaytarish
- **Test:** mock backend bilan state transition test; edge case: timeout, 5xx, network error
- **Observability:** `backend_up{addr}` gauge; health check latency histogram

### 5.4 Passive health check
- **Funksional:** moving window'da error rate > threshold → quarantine; backoff bilan qaytarish
- **Test:** error injection bilan threshold trigger; false positive test
- **Observability:** quarantine event log; error rate gauge

### 5.5 TLS termination
- **Funksional:** `crypto/tls`, TLS 1.2+; cert/key fayl yo'llaridan; reload SIGHUP'da
- **Test:** cert bilan handshake test; expired cert edge case
- **Observability:** TLS handshake error counter

### 5.6 Graceful shutdown
- **Funksional:** SIGTERM → yangi connection qabul qilmaydi, aktiv so'rovlarni yakunlaydi (timeout'gacha), keyin exit
- **Test:** integration test — shutdown paytida request yakunlanishi kerak
- **Observability:** shutdown event log (timestamp, drain duration)

### 5.7 Config hot reload
- **Funksional:** SIGHUP yoki file change → config qayta yuklanadi; validation fail bo'lsa eski config'da qoladi
- **Test:** integration test — eski→yangi backend list, aktiv connection'larga ta'sir qilmaslik
- **Observability:** reload event log, reload error counter

### 5.8 Prometheus metrics
- **Funksional:** `/metrics` endpoint'da: `samo_requests_total{backend,status}`, `samo_request_duration_seconds`, `samo_backend_up`, `samo_active_connections`
- **Test:** integration test — metric'lar paydo bo'lishi va o'sishi
- **Observability:** metric'larning o'zi observability

### 5.9 Structured logging
- **Funksional:** `slog` JSON handler; level config'dan; har request uchun request ID, backend, status, duration
- **Test:** log output format test; level filter test
- **Observability:** log volume — sampling post-MVP'da

---

## 6. Benchmark va test maqsadlari

### 6.1 MVP bitirish raqamlari (M5 oxirida)

| Metric | Maqsad | Eslatma |
|---|---|---|
| RPS (single node, 8 core) | ≥ 30,000 | static backend (204 No Content); to'liq 50-80k post-MVP |
| P99 latency | < 10ms | backend latency tashqari; < 5ms post-MVP |
| Memory | 1 soat stabil | `pprof` bilan leak tekshiruvi |
| CPU (50% RPS maqsadida) | < 4 core | ortiqcha bo'lsa — profiling talab |

### 6.2 Test piramidasi

- **Unit test:** har package uchun, coverage ≥ 70% (muhim package'lar — ≥ 80%)
- **Integration test:** `test/integration/` — `//go:build integration` bilan alohida, real binary smoke uchun:
  - proxy → backend round-trip
  - health check state transition
  - config hot reload
  - graceful shutdown
- **Load test:** `test/load/` — 1 ta baseline stsenariy (vegeta yoki k6); natija `docs/benchmarks/m5.md`

### 6.3 CI gates

- `golangci-lint` — PR bloklaydi
- `go test -race ./...` — PR bloklaydi
- Coverage report — PR'ga comment (bloklamaydi, trend kuzatiladi)

---

## 7. Risklar va fallback

| # | Risk | Ehtimollik | Ta'sir | Fallback |
|---|---|---|---|---|
| R1 | `net/http` performance 30k RPS'ga yetmaydi | O'rta | Yuqori | ADR yozib `fasthttp`'ga o'tish yoki `net/http` tuning (GOMAXPROCS, transport pool); post-MVP'da baholash |
| R2 | Config hot reload race condition | Yuqori | O'rta | M5'dan M6'ga siljitish; MVP'da faqat SIGHUP-restart (jarayonni qayta ishga tushirish) |
| R3 | Diplom rahbari scope'ni o'zgartirsa (masalan: SMPP'ni olib tashlash) | O'rta | O'rta | SMPP-aware routing MVP'da emas — ta'sir kam; boshqa akademik novelty: cost-aware routing |
| R4 | Vaqt yetmaslik (asosiy ish + universitet) | Yuqori | Yuqori | M3'da faqat RR + Least Conn; WRR/IPHash post-MVP; M5 metrics minimal set |
| R5 | TLS edge case'lar (SNI, mTLS, TLS 1.3 quirks) | Past | O'rta | MVP'da faqat TLS 1.2+ server-side; SNI/mTLS post-MVP |
| R6 | Passive health false positive (traffic spike → quarantine) | O'rta | O'rta | Moving window + minimum sample threshold; agar murakkab bo'lsa M5'da passive'ni olib tashlab M6'ga siljitish |
| R7 | Benchmark infrastruktura yo'q (uy Mac) | Yuqori | Past | Hetzner'da kichik server ijaraga olish (M5'da 1-2 kun); yoki GitHub runner'da baseline |
| R8 | Akademik yozma qism MVP bilan parallel bormaslik | O'rta | Yuqori | Har milestone oxirida 2-3 sahifa yozma (adabiyot sharhi, dizayn qismi); oxirda to'plab kompilyatsiya qilish |

---

## 8. Keyingi hujjatlar

Bu hujjat tasdiqlangach, quyidagilar yoziladi:

1. `docs/DESIGN.md` — umumiy arxitektura: komponentlar, data flow, sequence diagrams
2. `docs/adr/0001-plugin-middleware-architecture.md` — middleware chain va plugin interfeys
3. `docs/adr/0002-http-library-choice.md` — `net/http` vs `fasthttp` tanlov
4. `docs/adr/0003-config-format-and-loader.md` — YAML + `koanf`/`viper`

---

## 9. O'zgartirish tarixi

| Sana | Versiya | Muallif | Izoh |
|---|---|---|---|
| 2026-04-21 | 0.1 | Bakhrom | Dastlabki draft |
