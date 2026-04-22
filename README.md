# Samo — L7 Load Balancer

> Go'da yozilgan L7 HTTP load balancer. Status: **M3 — Balancer algorithms**.

## Hozirgi holat

- [x] M1 — Foundation: binary ishga tushadi, `/healthz` endpoint
- [x] M2 — Reverse proxy core: round robin balancer, backend pool
- [x] M3 — Balancer algorithms: leastconn, weighted, iphash + benchmark skeleton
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

## Reverse proxy & balancers

Qo'llab-quvvatlanadigan algoritmlar:

- `roundrobin` — atomic counter, teng taqsimlash (M2)
- `leastconn` — eng kam aktiv connection (M3)
- `weighted` — per-backend `weight` bo'yicha SWRR (M3)
- `iphash` — `r.RemoteAddr` sticky mapping (M3)

Konfiguratsiya namunasi: [`configs/example.yaml`](configs/example.yaml).
`/healthz` lokal samo tomonidan javob beriladi. Barcha backend'lar ishlamasa — 503 + `Retry-After: 5`.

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

## Load test

Minimal baseline (vegeta):

    make demo-up
    make load-test

Batafsil: [`test/load/README.md`](test/load/README.md).

## Loyiha hujjatlari

- [`docs/DESIGN.md`](docs/DESIGN.md) — arxitektura
- [`docs/MVP-ROADMAP.md`](docs/MVP-ROADMAP.md) — milestone'lar
- [`docs/adr/`](docs/adr/) — qarorlar (ADR)
- [`docs/plans/`](docs/plans/) — implementation plan'lari

## Litsenziya

MIT — [`LICENSE`](LICENSE).
