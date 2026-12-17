# ADR-0001: Plugin / middleware arxitekturasi

- **Status:** Accepted — implemented 2026-12-17 (see §8)
- **Sana:** 2026-04-21
- **Muallif:** Bakhrom
- **Bog'liq:** [`DESIGN.md §4.3`](../DESIGN.md), [`DESIGN.md §7`](../DESIGN.md), `CLAUDE.md`

---

## 1. Kontekst

Samo'ning uzoq muddatli maqsadi — L7 load balancer'dan API Gateway va WAF'gacha kengayish. `CLAUDE.md` **birinchi kundan plugin/middleware arxitekturasini** talab qiladi — post-MVP feature'lar (auth, rate limit, request transform, WAF rules) core'ga tegmay qo'shilishi kerak.

Shu sababdan, MVP'da hali 3 ta middleware bor ekan ham (`logging`, `metrics`, `recovery`), ulardan foydalanish mexanizmi kengaytiriladigan bo'lishi shart. Keyin ADR yozib o'zgartirish — tehnik qarz.

### Talablar

1. **Extensibility:** yangi middleware qo'shish — core o'zgarmasdan
2. **Config-driven order:** middleware tartibi YAML'dan boshqariladi (masalan: `auth` `ratelimit`'dan oldin bo'lishi kerak)
3. **Per-instance config:** har middleware o'z konfiguratsiyasiga ega (masalan: `ratelimit: {rps: 100}`)
4. **Type safety:** compile-time tekshiruv, runtime reflection minimal
5. **Cross-platform:** Linux + macOS + Windows (dev)
6. **Test qilish oson:** har middleware alohida unit test qilinadi
7. **Idiomatic Go:** minimal abstraksiya, standard library'ga yaqin

### Cheklovlar

- Go'ning standard `net/http.Handler` ekosistemasidan foydalanish tavsiya
- Plugin'lar compile paytida ma'lum — runtime'da yangi `.so` yuklash kerak emas (hozir)
- Samo'dan tashqari upstream loyihalar keyinchalik o'z middleware'larini yozishi mumkin (post-MVP)

---

## 2. Ko'rib chiqilgan variantlar

### Variant A — Standard `http.Handler` middleware + registry (tavsiya)

```go
type Middleware func(next http.Handler) http.Handler

type Factory func(cfg map[string]any) (Middleware, error)

var registry = map[string]Factory{}

func Register(name string, f Factory) { registry[name] = f }
```

Har middleware o'zini `init()`'da ro'yxatga oladi. Chain config'dagi tartibda quriladi.

**+** Idiomatic Go, `net/http` bilan to'liq mos
**+** Compile-time linking — xavfsiz, tez
**+** Third-party middleware (chi, gorilla/handlers) osongina integratsiya qilinadi
**+** Test qilish oson — har middleware mustaqil `http.Handler` wrapper
**−** Yangi middleware qo'shish uchun recompile kerak (biz uchun muammo emas)

### Variant B — Go'ning `plugin` package'i (dynamic `.so`)

`plugin.Open("myplugin.so")` orqali runtime'da yuklash.

**+** Binary recompile qilmay yangi middleware qo'shish
**−** Linux + macOS only (Windows qo'llab-quvvatlanmaydi)
**−** Go version match qilish majburiy (plugin va host bir xil Go version bilan compile qilingan bo'lishi kerak)
**−** Cross-compile muammolari
**−** Debugging qiyin, stack trace noqulay
**−** Samo uchun haqiqiy use-case yo'q — foydalanuvchilar odatda forkni build qiladi

### Variant C — gRPC/HTTP-based external plugins (Envoy-style)

Middleware — alohida jarayon, Samo'ga gRPC orqali ulanadi (Envoy'ning external auth filter'i kabi).

**+** Til-agnostic (Python, Rust'da middleware yozish mumkin)
**+** Jarayonlar izolyatsiyasi — middleware crash core'ni o'ldirmaydi
**−** Har so'rovda tarmoq hop — latency qo'shiladi (~0.5-2ms per-filter)
**−** Murakkab operatsiya: ikki jarayon, lifecycle management
**−** MVP uchun juda og'ir

### Variant D — Explicit wiring (registry yo'q)

`main.go`'da qo'lda chain tuzish:

```go
handler := proxy
handler = ratelimit.New(cfg.RateLimit)(handler)
handler = auth.New(cfg.Auth)(handler)
```

**+** Eng sodda
**+** Explicit, grep qilish oson
**−** Har yangi middleware uchun `main.go` o'zgaradi
**−** Config orqali middleware yoqish/o'chirish murakkab
**−** Uchinchi tomon uchun kengayish — `main.go`'ga patch kerak

---

## 3. Qaror

**Variant A** tanlanadi: standard `http.Handler` middleware + `init()`-based registry + config-driven chain.

### 3.1 Middleware interfeysi

```go
// internal/middleware/middleware.go
package middleware

import "net/http"

// Middleware — http.Handler wrapper. Idiomatic Go pattern.
type Middleware func(next http.Handler) http.Handler

// Factory — config'dan middleware instance yaratadi.
// cfg — YAML'dagi middleware blokidan olingan map.
type Factory func(cfg map[string]any) (Middleware, error)
```

### 3.2 Registry

```go
// internal/middleware/registry.go
package middleware

import "fmt"

var registry = map[string]Factory{}

// Register — init()'da chaqiriladi, thread-safe emas (init bir marta ishlaydi).
func Register(name string, f Factory) {
    if _, dup := registry[name]; dup {
        panic(fmt.Sprintf("middleware %q already registered", name))
    }
    registry[name] = f
}

// Build — config'dan Middleware instance yaratadi.
func Build(name string, cfg map[string]any) (Middleware, error) {
    f, ok := registry[name]
    if !ok {
        return nil, fmt.Errorf("unknown middleware: %q", name)
    }
    return f(cfg)
}
```

### 3.3 Middleware ro'yxatga olish

Har middleware package'da `init()`:

```go
// internal/middleware/ratelimit/ratelimit.go
package ratelimit

import "github.com/csgurulabs/samo/internal/middleware"

func init() {
    middleware.Register("ratelimit", New)
}

func New(cfg map[string]any) (middleware.Middleware, error) {
    rps, _ := cfg["rps"].(int)
    // ... parse & validate
    return func(next http.Handler) http.Handler { ... }, nil
}
```

**Import trick:** middleware'ni yuklash uchun blank import `cmd/samo/main.go`'da:

```go
import (
    _ "github.com/csgurulabs/samo/internal/middleware/logging"
    _ "github.com/csgurulabs/samo/internal/middleware/metrics"
    _ "github.com/csgurulabs/samo/internal/middleware/recovery"
    _ "github.com/csgurulabs/samo/internal/middleware/ratelimit" // post-MVP
)
```

### 3.4 Chain qurish

Config (YAML):

```yaml
middlewares:
  - name: recovery
  - name: logging
  - name: metrics
  - name: ratelimit
    config:
      rps: 100
      burst: 200
```

Chain builder:

```go
// internal/middleware/chain.go
func BuildChain(cfgs []Config, final http.Handler) (http.Handler, error) {
    handler := final
    // teskari tartibda o'raymiz: birinchi config — eng tashqi wrapper
    for i := len(cfgs) - 1; i >= 0; i-- {
        mw, err := Build(cfgs[i].Name, cfgs[i].Config)
        if err != nil {
            return nil, fmt.Errorf("middleware %q: %w", cfgs[i].Name, err)
        }
        handler = mw(handler)
    }
    return handler, nil
}
```

### 3.5 Per-middleware config parsing

Har middleware `cfg map[string]any`'ni o'zi parse qiladi va validate qiladi. Maslahat: `mapstructure` yoki `koanf.Unmarshal` dan foydalanish (config loader bilan bir xil).

```go
type RateLimitConfig struct {
    RPS   int `koanf:"rps"`
    Burst int `koanf:"burst"`
}
```

---

## 4. Oqibatlar

### Ijobiy

- Middleware qo'shish = yangi package + `init()` + blank import. Core o'zgarmaydi
- `net/http` ekosistemasi bilan to'liq mos — `chi`, `gorilla/handlers` ishlaydi
- Test: har middleware alohida `httptest.NewRecorder` bilan test qilinadi
- Config tartibi aniq — YAML o'qigan odam chainni bilishi mumkin
- Compile-time xavfsizlik — ro'yxatga olingan middleware'lar binary ichida

### Salbiy

- Yangi middleware qo'shish → recompile (portfolio/diplom uchun muammo emas; enterprise uchun post-MVP'da gRPC plugin ko'rib chiqiladi)
- Blank import ro'yxatini `main.go`'da saqlash kerak — oson unutiladi. **Mitigatsiya:** `make lint`'ga custom rule yoki test (har `internal/middleware/*/` dagi package `main.go`'da import qilinganmi)
- `map[string]any` config — type-safety yo'qoladi. **Mitigatsiya:** har middleware Factory'ning birinchi qatori — strict unmarshal + validate
- Global registry (package-level var) — test'da holat ifloslanishi mumkin. **Mitigatsiya:** `Register` faqat `init()`'da chaqiriladi; test'lar `Register` ishlatmaydi, to'g'ridan-to'g'ri `New` chaqiradi

### Neytral

- Go'ning `plugin` package'i ishlatilmaydi — agar kelajakda kerak bo'lsa, bu ADR'ni supersede qiladigan yangi ADR yoziladi
- Post-MVP'da gRPC ext-filter (Envoy-style) qo'shilishi mumkin — bu ADR bilan ziddiyat yo'q (ikkisi birga yashaydi: local middleware + remote filter)

---

## 5. Migration / implementatsiya rejasi

MVP M1 (Oy 1) da amalga oshiriladi:

1. `internal/middleware/middleware.go` — `Middleware`, `Factory` type'lari
2. `internal/middleware/registry.go` — `Register`, `Build`
3. `internal/middleware/chain.go` — `BuildChain`, `Config` struct
4. `internal/middleware/logging/` — birinchi real middleware (reference implementation)
5. `internal/middleware/metrics/`, `recovery/` — M1-M2'da
6. `cmd/samo/imports.go` — blank import ro'yxati

**Acceptance:**
- `middleware.Register` duplicate'da panic qiladi (test bor)
- `middleware.Build` unknown name'da aniq error qaytaradi
- `BuildChain` tartibni to'g'ri saqlaydi (table test bilan tekshirilgan)
- Logging middleware — `httptest` bilan test qilinib, request ID va duration log qiladi

---

## 6. Ochiq savollar

- **MW context:** request ID, balancer tanlagan backend, trace ID — `context.Context` orqali middleware'lar o'rtasida uzatiladi. Context key'lar qayerda e'lon qilinadi? **Taklif:** `internal/middleware/mwctx/` — shared context keys package
- **Short-circuit:** middleware chain'ni to'xtatish (masalan: `auth` fail bo'lsa 401 qaytarish) — `http.Handler` pattern allaqachon qo'llaydi (shunchaki `next.ServeHTTP` chaqirilmaydi). Alohida mexanizm shart emas
- **Per-route middleware:** post-MVP'da router route-based middleware'ni qo'llab-quvvatlashi kerak. Bu ADR global chain haqida — per-route chain alohida ADR'da hal qilinadi (post-MVP)

---

## 7. References

- [Go net/http middleware pattern](https://pkg.go.dev/net/http) — standard idiom
- [Caddy middleware architecture](https://caddyserver.com/docs/extending-caddy) — shunga o'xshash registry-based yondashuv
- [Envoy filter chain](https://www.envoyproxy.io/docs/envoy/latest/intro/arch_overview/http/http_filters) — gRPC ext-filter konsepsiyasi (post-MVP reference)

---

## 8. Implementatsiya (2026-12-17)

Variant A qanday yozilgan bo'lsa shunday amalga oshirildi; farqlari:

- **Registry tipi.** `middleware.Registry` (mutex bilan) + paket darajasidagi default registry.
  `Register`/`Build`/`BuildChain` default registry'ga yo'naltiriladi; testlar global holatni
  ifloslantirmaslik uchun `NewRegistry()` ishlatadi. `Register` bo'sh nom, nil factory va
  takror nomda panic qiladi; `Build` noma'lum nomda mavjud nomlar ro'yxati bilan xato qaytaradi.
- **MW context (§6 ochiq savol).** `internal/middleware/mwctx`: har so'rovga bitta `Info`
  (tanlangan backend, request ID, javob statusi) va bitta status yozuvchi wrapper. `BuildChain`
  uni eng tashqi qatlamda biriktiradi, proxy `SetBackend` bilan backend nomini yozadi.
- **Per-middleware config (§3.5).** `middleware.Decode` — mapstructure, `koanf` teglari,
  noma'lum kalit xato, string → son/duration qabul qilinadi.
- **Bog'liqliklar.** `Factory` imzosi o'zgarmadi (`func(cfg map[string]any)`); logger
  `slog.Default()`dan, metrics recorder `metrics.Default()`dan olinadi (`main` ikkalasini zanjir
  qurilishidan oldin o'rnatadi).
- **Metrikalar proxy'dan chiqarildi.** `samo_requests_total` va `samo_request_duration_seconds`
  endi `metrics` middleware'da; `samo_requests_in_flight` qo'shildi; backend tanlanmagan so'rovlar
  `backend="none"`.
- **Middleware'lar:** `logging`, `metrics`, `recovery` (default zanjir, `middlewares` kaliti
  yo'q bo'lsa), `requestid`, `ratelimit` (`golang.org/x/time/rate`, global token bucket).
- **Hot reload.** `middlewares` o'zgarishi restart talab qiladi — SIGHUP'da warning.
- **Blank import nazorati.** `cmd/samo/imports.go` + `imports_test.go`
  (`TestAllMiddlewaresImported`): `internal/middleware/*` paketi import qilinmasa test yiqiladi.

