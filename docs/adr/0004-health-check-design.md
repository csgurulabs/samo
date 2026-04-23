# ADR-0004: Health checks, TLS termination va graceful shutdown

- **Status:** Approved
- **Sana:** 2026-04-23
- **Muallif:** Bakhrom
- **Bog'liq:** `CLAUDE.md`, [`DESIGN.md §4.6`](../DESIGN.md), [`MVP-ROADMAP.md §4`](../MVP-ROADMAP.md), [`ADR-0003`](0003-config-format-and-loader.md)

---

## 1. Kontekst

M3 oxirida Samo bir nechta balancing algoritmlarini biladi, lekin backend health holati avtomatik yangilanmaydi.
Backend yiqilib qolsa yoki ko'p 5xx bera boshlasa, trafik hanuz unga borishda davom etadi. Shu bilan birga,
HTTPS termination yo'q va graceful shutdown process-level signal bilan minimal ishlaydi, lekin formal
integration tekshiruvlari yo'q.

M4 talablari:

1. **Active health checks** — har backend'ga interval bo'yicha HTTP probe yuborish
2. **Passive health checks** — real trafik natijalaridan backend'ni quarantine qilish
3. **TLS termination** — cert/key bilan HTTPS endpoint
4. **Graceful shutdown** — signal kelganda inflight request'larni tugatish va background goroutine'larni yopish

Cheklovlar:

- Prometheus va `/metrics` endpoint M5'ga qoldiriladi
- TLS cert hot reload M5'ga qoldiriladi
- Soddalik MVP uchun aniqlikdan muhimroq: algoritmlar tushunarli va testlanadigan bo'lishi kerak

## 2. Qaror

M4 uchun quyidagi model tanlanadi:

### 2.1 Active + passive ikkalasi ham ishlatiladi

- **Active** checker har backend uchun alohida goroutine bilan ishlaydi
- Probe `GET {backend}{health.active.path}` ko'rinishida yuboriladi
- Ketma-ket `unhealthy_threshold` fail backend'ni `alive=false` qiladi
- Ketma-ket `healthy_threshold` pass backend'ni qayta `alive=true` qiladi

### 2.2 Passive checker ring buffer asosida ishlaydi

- Har backend uchun fixed-size `[]bool` ring saqlanadi
- `true == error`, `false == success`
- `min_samples` to'lgach error rate hisoblanadi
- `errorRate > threshold` bo'lsa backend `ejection_duration` muddatga quarantine qilinadi

Bu yerda murakkab outlier detection emas, balki sodda va tushunarli sliding-window model tanlandi.

### 2.3 Observability faqat `slog`

M4 doirasida metrikalar emas, state transition log'lari asosiy observability hisoblanadi:

- `backend unhealthy`
- `backend healthy`
- `backend passively ejected`
- `backend passively restored`
- `probe`
- `shutdown initiated`

### 2.4 TLS termination `net/http` ustida

- `server.tls.enabled=true` bo'lsa `ListenAndServeTLS`
- Minimal TLS versiyasi `1.2`, ixtiyoriy `1.3`
- Cipher suite tuning va hot reload keyingi milestone'ga qoldiriladi

### 2.5 Graceful shutdown `http.Server.Shutdown` bilan

- `SIGTERM`/`SIGINT` kelganda yangi connection qabul qilinmaydi
- Inflight request'lar `server.shutdown_timeout` ichida tugatiladi
- Active health checker goroutine'lari `context.Context` cancel orqali to'xtaydi

## 3. Ko'rib chiqilgan variantlar

### 3.1 Faqat active health check

**+** Tushunish oson
**−** Faqat `/healthz` probe'ga tayanadi, real trafikdagi 5xx spike'larni kech ushlaydi

### 3.2 Faqat passive health check

**+** Real trafik xatolariga asoslanadi
**−** Trafik bo'lmasa backend health holati noma'lum qoladi

### 3.3 Murakkab outlier detection (Envoy/Hystrix-style)

**+** Noisy backend'larni aniqroq ajratadi
**−** MVP uchun ortiqcha murakkablik, ko'proq tuning va observability talab qiladi

### 3.4 TLS proxy oldiga tashqi ingress qo'yish

**+** App ichidagi TLS kodini kamaytiradi
**−** Samo'ning o'zi standalone HTTPS endpoint bo'lishi talabi bajarilmaydi

## 4. Natijalar va trade-off'lar

Qaror Samo'ga minimal, ammo amaliy resilience qatlami beradi:

- Backend nosozligi active probe bilan aniqlanadi
- Real 5xx degradatsiya passive tracking bilan tezroq ushlanadi
- HTTPS termination demo va productionga yaqin deployment'lar uchun yetarli bo'ladi
- Shutdown semantics integration test bilan formal tasdiqlanadi

Trade-off:

- Passive tracker soddaligi sababli accuracy ideal emas
- Metrics yo'qligi sababli state transition'lar asosan log orqali kuzatiladi
- TLS hot reload yo'qligi uchun cert yangilash restart talab qiladi

Bu trade-off'lar MVP scope uchun maqbul deb topildi.
