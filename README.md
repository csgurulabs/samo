# Samo — L7 Load Balancer

> Go'da yozilgan L7 HTTP load balancer. Status: **M2 — Reverse proxy core**.

## Hozirgi holat

- [x] M1 — Foundation: binary ishga tushadi, `/healthz` endpoint
- [x] M2 — Reverse proxy core: round robin balancer, backend pool
- [ ] M3 — Balancer algorithms
- [ ] M4 — Health + TLS
- [ ] M5 — Observability + hot reload

Batafsil: [`docs/MVP-ROADMAP.md`](docs/MVP-ROADMAP.md).

## Talablar

- Go 1.23+
- Make
- `golangci-lint` v1.62.0 (lint uchun)

## Build

    make build
    ./bin/samo -config configs/example.yaml

## Konfiguratsiya

Minimal: [`configs/example.yaml`](configs/example.yaml).

Env overlay: har YAML path'ni `SAMO_` prefiksi va `__` separator bilan override qilish mumkin.
Masalan: `SAMO_SERVER__LISTEN=:9090 ./bin/samo -config configs/example.yaml`

## Reverse proxy (M2)

`configs/example.yaml` ichida `backends` ro'yxati va `balancer` maydoni e'lon qilinadi:

    balancer: roundrobin
    backends:
      - url: "http://127.0.0.1:10001"
      - url: "http://127.0.0.1:10002"

M2'da faqat `roundrobin` algoritmi mavjud. Qo'shimcha algoritmlar M3 doirasida keladi.
`/healthz` lokal samo tomonidan javob beriladi va backend'ga uzatilmaydi.
Barcha backend'lar ishlamasa, mijoz `503 Service Unavailable` + `Retry-After: 5` oladi.

## Demo

Docker Compose bilan 3 backend'li demo:

    make demo-up        # samo + 3 echo backend
    curl http://127.0.0.1:8080/
    make demo-down

Batafsil: [`docs/demo.md`](docs/demo.md).

## Test

    make test           # unit
    make race           # race detector bilan
    make test-integration
    make ci             # lokal'da CI pipeline to'liq

## Loyiha hujjatlari

- [`docs/DESIGN.md`](docs/DESIGN.md) — arxitektura
- [`docs/MVP-ROADMAP.md`](docs/MVP-ROADMAP.md) — milestone'lar
- [`docs/adr/`](docs/adr/) — qarorlar (ADR)
- [`docs/plans/`](docs/plans/) — implementation plan'lari

## Litsenziya

MIT — [`LICENSE`](LICENSE).
