# Docker Compose demo: Implementation Plan

- **Status:** Approved
- **Sana:** 2026-04-22
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`DESIGN.md §10`](../../DESIGN.md),
  [`m2-reverse-proxy-core.md`](../milestones/m2-reverse-proxy-core.md)

---

## 1. Overview

### 1.1 Maqsad

M2 implementatsiyasi mavjud. Endi:

- Bakhrom o'zi qo'l bilan tekshirib ko'rishi uchun bir komandali demo
- Diplom himoyasida va portfolio'da "presentation-ready" artifakt
- README'dan havola bilan begona odam ham ishga tushira olsin

Deliverable: `docker compose up` bilan Samo + 3 ta echo backend ishga tushadi, browser'da yoki `curl` bilan
round robin distribution ko'rish mumkin. `docs/demo.md`'da walkthrough.

### 1.2 Scope

**In-scope:**

- `deployments/docker/Dockerfile` — multi-stage build (Go 1.23 → distroless)
- `deployments/docker/compose.yaml` — samo + 3 ta `hashicorp/http-echo` backend
- `deployments/docker/samo.yaml` — compose ichidagi servis nomlariga moslangan config
- `docs/demo.md` — bosqichma-bosqich yo'riqnoma (O'zbekcha, M1/M2 README stilida)
- `README.md` — "Demo" bo'limi, `docs/demo.md`'ga havola
- `Makefile` — `demo-up` / `demo-down` / `demo-logs` target'lari

**Out-of-scope:**

- Kubernetes / Helm manifest'lar (portfolio uchun optional, alohida task)
- CI'da demo build qilish (hozircha Dockerfile CI'da build qilinmaydi — M6+ production build task'i)
- TLS/HTTPS demo (M4'dan keyin)
- Prometheus/Grafana stack (M5'dan keyin)
- Load test (vegeta/k6) — M3 scope'i
- Custom echo image yozish — `hashicorp/http-echo` yetarli

### 1.3 Acceptance

Task tayyor deb sanaladi, agar:

1. `make demo-up` Docker Compose stack'ni ishga tushiradi, 10 soniya ichida hamma servis "healthy"/"running"
2. `curl http://127.0.0.1:8080/healthz` → 200 `{"status":"ok"}`
3. `curl http://127.0.0.1:8080/` 9 marta chaqirilsa, har `backend-N` javobi 3 martadan chiqadi (round robin
   taxminiy distribution — Docker network lag'i e'tiborga olinadi)
4. `docker compose -f deployments/docker/compose.yaml stop backend-2` bajarilsa, `/` so'rovlarining ~33%i
   502 qaytaradi (M4'gacha kutilgan xatti-harakat); boshqa 2/3 ishlayveradi
5. `make demo-down` stack'ni to'xtatadi va tozalaydi (`--volumes`)
6. `docs/demo.md` — yangi begona odam README'dan link orqali kelsa, 5 daqiqada demo'ni ko'ra oladi
7. Dockerfile'dan yaratilgan samo image ≤ 25 MB (distroless-static base)
8. `docker compose config -f deployments/docker/compose.yaml` valid (syntax xatosiz)

### 1.4 Frozen clarifications (2026-04-22)

- **Base image (runtime):** `gcr.io/distroless/static-debian12:nonroot` — pinned digest emas, tag. Portfolio
  uchun yetarli; production uchun digest pin alohida task.
- **Builder image:** `golang:1.23-bookworm` — M1 `go.mod`'dagi Go versiyaga mos.
- **Echo image:** `hashicorp/http-echo:1.0.0` — pinned tag. `-text` flag orqali backend identifikatsiyasi.
- **Echo internal port:** `5678` (http-echo defaulti).
- **Samo internal port:** `8080`; host mapping `8080:8080`.
- **Service nomlari:** `samo`, `backend-1`, `backend-2`, `backend-3`.
- **Config container'da:** `/etc/samo/samo.yaml`, read-only bind mount.
- **Build context:** repo root (chunki Dockerfile `go.mod` + `cmd/` + `internal/`'ni COPY qilishi kerak).
  Compose'da `build.context: ../..` va `build.dockerfile: deployments/docker/Dockerfile`.
- **Compose schema:** v2 sintaksis (yuqoridagi `version:` maydoni yozilmaydi — modern `docker compose` v2.20+).
- **Health check M4'gacha yo'q:** backend stop bo'lsa samo baribir rotatsiyaga kiritadi va dial fail → 502.
  Bu M2 semantikasi — demo'da aynan shu jihat ko'rsatiladi (M4 oldidagi cheklov reklama qilinadi).
- **Log driver:** default (`json-file`). Compose'da alohida sozlanmaydi.
- **Restart policy:** `unless-stopped` — demo tajribada container crash bo'lsa qayta tushadi; CTRL+C yoki
  `compose down` bilan to'xtaydi.
- **User:** distroless `nonroot` image foydalanuvchisi (UID 65532). Samo binary shu bilan ishlaydi.
- **Samo image tag:** `samo:demo` (compose `build` orqali lokal).
- **Makefile target sintaksisi:** M1 stilini davom ettiradi (`.PHONY`, `##` yordam string'lari).

---

## 2. Prerequisites

Executor boshlashdan oldin tekshiradi:

| Prerequisite           | Tekshirish                       | Kutilgan                                    |
|------------------------|----------------------------------|---------------------------------------------|
| M2 commit              | `git log --oneline -3`           | `feat(m2): implement reverse proxy core` bor |
| Working tree           | `git status`                     | clean                                       |
| Docker Engine          | `docker version`                 | 24.0+                                       |
| Docker Compose         | `docker compose version`         | v2.20+                                      |
| Host port 8080         | `lsof -iTCP:8080 -sTCP:LISTEN`   | bo'sh (yoki oldindan samo o'chirilgan)      |
| Working directory      | `pwd`                            | `/Users/xbakhromjon/dev/techguru/samo`      |

**Noaniqlik bo'lsa** — executor **to'xtaydi** (§6 Escalation).

---

## 3. Task breakdown

Task'lar tartibda bajariladi. Dependencies `[T-N]` ko'rinishida yoziladi.

### T1 — Dockerfile

**Goal:** Multi-stage build — `golang:1.23-bookworm` builder, `gcr.io/distroless/static-debian12:nonroot` runtime.

**Dependencies:** yo'q.

**Steps:**

1. Fayl `deployments/docker/Dockerfile` yaratish. **Mazmuni aynan:**

   ```dockerfile
   # syntax=docker/dockerfile:1.7

   FROM golang:1.23-bookworm AS builder
   WORKDIR /src

   # Kesh uchun go.mod/go.sum alohida layer
   COPY go.mod go.sum ./
   RUN --mount=type=cache,target=/root/.cache/go-build \
       --mount=type=cache,target=/go/pkg/mod \
       go mod download

   # Manba
   COPY cmd/ ./cmd/
   COPY internal/ ./internal/

   ARG VERSION=demo
   RUN --mount=type=cache,target=/root/.cache/go-build \
       --mount=type=cache,target=/go/pkg/mod \
       CGO_ENABLED=0 GOOS=linux go build \
         -trimpath \
         -ldflags="-s -w -X main.Version=${VERSION}" \
         -o /out/samo ./cmd/samo

   FROM gcr.io/distroless/static-debian12:nonroot
   COPY --from=builder /out/samo /samo
   EXPOSE 8080
   USER nonroot:nonroot
   ENTRYPOINT ["/samo"]
   CMD ["-config", "/etc/samo/samo.yaml"]
   ```

**Files:** Yaratiladi: `deployments/docker/Dockerfile`

**Acceptance:**

- `docker build -f deployments/docker/Dockerfile -t samo:demo .` repo root'idan xatosiz (≤ 2 daqiqa, keshsiz)
- `docker images samo:demo` — size ≤ 25 MB (distroless-static + ~12 MB Go binary)
- `docker run --rm samo:demo -version` → `demo` chiqaradi

---

### T2 — Compose demo config

**Goal:** Compose ichida samo o'qiydigan config — backend URL'lari Docker servis nomlariga moslangan.

**Dependencies:** yo'q.

**Steps:**

1. Fayl `deployments/docker/samo.yaml` yaratish. **Mazmuni aynan:**

   ```yaml
   # Samo — Docker Compose demo config
   # Backend URL'lari compose.yaml'dagi servis nomlariga bog'lanadi.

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
     - url: "http://backend-1:5678"
     - url: "http://backend-2:5678"
     - url: "http://backend-3:5678"

   telemetry:
     log:
       level: info
       format: json
   ```

**Files:** Yaratiladi: `deployments/docker/samo.yaml`

**Acceptance:**

- `./bin/samo -config deployments/docker/samo.yaml` startup'da hech qanday validation error yo'q
  (backend'lar lokal'da yo'q, lekin config sintaksis va validation to'g'ri — haqiqiy dial test qilinmaydi)

---

### T3 — Compose stack

**Goal:** Samo + 3 echo backend birgalikda ishga tushishi.

**Dependencies:** T1, T2.

**Steps:**

1. Fayl `deployments/docker/compose.yaml` yaratish. **Mazmuni aynan:**

   ```yaml
   # Samo — Docker Compose demo
   # Ishga tushirish: docker compose -f deployments/docker/compose.yaml up --build

   name: samo-demo

   services:
     samo:
       build:
         context: ../..
         dockerfile: deployments/docker/Dockerfile
         args:
           VERSION: demo
       image: samo:demo
       container_name: samo-demo
       command: ["-config", "/etc/samo/samo.yaml"]
       ports:
         - "8080:8080"
       volumes:
         - ./samo.yaml:/etc/samo/samo.yaml:ro
       depends_on:
         - backend-1
         - backend-2
         - backend-3
       restart: unless-stopped

     backend-1:
       image: hashicorp/http-echo:1.0.0
       container_name: samo-demo-backend-1
       command: ["-text=backend-1", "-listen=:5678"]
       restart: unless-stopped

     backend-2:
       image: hashicorp/http-echo:1.0.0
       container_name: samo-demo-backend-2
       command: ["-text=backend-2", "-listen=:5678"]
       restart: unless-stopped

     backend-3:
       image: hashicorp/http-echo:1.0.0
       container_name: samo-demo-backend-3
       command: ["-text=backend-3", "-listen=:5678"]
       restart: unless-stopped
   ```

**Files:** Yaratiladi: `deployments/docker/compose.yaml`

**Acceptance:**

- `docker compose -f deployments/docker/compose.yaml config` syntax xatosiz
- `docker compose -f deployments/docker/compose.yaml up --build -d` 4 ta container'ni "Up" qiladi
- `docker compose -f deployments/docker/compose.yaml ps` barcha 4 ta servis running
- `curl http://127.0.0.1:8080/` `backend-1`, `backend-2`, `backend-3` orasida alternatsiya
- `docker compose -f deployments/docker/compose.yaml down` toza tozalash

---

### T4 — Makefile target'lari

**Goal:** `make demo-up` / `demo-down` / `demo-logs` — uzun `docker compose -f …` komandaga qisqa alias.

**Dependencies:** T3.

**Steps:**

1. `Makefile` oxiriga yangi bo'lim qo'shish (mavjud target'lardan keyin, `help` target'idan oldin). **Qo'shiladigan
   satrlar aynan:**

   ```makefile
   COMPOSE_FILE := deployments/docker/compose.yaml

   demo-up: ## Demo stack'ni ishga tushirish (samo + 3 backend)
   	docker compose -f $(COMPOSE_FILE) up --build -d
   	@echo "samo:    http://127.0.0.1:8080/"
   	@echo "healthz: http://127.0.0.1:8080/healthz"

   demo-down: ## Demo stack'ni to'xtatish va tozalash
   	docker compose -f $(COMPOSE_FILE) down --volumes --remove-orphans

   demo-logs: ## Demo stack log'lari (follow)
   	docker compose -f $(COMPOSE_FILE) logs -f
   ```

2. `.PHONY` deklaratsiyasiga `demo-up demo-down demo-logs` qo'shiladi. Joriy `.PHONY` satri (M1/M2 plan'dan):
   `.PHONY: all build test test-integration race lint fmt vet tidy run clean ci help`. Yangisi:

   ```makefile
   .PHONY: all build test test-integration race lint fmt vet tidy run clean ci help demo-up demo-down demo-logs
   ```

**Files:** O'zgartiriladi: `Makefile`

**Acceptance:**

- `make help` yangi 3 target'ni ro'yxatda ko'rsatadi
- `make demo-up` stack'ni ishga tushiradi va endpoint matnini chiqaradi
- `make demo-down` toza to'xtatadi (`docker compose ps` bo'sh)

---

### T5 — `docs/demo.md` walkthrough

**Goal:** Begona odam uchun 5 daqiqali yo'riqnoma.

**Dependencies:** T1–T4.

**Steps:**

1. Fayl `docs/demo.md` yaratish. **Struktura majburiy:**

   ```markdown
   # Samo — Demo

   > Docker Compose bilan Samo + 3 backend'ni lokal'da ishga tushirish, round robin distribution'ni
   > `curl` orqali ko'rish. M2 milestone darajasi — health check hali yo'q.

   ## 1. Talablar

   - Docker Engine ≥ 24.0
   - Docker Compose v2 ≥ 2.20 (`docker compose version` tekshirish)
   - Host'da 8080 port bo'sh

   ## 2. Ishga tushirish

       git clone https://github.com/techgurulabs/samo.git
       cd samo
       make demo-up

   `make demo-up` samo image'ni lokal build qiladi (birinchi safar ~1-2 daqiqa), keyin
   `samo` + `backend-1..3` container'larini foydalaydi.

   Container'lar statusini tekshirish:

       docker compose -f deployments/docker/compose.yaml ps

   Hammasi `Up` bo'lishi kerak.

   ## 3. Self-check

       curl -fsS http://127.0.0.1:8080/healthz

   Kutilgan javob:

       {"status":"ok"}

   `/healthz` — Samo'ning o'zining lokal endpointi, backend'ga uzatilmaydi.

   ## 4. Round robin distribution

   9 marta root path'ga so'rov yuborib, har backend'dan 3 tadan javob kutiladi:

       for i in $(seq 1 9); do curl -s http://127.0.0.1:8080/; done | sort | uniq -c

   Kutilgan natija (tartib farq qiladi):

           3 backend-1
           3 backend-2
           3 backend-3

   ## 5. Backend o'chirish (M2 cheklovi)

   M2'da health check yo'q — shuning uchun Samo o'chgan backend'ni baribir rotatsiyada qoldiradi
   va dial xatosi `502 Bad Gateway` sifatida javob beradi.

       docker compose -f deployments/docker/compose.yaml stop backend-2

   Yana 9 ta so'rov yuboring:

       for i in $(seq 1 9); do
         curl -s -o /dev/null -w "%{http_code} " http://127.0.0.1:8080/
       done
       echo

   Kutilgan: `200 200 502 200 200 502 200 200 502` (tartib joylashuvga qarab) — ~33% 502.

   M4 milestone'da active health check qo'shilgach, bu xatti-harakat tuziladi: o'chgan backend
   rotatsiyadan chiqariladi.

   Backend'ni qaytarish:

       docker compose -f deployments/docker/compose.yaml start backend-2

   ## 6. Log'larni ko'rish

       make demo-logs

   Samo JSON log chiqaradi (`telemetry.log.format: json`). Samo log'larida "pool and balancer ready"
   va har upstream xatosi ko'rinadi.

   ## 7. Tozalash

       make demo-down

   Container'lar va volumlar o'chiriladi.

   ## 8. Qo'shimcha

   - Konfig: [`deployments/docker/samo.yaml`](../deployments/docker/samo.yaml)
   - Stack: [`deployments/docker/compose.yaml`](../deployments/docker/compose.yaml)
   - Dockerfile: [`deployments/docker/Dockerfile`](../deployments/docker/Dockerfile)
   - Arxitektura: [`docs/DESIGN.md`](DESIGN.md)
   ```

**Files:** Yaratiladi: `docs/demo.md`

**Acceptance:**

- Har komand copy-paste qilinsa terminal'da ishlaydi
- Markdown link'lari to'g'ri render bo'ladi
- Fayl ≤ 120 satr (kengaytirilgan walkthrough emas, minimal demo)

---

### T6 — README yangilash

**Goal:** Root README'da "Demo" bo'limi va `docs/demo.md`'ga havola.

**Dependencies:** T5.

**Steps:**

1. `README.md` ichida "Konfiguratsiya" yoki "Reverse proxy (M2)" bo'limidan keyin (va "Test" bo'limidan oldin)
   yangi bo'lim qo'shish:

   ```markdown
   ## Demo

   Docker Compose bilan 3 backend'li demo:

       make demo-up        # samo + 3 echo backend
       curl http://127.0.0.1:8080/
       make demo-down

   Batafsil: [`docs/demo.md`](docs/demo.md).
   ```

**Files:** O'zgartiriladi: `README.md`

**Acceptance:**

- "Demo" bo'limi to'g'ri joyda ko'rinadi
- `docs/demo.md` havolasi ishlaydi

---

## 4. Deliverables checklist

- [ ] **T1** `deployments/docker/Dockerfile` (multi-stage, distroless)
- [ ] **T2** `deployments/docker/samo.yaml` (compose config)
- [ ] **T3** `deployments/docker/compose.yaml` (samo + 3 backend)
- [ ] **T4** `Makefile` target'lar (`demo-up`, `demo-down`, `demo-logs`)
- [ ] **T5** `docs/demo.md` walkthrough
- [ ] **T6** `README.md` Demo bo'limi
- [ ] `make demo-up` → `curl /healthz` 200, `curl /` round robin
- [ ] `make demo-down` toza tozalash
- [ ] Bitta commit: `docs(demo): docker compose + walkthrough`

---

## 5. Verification (end-to-end)

```bash
# 0. Clean start
make demo-down 2>/dev/null || true

# 1. Build + run
make demo-up
sleep 5
docker compose -f deployments/docker/compose.yaml ps
# kutilgan: samo-demo, samo-demo-backend-1..3 — hammasi Up

# 2. Healthz
curl -fsS http://127.0.0.1:8080/healthz
# kutilgan: {"status":"ok"}

# 3. Distribution (9 so'rov → 3/3/3)
for i in $(seq 1 9); do curl -s http://127.0.0.1:8080/; done | sort | uniq -c
# kutilgan:
#      3 backend-1
#      3 backend-2
#      3 backend-3

# 4. 300 so'rovda ham taxminan teng (±10% tolerance)
for i in $(seq 1 300); do curl -s http://127.0.0.1:8080/; done | sort | uniq -c
# kutilgan: har backend ~100

# 5. Backend stop → 502 kutiladi
docker compose -f deployments/docker/compose.yaml stop backend-2
for i in $(seq 1 9); do
  curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8080/
done | sort | uniq -c
# kutilgan (taxminan):
#      6 200
#      3 502

# 6. Restart + cleanup
docker compose -f deployments/docker/compose.yaml start backend-2
make demo-down
docker compose -f deployments/docker/compose.yaml ps
# kutilgan: bo'sh
```

Agar barcha qadamlar kutilgan natija chiqarsa, **Demo Completed**.

---

## 6. Risks & escalation

| # | Hodisa                                                                              | Aksiya                                                                 |
|---|-------------------------------------------------------------------------------------|------------------------------------------------------------------------|
| R1 | `gcr.io/distroless/static-debian12:nonroot` tag mavjud bo'lmasa (registry sync)     | To'xtat, alternativ (`gcr.io/distroless/static:nonroot`) haqida xabar qil |
| R2 | `hashicorp/http-echo:1.0.0` tag pulled bo'lmasa                                     | To'xtat, `:latest` ishlatish yoki alternativ image so'ra               |
| R3 | Host port 8080 band bo'lsa                                                          | To'xtat, mapping'ni `18080:8080` ga o'zgartirishni so'ra               |
| R4 | Docker Compose v2 yo'q (faqat v1 `docker-compose`)                                  | To'xtat, v2 o'rnatish yoki compose schema'ni moslashtirish so'ra       |
| R5 | Samo image ≥ 25 MB bo'lsa                                                           | Builder'da `go build` flag'larini tekshir, `-ldflags="-s -w"` mavjudligini tasdiqla, xabar qil |
| R6 | Distribution 9/300 so'rovda ±5%/±10% tolerance'dan tashqari bo'lsa                  | `docker compose logs samo` yig', xabar qil                             |
| R7 | Plan'da yozilmagan fayl yoki configuration kerak bo'lsa                             | To'xtat, plan update so'ra                                             |

---

## 7. Commit strategiyasi

Bitta commit yetarli (demo — bir martalik task, milestone emas):

    docs(demo): docker compose stack and walkthrough

    - deployments/docker: Dockerfile, compose.yaml, samo.yaml
    - Makefile: demo-up / demo-down / demo-logs targets
    - docs/demo.md: 5-minute walkthrough
    - README: Demo section link

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — Repo struktura §`deployments/docker/`
- [`docs/DESIGN.md §10`](../../DESIGN.md) — Deployment (MVP)
- [`m2-reverse-proxy-core.md`](../milestones/m2-reverse-proxy-core.md) — M2 semantikasi (health check yo'q)
- `hashicorp/http-echo` — https://hub.docker.com/r/hashicorp/http-echo
- Distroless images — https://github.com/GoogleContainerTools/distroless
- Docker Compose v2 spec — https://docs.docker.com/compose/compose-file/
