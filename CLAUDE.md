# Samo — L7 Load Balancer

> Diplom ishi + portfolio + potensial product. Go tilida yozilgan L7 HTTP load balancer.

---

## Muallif konteksti

- **Ism:** Bakhrom
- **Joylashuv:** Uzbekistan
- **Stack:** Go (Golang), 4+ yil production tajriba
- **Domen:** Backend engineering — SMS gateway (SMPP, Kafka), Kubernetes (Hetzner + on-prem), Oracle/PostgreSQL
- **Infrastruktura:** Hetzner + on-premise K8s, SMPP gateway'lar, O'zbekiston gov/fintech ecosystem (IMV, YBX, e-imzo,
  YATM)
- **Preferensiyalar:**
    - Asosan Go'da kodlaydi
    - Qisqa, amaliy javoblarni afzal ko'radi — key points, ortiqcha gap yo'q
    - Muloqot tili: O'zbek (texnik terminlar inglizcha qoladi)

---

## Loyiha maqsadlari (muhimlik tartibida)

1. **Universitet diplom ishi** — asosiy maqsad
2. **Portfolio** — senior/staff engineer darajasiga portfolio
3. **Interview tayyorgarligi** — network, distributed systems bilimlarini chuqurlashtirish
4. **Potensial product** — agar bozorga chiqarish mumkin bo'lsa

---

## Brand

- **Product nomi:** `samo` (O'zbekcha — "osmon")
- **Brand (umbrella):** `techguru`
- **Domen:** `samo.techguru.uz`
- **GitHub:** `github.com/techgurulabs/samo`

---

## Technical scope (12 oylik plan)

### Bosqich 1: L7 Load Balancer core (Oy 1-7)

**MVP features (Oy 3-5):**

- HTTP/1.1 reverse proxy
- Load balancing algoritmlar:
    - Round Robin
    - Weighted Round Robin
    - Least Connections
    - IP Hash
- Active health check (HTTP probe)
- Passive health check (error rate threshold)
- TLS termination
- Graceful shutdown + config hot reload
- Structured logging (slog)
- Prometheus metrics

**Advanced (Oy 6-7):**

- HTTP/2 support
- WebSocket proxying
- Circuit breaker
- Retry + timeout logic
- Sticky session
- OpenTelemetry tracing
- Grafana dashboards

### Bosqich 2: API Gateway qatlami (Oy 8-9)

- JWT / API key authentication
- Rate limiting (token bucket, Redis backend)
- Request/response transformation
- Admin API (REST)
- Oddiy dashboard (React yoki htmx)

### Bosqich 3: Real use-case + diplom (Oy 10-12)

- SMS gateway integratsiya demo (Uztelecom, Beeline, Ucell orasida routing)
- Benchmark: Nginx, HAProxy, Traefik bilan taqqoslash
- Chaos testing
- Diplom yozma qismi + himoya

### Keyingi bosqich (diplomdan keyin): WAF

- OWASP Top 10 protection
- ModSecurity CRS yoki Coraza integration
- Bot detection
- Geo-blocking

---

## Arxitektura prinsiplari

### Birinchi kundan o'ylash kerak:

- **Plugin/middleware arxitekturasi** — API Gateway va WAF feature'lari plugin sifatida qo'shiladi
- **Config format:** YAML, deklarativ
- **Hot reload:** SIGHUP yoki fsnotify — restartsiz
- **Observability:** metrics, tracing, structured logging — MVPdan boshlab
- **Clean architecture:** qatlamlar aniq ajratilgan (net → proxy → middleware → backend)

### Go'da performance maqsadlari:

- 50,000-80,000 RPS (Nginx'ning ~70%)
- P99 latency < 5ms (backend latency tashqari)
- Memory: stabil, leak yo'q

### Tanlovlar:

- **HTTP library:** `net/http` (standard) — edge case'larga bardosh
- **HTTP/2:** `golang.org/x/net/http2`
- **TLS:** `crypto/tls`
- **Config:** `koanf` yoki `viper`
- **Logging:** `log/slog` (standard)
- **Metrics:** `prometheus/client_golang`
- **Tracing:** `go.opentelemetry.io/otel`

---

## Repo struktura (taklif)

```
samo/
├── cmd/
│   └── samo/                  # main binary
├── internal/
│   ├── config/                # config loader, hot reload
│   ├── proxy/                 # reverse proxy core
│   ├── balancer/              # LB algorithms
│   │   ├── roundrobin.go
│   │   ├── leastconn.go
│   │   ├── iphash.go
│   │   └── weighted.go
│   ├── health/                # health checks
│   ├── middleware/            # plugin system
│   │   ├── auth/
│   │   ├── ratelimit/
│   │   └── logging/
│   ├── backend/               # backend pool management
│   ├── telemetry/             # metrics, tracing, logging
│   └── admin/                 # admin API
├── pkg/                       # public API (agar kerak bo'lsa)
├── configs/                   # example configs
├── deployments/
│   ├── docker/
│   ├── kubernetes/
│   └── helm/
├── docs/
│   ├── ARCHITECTURE.md
│   ├── adr/                   # Architecture Decision Records
│   └── benchmarks/
├── test/
│   ├── integration/
│   └── load/
├── .github/workflows/
├── Makefile
├── README.md
├── CLAUDE.md                  # ushbu fayl
└── go.mod
```

---

## Diplom ishi akademik ramka

**Taklif etilgan mavzu:**
"O'zbekiston telekommunikatsiya infratuzilmasi uchun Go tilida yuqori unumdorlikli L7 Load Balancer va API Gateway
yechimini ishlab chiqish"

**Akademik hissa (novelty):**

- SMPP-aware load balancing (TPS va session state'ga qarab routing)
- O'zbekiston telekom operatorlari uchun cost-aware routing algoritmi
- Mavjud yechimlar bilan benchmark taqqoslash

**Deliverables:**

- Ishlaydigan tizim (GitHub)
- Benchmark natijalari
- Real use-case demo
- Yozma qism (adabiyot sharhi, dizayn, implementatsiya, xulosa)

---

## Hozirgi status

- [x] GitHub remote (`github.com/techgurulabs/samo`) biriktirilgan
- [ ] Domen `samo.techguru.uz` sozlanmagan
- [x] Boshlang'ich design hujjatlari yozilgan (`docs/DESIGN.md`, `docs/MVP-ROADMAP.md`, ADR'lar)
- [x] Repo yaratilgan
- [ ] Diplom rahbari bilan mavzu tasdiqlanmagan

**Birinchi qadamlar:**

1. M1 — Foundation implementatsiyasini boshlash
2. GitHub Actions CI skeletini repo ichida tayyorlash
3. Remote push'dan keyin haqiqiy GitHub Actions run'ini tekshirish
4. Diplom rahbari bilan mavzuni tasdiqlash
5. Domen va deploy tayyorgarligini keyingi bosqichda qilish

---

## Muloqot qoidalari (Claude Code uchun)

- **Til:** Javoblar O'zbek tilida, texnik terminlar inglizcha
- **Stil:** Qisqa, amaliy — key points, ortiqcha gap yo'q
- **Kod standarti:** Go idiomatic, `gofmt`, `golangci-lint` pass qilsin
- **Test:** har bir package uchun unit test, kritik yo'llar uchun integration test
- **Commit:** conventional commits (`feat:`, `fix:`, `refactor:`, `test:`, `docs:`)
- **Arxitektura qarorlari:** katta o'zgarishlar uchun ADR (`docs/adr/NNNN-title.md`)

---

## Qochish kerak bo'lgan xatolar

- Oldindan optimizatsiya qilmaslik — to'g'ri ishlasin, keyin tezlashtir
- Plugin arxitekturasini keyinroq qoldirmaslik — birinchi kundan
- Feature scope'ni kengaytirmaslik — MVP aniq belgilangan
- Nginx'ni aynan takrorlamaslik — o'z taklifimiz (SMPP-aware, telecom use-case) bo'lsin
- Test yozishni keyinga qoldirmaslik — TDD majburiy emas, lekin test without coverage — no-go

---

## Foydali manbalar

- Envoy architecture: https://www.envoyproxy.io/docs/envoy/latest/intro/arch_overview/arch_overview
- Caddy source: https://github.com/caddyserver/caddy (Go'da yozilgan)
- Traefik source: https://github.com/traefik/traefik
- HAProxy config reference: https://docs.haproxy.org/
- NGINX internals (kitob): "NGINX HTTP Server" by Nedelcu

---

## Bir jumlada

**Go'da L7 load balancer qurish. Diplom uchun akademik ramka, portfolio uchun production-ready kod, bozor uchun O'zbek
telekom domenida niche. Bosqichma-bosqich: LB core → API Gateway → (keyinchalik) WAF.**
