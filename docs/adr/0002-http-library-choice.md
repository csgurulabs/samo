# ADR-0002: HTTP library — `net/http` (standard)

- **Status:** Proposed
- **Sana:** 2026-04-21
- **Muallif:** Bakhrom
- **Bog'liq:** `CLAUDE.md`, [`DESIGN.md §4.5`](../DESIGN.md), [`DESIGN.md §12`](../DESIGN.md), [`MVP-ROADMAP.md §7 R1`](../MVP-ROADMAP.md), [`ADR-0001`](0001-plugin-middleware-architecture.md)

---

## 1. Kontekst

Samo — L7 HTTP reverse proxy. MVP'da HTTP/1.1 + TLS termination; post-MVP'da HTTP/2 va WebSocket proxying (`CLAUDE.md` "Advanced" bo'limi). HTTP library tanlovi — hot path'ning birinchi qatlami, shuning uchun keyinchalik almashtirish qimmat: ADR-0001 middleware idiomasi (`func(http.Handler) http.Handler`), `DESIGN.md §4.5`'dagi `httputil.ReverseProxy` va butun observability stack (`promhttp`, `otelhttp`) shu tanlovga bog'lanadi.

`CLAUDE.md` implicit ravishda `net/http`'ni tanlagan ("standard — edge case'larga bardosh"), lekin ushbu qaror formal hujjatlashtirilmagan. Shu bilan birga, [`MVP-ROADMAP.md §7 R1`](../MVP-ROADMAP.md) aynan ushbu tanlovning **fallback** stsenariysini belgilagan: agar 30k RPS'ga yetmasa — `fasthttp`'ga o'tish. Ushbu ADR ikki maqsadga xizmat qiladi:

1. Implicit qarorni explicit qilish — diplom va portfolio uchun traceability
2. R1 fallback shartini formal qilish — qachon va qanday mezon bilan qayta ko'rib chiqiladi

### Talablar

1. **HTTP/1.1 + TLS termination** (MVP) — server-side, TLS 1.2+
2. **HTTP/2** (post-MVP) — ALPN, h2c backend'larga
3. **WebSocket** proxying (post-MVP)
4. **Reverse-proxy** bilan tayyor integratsiya (backend forward, header rewriting, error hook'lar)
5. **`http.Handler` ekosistemasi** — ADR-0001 middleware chain, `promhttp`, `otelhttp`, `gorilla/websocket`
6. **Correctness** edge case'larda: slow client, `Trailer`, `Transfer-Encoding: chunked`, `Expect: 100-Continue`, keep-alive, request pipelining
7. **Cross-platform build** — Linux (prod), macOS (dev)

### Performance maqsadlari

- MVP (M5 oxiri): ≥ 30,000 RPS, P99 < 10ms
- Post-MVP: 50,000–80,000 RPS (Nginx'ning ~70%), P99 < 5ms
- `CLAUDE.md` "Non-goals": Nginx/Envoy performance paritet **MVP'da maqsad emas**

### Cheklovlar

- Bitta engineer, diplom vaqt budgeti
- MVP bozor raqobatiga emas — correctness va observability'ga urg'u
- ADR-0001 allaqachon qabul qilingan — middleware idiomasi `http.Handler`'ga bog'langan

---

## 2. Ko'rib chiqilgan variantlar

### Variant A — `net/http` (standard library) [tavsiya]

```go
srv := &http.Server{
    Addr:              ":8443",
    Handler:           chain, // ADR-0001'dan
    ReadHeaderTimeout: 5 * time.Second,
    // ...
}
```

**+** `httputil.ReverseProxy` tayyor — backend forward, header rewriting (`X-Forwarded-*`), `ErrorHandler`, `ModifyResponse`, `BufferPool`
**+** HTTP/2 native (`golang.org/x/net/http2` — drop-in, ALPN avtomatik)
**+** WebSocket: `gorilla/websocket` yoki `nhooyr.io/websocket` `http.Handler` bilan ishlaydi (`http.Hijacker` orqali)
**+** TLS: `crypto/tls` — SNI, ALPN, session resumption, rotate-able cert — standart
**+** `log/slog`, `prometheus/client_golang` (`promhttp`), `otelhttp` — barchasi `http.Handler` interfeysida
**+** ADR-0001 middleware idiomasi bilan tabiiy mos — hech qanday adapter kerak emas
**+** Correctness: 15+ yillik battle-tested; `Trailer`, chunked, `100-Continue`, pipelining — to'g'ri
**+** Go release sikliga mos — har versiyada bepul yaxshilanishlar (masalan: Go 1.21+ `http.ResponseController`, Go 1.22+ improved keep-alive)
**−** Performance: header parsing'da allocation ko'p — `fasthttp`'ga nisbatan 2-5x past RPS (sintetik benchmark'larda)
**−** `http.Request`/`http.ResponseWriter` har so'rov uchun heap allocation

### Variant B — `fasthttp` (valyala/fasthttp)

```go
fasthttp.ListenAndServe(":8443", func(ctx *fasthttp.RequestCtx) {
    // custom router + custom middleware
})
```

**+** Sintetik benchmark'larda 2-10x tez (zero-alloc, `sync.Pool` heavy, request/response reuse)
**+** Memory footprint past — yuqori concurrency'da stabil
**−** **HTTP/2'ni qo'llab-quvvatlamaydi** (upstream'da explicit yo'q — post-MVP talabimiz buziladi; bu yakka o'zi blocker)
**−** **`http.Handler` interfeysidan farqli API** (`fasthttp.RequestCtx`) — ADR-0001 middleware idiomasini qayta yozishga majbur qiladi
**−** Ekosistema bo'linadi: `promhttp` ishlamaydi, `otelhttp` ishlamaydi — adapter yoki qayta implementatsiya kerak
**−** `httputil.ReverseProxy` analogi yo'q — `fasthttp.HostClient` + qo'lda yozilgan forwarder; edge case'lar (trailer, 100-Continue) qisman
**−** Object pool semantikasi: `RequestCtx` reuse qilinadi, handler'dan tashqariga context/bufferni olib chiqish — subtle bug manbai
**−** WebSocket: alohida `fasthttp/websocket` fork; mavjud `gorilla`/`nhooyr` ishlamaydi
**−** Correctness trade-off: edge case'larda `net/http`'dan kam sinalgan

### Variant C — Hybrid (`fasthttp` data plane + `net/http` admin/control plane)

**+** Hot path tez, admin API (`/metrics`, config admin) standart `promhttp`'da
**−** Ikki ekosistema, ikki xil middleware pattern — kompleksni ikki baravarga oshiradi
**−** MVP engineer/vaqt budgeti uchun mos emas
**−** ADR-0001'ni qisman buzadi — middleware registry ikki target uchun yozilishi kerak
**−** Debug, tracing, log format — ikki xil yo'l

---

## 3. Qaror

**Variant A — `net/http`** tanlanadi. Sabablar (muhimlilik tartibida):

1. **HTTP/2 va WebSocket post-MVP talablari** — `fasthttp` bularni qoniqarli qoplamaydi. Variant B tanlansa, post-MVP'da yana library almashtirish kerak bo'ladi — bu katta o'zgarish.
2. **ADR-0001 bilan uzviylik** — `http.Handler` middleware chain [ADR-0001](0001-plugin-middleware-architecture.md)'da qabul qilingan. Boshqa library tanlash ushbu ADR'ni supersede qiladi.
3. **Ekosistema zichligi** — `promhttp`, `otelhttp`, `gorilla/websocket`, `httputil.ReverseProxy` — barchasi `net/http`'ga bog'langan. Ularni qayta yozish MVP scope'dan tashqari.
4. **Correctness > raw RPS** — `CLAUDE.md` "Non-goals (MVP'da): Nginx/Envoy performance paritet". Edge case bug'lar portfolio va diplom uchun xavfliroq.

### 3.1 Konfiguratsiya namunasi

```go
// internal/server/server.go
srv := &http.Server{
    Addr:              cfg.Listen,
    Handler:           chain,
    TLSConfig:         tlsCfg,
    ReadHeaderTimeout: cfg.ReadHeaderTimeout,  // default 5s
    ReadTimeout:       cfg.ReadTimeout,         // default 30s
    WriteTimeout:      cfg.WriteTimeout,        // default 30s
    IdleTimeout:       cfg.IdleTimeout,         // default 120s
    MaxHeaderBytes:    cfg.MaxHeaderBytes,      // default 1MB
}
// HTTP/2 avtomatik ALPN orqali yoki explicit http2.ConfigureServer(srv, ...)
```

### 3.2 Backend transport (`DESIGN.md §4.5`'ga bog'liq)

```go
transport := &http.Transport{
    MaxIdleConns:          1000,
    MaxIdleConnsPerHost:   100,
    MaxConnsPerHost:       0,  // unlimited, rate limiting middleware bilan boshqariladi
    IdleConnTimeout:       90 * time.Second,
    TLSHandshakeTimeout:   5 * time.Second,
    ExpectContinueTimeout: 1 * time.Second,
    ForceAttemptHTTP2:     true,  // backend HTTP/2 bo'lsa avtomatik
}
```

---

## 4. Oqibatlar

### Ijobiy

- Tayyor `httputil.ReverseProxy` — backend forward logikasini nol'dan yozish kerak emas
- Ecosystem bitta — `slog`, `promhttp`, `otelhttp`, `gorilla/websocket` hammasi ishlaydi
- Go upgrade'lari bepul keladi (HTTP/2 fixes, keep-alive optimizations, security patches)
- ADR-0001 middleware idiomasi o'z joyida qoladi — adapter kerak emas
- WebSocket va HTTP/2 post-MVP'da tabiiy qo'shiladi, library almashtirish yo'q

### Salbiy

- Sintetik benchmark raqamlari Nginx va `fasthttp`'dan past. **Lekin** 30k RPS MVP maqsadi uchun `net/http` tuning bilan yetarli — Caddy va Traefik bu darajani `net/http`'da erishadi.

**Mitigatsiya (tuning leverlari, M2-M5'da qo'llaniladi):**
- `http.Transport`: `MaxIdleConnsPerHost`, `MaxConnsPerHost`, `IdleConnTimeout`
- `http.Server`: `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `MaxHeaderBytes`
- `GOMAXPROCS` container CPU limit'ga mos (Go 1.22+ default `auto`)
- `sync.Pool` issiq yo'lda buffer reuse (masalan: request ID formatlash, log line buffer)
- `bufio` hajmi tuning (default 4KB — yuqori header hajmida oshirish mumkin)
- `httputil.ReverseProxy.BufferPool` — copy buffer reuse

### Neytral

- `fasthttp` post-MVP'da ham qayta ko'rib chiqilmaydi — HTTP/2 yo'qligi `CLAUDE.md` "Advanced" scope'ini buzadi. Bu options yopiladi.
- `quic-go` (HTTP/3) — `CLAUDE.md` "Non-goals" bo'limida; alohida ADR'da kelajakda ko'rib chiqiladi.

---

## 5. Revisit sharti

Ushbu qaror **M5 benchmark natijalaridan keyin** qayta ko'rib chiqiladi, **faqat** quyidagi ob'ektiv sharlardan biri bajarilsa:

- M5 load test'da tuning'dan keyin ham **< 20,000 RPS** (MVP maqsad 30k)
- **P99 latency > 20ms** backend latency hisobga olinmaganda (maqsad < 10ms)
- **CPU > 8 core** 30k RPS'da (kutilgan < 4 core)

Bu holatda yangi ADR yoziladi va ushbu ADR'ni supersede qiladi. Yangi ADR'da HTTP/2 va WebSocket uchun alternative yo'l (masalan: `net/http` + `fasthttp` hybrid, yoki `fasthttp` + custom HTTP/2 qatlami) tahlil qilinadi.

**Faqat** sintetik benchmark farqi ("fasthttp tezroq") — revisit uchun yetarli sabab **emas**. Haqiqiy prod shart: maqsad bajarilmasligi.

Bu bilan [`MVP-ROADMAP.md §7 R1`](../MVP-ROADMAP.md) formal hal qilinadi: fallback mavjud, lekin trigger ob'ektiv mezonlarga bog'langan.

---

## 6. Ochiq savollar

- **Transport pool strategiyasi:** bitta global `http.Transport` hamma backend'larga vs har backend alohida — [`DESIGN.md §12.5`](../DESIGN.md)'da ochiq qoldirilgan; benchmark natijalariga qarab M5'da hal qilinadi (alohida ADR emas — design note)
- **HTTP/2 cleartext (h2c) backend'larga:** backend HTTP/2 bo'lsa — post-MVP'da alohida ADR
- **Connection hijacking:** WebSocket uchun `http.Hijacker` — middleware chain (ADR-0001) hijack'dan keyingi byte stream'ga qanday ta'sir qiladi — post-MVP'da alohida ADR
- **Graceful shutdown timeout:** `http.Server.Shutdown(ctx)` uchun default qiymat — `DESIGN.md §4.1`'da batafsil yozilmagan, config schema'da aniqlash kerak

---

## 7. References

- `CLAUDE.md` — "Tanlovlar" bo'limi (`net/http` preference)
- [`DESIGN.md §4.5`](../DESIGN.md) — Backend pool, `httputil.ReverseProxy`
- [`DESIGN.md §12`](../DESIGN.md) — Open questions (ADR-0002 placeholder)
- [`MVP-ROADMAP.md §7 R1`](../MVP-ROADMAP.md) — `net/http` performance risk
- [`ADR-0001`](0001-plugin-middleware-architecture.md) — middleware idiomasi (`http.Handler`)
- Go `net/http` — https://pkg.go.dev/net/http
- `golang.org/x/net/http2` — https://pkg.go.dev/golang.org/x/net/http2
- `fasthttp` — https://github.com/valyala/fasthttp (rad etildi — HTTP/2 yo'q)
- Caddy (Go `net/http`'da production LB) — https://github.com/caddyserver/caddy
- Traefik (Go `net/http`'da production LB) — https://github.com/traefik/traefik
