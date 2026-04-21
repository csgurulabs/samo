# M1 — Foundation: Implementation Plan

- **Status:** Approved
- **Sana:** 2026-04-21
- **Muallif:** Bakhrom
- **Bog'liq:** [`CLAUDE.md`](../../../CLAUDE.md), [`MVP-ROADMAP.md §4 M1`](../../MVP-ROADMAP.md), [
  `DESIGN.md`](../../DESIGN.md), [`ADR-0001`](../../adr/0001-plugin-middleware-architecture.md), [
  `ADR-0002`](../../adr/0002-http-library-choice.md), [`ADR-0003`](../../adr/0003-config-format-and-loader.md)

---

## 1. Overview

### 1.1 Maqsad

M1 — Samo loyihasining poydevori. Bu milestone oxirida loyihada:

- Working Go module (`github.com/techgurulabs/samo`)
- Ishga tushadigan binary (`./bin/samo -config configs/example.yaml`)
- YAML config yuklovchi (koanf-based skeleton, ADR-0003)
- Structured JSON logger (slog)
- HTTP listener `:8080` — `/healthz` endpoint 200 OK qaytaradi
- Graceful shutdown (SIGTERM/SIGINT)
- GitHub Actions CI (lint + test + build + race)
- `Makefile` bilan build avtomatlashtirish
- Executor-friendly `README.md`

### 1.2 Scope

**In-scope (M1):**

- Repo skeleton, `go.mod`, directory tree (CLAUDE.md §"Repo struktura"ga mos)
- `cmd/samo/main.go` — CLI entry point
- `internal/config/` — YAML + env loader (M1 uchun minimal schema)
- `internal/telemetry/log/` — slog JSON handler
- `internal/server/` — HTTP listener + graceful shutdown
- `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`
- `configs/example.yaml`, `README.md`, `.gitignore`
- Unit test'lar: config loader, log setup, server startup/shutdown (`httptest`/`httptest.NewRecorder` bilan)
- Integration smoke test: `//go:build integration` ostida real binary start → `GET /healthz` → 200 OK

**Out-of-scope (M1):**

- Reverse proxy, balancer, backend pool (M2+)
- Health check of upstreams (M4)
- TLS (M4)
- Hot reload (M5)
- Prometheus metrics endpoint (M5; stub fayl tayyorlanmaydi)
- Middleware registry (ADR-0001 implementation) — M2'da, chain'ga birinchi middleware qo'shilgan paytda
- Docker / docker-compose (M2 yoki alohida task)

### 1.3 Acceptance (MVP-ROADMAP §4 M1'dan)

Milestone tayyor deb sanaladi, agar **barchasi** bajarilsa:

1. `make build` muvaffaqiyatli `./bin/samo` yaratadi
2. `./bin/samo -config configs/example.yaml` xatosiz ishga tushadi, stderr'ga JSON log yozadi
3. `curl -fsS http://127.0.0.1:8080/healthz` → `200 OK`, body `{"status":"ok"}`
4. `kill -TERM <pid>` graceful shutdown qiladi (aktiv request tugatiladi, exit code 0)
5. `make test` unit test'larni va `make test-integration` real-binary smoke test'ni pass qiladi
6. `make lint` toza (warning/error yo'q)
7. `make ci` lokal'da pass qiladi
8. GitHub Actions CI yashil (main branch'ga push'dan keyin)

### 1.4 Frozen clarifications (2026-04-21)

- Go family M1 uchun `1.23` ga pin qilindi; `go` directive `1.23`, toolchain `go1.23.x`
- Self-health endpoint `GET /healthz`
- Test strategiyasi hybrid: package/unit test'larda `httptest`, end-to-end wiring uchun alohida
  `//go:build integration` + real binary spawn
- GitHub target `techgurulabs/samo`; T10 scope'i local workflow file'gacha, haqiqiy push va Actions verification R2
  escalation nuqtasi
- Delivery modeli: bitta branch, bitta merge, har task alohida commit

---

## 2. Prerequisites

Executor boshlashdan oldin quyidagilar tayyor bo'lishi kerak:

| Prerequisite           | Tekshirish                | Kutilgan                                                 |
|------------------------|---------------------------|----------------------------------------------------------|
| Go toolchain           | `go version`              | `go1.23.x`                                               |
| Git                    | `git --version`           | 2.30+                                                    |
| Make                   | `make --version`          | GNU Make 3.8+                                            |
| `golangci-lint`        | `golangci-lint --version` | `v1.62.0` (CI ham shu versiya)                           |
| GitHub CLI (ixtiyoriy) | `gh --version`            | CI debugging uchun                                       |
| Working directory      | `pwd`                     | `/Users/xbakhromjon/dev/techguru/samo`                   |
| Git status             | `git status`              | clean tree; ish `m1-foundation` branch'ida olib boriladi |

Agar `golangci-lint` mavjud bo'lmasa, quyidagi bilan o'rnatiladi:

```
go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.62.0
```

**Oldindan qabul qilingan qarorlar (pinned):**

| Element                   | Qiymat                                             | Manba                                                       |
|---------------------------|----------------------------------------------------|-------------------------------------------------------------|
| Module path               | `github.com/techgurulabs/samo`                     | `CLAUDE.md`                                                 |
| Go version (toolchain)    | `1.23`                                             | Bu plan                                                     |
| Go version (go directive) | `1.23`                                             | Bu plan                                                     |
| HTTP library              | `net/http`                                         | [ADR-0002](../../adr/0002-http-library-choice.md)           |
| Config loader             | `github.com/knadh/koanf/v2` (latest v2 stable)     | [ADR-0003](../../adr/0003-config-format-and-loader.md)      |
| Logger                    | `log/slog` (stdlib)                                | `CLAUDE.md`, `DESIGN.md §4.8`                               |
| Linter                    | `golangci-lint v1.62.0`                            | Bu plan                                                     |
| Integration strategy      | Hybrid: `httptest` + tagged real-binary smoke test | Bu plan                                                     |
| Default listen addr       | `:8080`                                            | `MVP-ROADMAP §4 M1`                                         |
| Healthcheck path          | `/healthz`                                         | Bu plan (Kubernetes convention)                             |
| Default log level         | `info`                                             | Bu plan                                                     |
| Default log format        | `json`                                             | `DESIGN.md §4.8`                                            |
| Shutdown timeout          | `30s`                                              | Bu plan                                                     |
| `ReadHeaderTimeout`       | `5s`                                               | Bu plan                                                     |
| `ReadTimeout`             | `30s`                                              | Bu plan                                                     |
| `WriteTimeout`            | `30s`                                              | Bu plan                                                     |
| `IdleTimeout`             | `120s`                                             | Bu plan                                                     |
| `MaxHeaderBytes`          | `1 << 20` (1 MiB)                                  | Bu plan                                                     |
| Binary output path        | `./bin/samo`                                       | Bu plan                                                     |
| Env var prefix            | `SAMO_`                                            | [ADR-0003 §3.3](../../adr/0003-config-format-and-loader.md) |
| Env nested separator      | `__`                                               | [ADR-0003 §3.3](../../adr/0003-config-format-and-loader.md) |

**Noaniqlik bo'lsa** — executor **to'xtaydi** va foydalanuvchi bilan kelishadi (§7 Escalation).

---

## 3. Task breakdown

Task'lar aniq **tartibda** bajariladi. Har task'ning **Dependencies** maydonida oldin bajarilishi shart bo'lgan task ID'
lari ko'rsatilgan.

### T1 — Repo bootstrap

**Goal:** Go module va katalog strukturasini yaratish.

**Dependencies:** yo'q.

**Steps:**

1. `go mod init github.com/techgurulabs/samo` bajarish
2. `go.mod` ichida `go 1.23` direktiv ekanligini tekshirish; yo'q bo'lsa qo'shish
3. Quyidagi katalog va placeholder fayllarni yaratish (agar mavjud bo'lsa, tekshirish yetarli):

```
cmd/samo/
internal/
  config/
  server/
  telemetry/log/
configs/
deployments/docker/       # bo'sh, `.gitkeep`
test/integration/
.github/workflows/
bin/                      # gitignore'ga kiradi
```

4. `.gitignore` yaratish quyidagi mazmunda:

```
/bin/
*.test
*.out
coverage.*
.DS_Store
.idea/
.vscode/
```

5. `.gitkeep` fayllarni bo'sh kataloglarga qo'yish (`deployments/docker/`, `test/integration/`)

**Files:**

- Yaratiladi: `go.mod`, `.gitignore`, `.gitkeep`'lar
- O'zgartiriladi: yo'q

**Acceptance:**

- `go mod tidy` xatosiz ishlaydi
- `git status` barcha fayllarni ko'rsatadi
- `ls -la` yuqoridagi strukturani ko'rsatadi

---

### T2 — Dependencies

**Goal:** Kerakli Go paketlarni qo'shish.

**Dependencies:** T1.

**Steps:**

1. Quyidagi paketlarni `go get` qilish (aniq shu 4 ta, boshqa emas):

```
go get github.com/knadh/koanf/v2@latest
go get github.com/knadh/koanf/parsers/yaml@latest
go get github.com/knadh/koanf/providers/file@latest
go get github.com/knadh/koanf/providers/env@latest
```

2. `go mod tidy`
3. `go.sum` commit'ga kirishi kerak

**Files:**

- O'zgartiriladi: `go.mod`, `go.sum`

**Acceptance:**

- `go.mod` yuqoridagi 4 ta require directive'ga ega (plus indirect'lar)
- `go build ./...` hali hech qanday manba bo'lmagani uchun "no Go files" qaytarsa — OK

**Escalation trigger:** agar koanf v2'ning latest versiyasi plan'dagi kod namunalari bilan mos kelmasa (breaking API
change), to'xtat.

---

### T3 — Config skeleton

**Goal:** Minimal config schema va koanf-based loader (ADR-0003 ga to'liq mos).

**Dependencies:** T2.

**Steps:**

1. Fayl `internal/config/config.go` yaratish. Mazmuni:
    - Package `config`
    - Exported struct `Config`:
      ```go
      type Config struct {
          Server    ServerConfig    `koanf:"server"`
          Telemetry TelemetryConfig `koanf:"telemetry"`
      }
      ```
    - Exported struct `ServerConfig`:
      ```go
      type ServerConfig struct {
          Listen            string        `koanf:"listen"`
          ReadHeaderTimeout time.Duration `koanf:"read_header_timeout"`
          ReadTimeout       time.Duration `koanf:"read_timeout"`
          WriteTimeout      time.Duration `koanf:"write_timeout"`
          IdleTimeout       time.Duration `koanf:"idle_timeout"`
          MaxHeaderBytes    int           `koanf:"max_header_bytes"`
          ShutdownTimeout   time.Duration `koanf:"shutdown_timeout"`
      }
      ```
    - Exported struct `TelemetryConfig`:
      ```go
      type TelemetryConfig struct {
          Log LogConfig `koanf:"log"`
      }
      type LogConfig struct {
          Level  string `koanf:"level"`  // debug, info, warn, error
          Format string `koanf:"format"` // json, text
      }
      ```
    - Exported funksiya `Defaults() *Config` — prerequisites'dagi default qiymatlarni to'ldiradi va qaytaradi

2. Fayl `internal/config/loader.go` yaratish. Mazmuni:
    - Package `config`
    - Exported type `Loader struct { path string }`
    - Exported `New(path string) *Loader`
    - Exported `(*Loader).Load() (*Config, error)`:
        - `koanf.New(".")` instance yaratish
        - `Defaults()` bilan boshlash: `k.Load(confmap.Provider(defaultsMap(), "."), nil)`
            - **Eslatma:** `confmap.Provider` o'rniga `Defaults()` struct'ni field-by-field iterate qilib qo'shish ham
              mumkin; executor oson yo'lni tanlaydi, **lekin** default qiymatlar T3.step1.Defaults() bilan bir xil
              bo'lishi SHART
        - `file.Provider(l.path)` + `yaml.Parser()` orqali YAML yuklash
        - `env.Provider("SAMO_", ".", envTransform)` orqali env overlay (pastda §3.3)
        - `k.Unmarshal("", &cfg)`
        - `cfg.Validate()` chaqirish
        - Xato bo'lsa `fmt.Errorf("config: <step>: %w", err)` qaytarish

3. Fayl `internal/config/env.go` yaratish. Mazmuni:
    - `envTransform(key string) string` funksiyasi:
        - Prefiks `SAMO_` olib tashlanadi
        - Qolgan qism `strings.ToLower` qilinadi
        - `__` → `.` (nested) almashtiriladi
        - Misol: `SAMO_SERVER__LISTEN` → `server.listen`

4. Fayl `internal/config/validate.go` yaratish. Mazmuni:
    - Method `(*Config).Validate() error`
    - Tekshiruvlar (har fail uchun aniq error message):
        - `Server.Listen != ""` — aks holda `errors.New("server.listen required")`
        - `Server.ReadHeaderTimeout > 0` va `< 10*time.Minute` — aks holda error
        - `Server.ReadTimeout >= Server.ReadHeaderTimeout` — aks holda error
        - `Server.MaxHeaderBytes >= 1024` va `<= 10<<20` — aks holda error
        - `Server.ShutdownTimeout > 0` — aks holda error
        - `Telemetry.Log.Level` {`debug`, `info`, `warn`, `error`} ichida — aks holda error
        - `Telemetry.Log.Format` {`json`, `text`} ichida — aks holda error
    - Barcha error'lar `errors.Join`'dan foydalanib, fail-fast emas — hammasi bir martada qaytarilsin

5. Fayl `internal/config/config_test.go` yaratish. Mazmuni:
    - `TestDefaults_PopulatesNonZero` — barcha maydon > zero value
    - `TestLoader_Load_MinimalYAML` — `testdata/minimal.yaml`'dan yuklaydi, asserts
    - `TestLoader_Load_EnvOverride` — env'da `SAMO_SERVER__LISTEN=:9090` qo'yiladi, YAML `:8080` o'rniga `:9090`
      yuklanishi kerak
    - `TestValidate_MissingListen` — `Listen=""` holatida error
    - `TestValidate_InvalidLogLevel` — `Level="trace"` holatida error
    - Table-driven test format (CLAUDE.md commit stil)

6. `internal/config/testdata/minimal.yaml` yaratish:
   ```yaml
   server:
     listen: ":8080"
   telemetry:
     log:
       level: info
       format: json
   ```

**Files:**

- Yaratiladi: `internal/config/config.go`, `loader.go`, `env.go`, `validate.go`, `config_test.go`,
  `testdata/minimal.yaml`

**Acceptance:**

- `go build ./internal/config/...` xatosiz
- `go test ./internal/config/... -race` pass
- Coverage ≥ 70% (`go test -cover`)

---

### T4 — Logger

**Goal:** slog JSON handler'ni config'dan sozlash.

**Dependencies:** T3.

**Steps:**

1. Fayl `internal/telemetry/log/log.go` yaratish. Mazmuni:
    - Package `log`
    - Exported `New(cfg config.LogConfig, w io.Writer) (*slog.Logger, error)`:
        - `cfg.Level` → `slog.Level` map qilish (debug/info/warn/error)
        - `cfg.Format` ga qarab:
            - `json` → `slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl})`
            - `text` → `slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl})`
        - `slog.New(handler)` qaytarish
        - Default attribute'lar: `slog.String("app", "samo")` — har log line'da

2. Fayl `internal/telemetry/log/log_test.go` yaratish. Mazmuni:
    - `TestNew_JSON_Info` — JSON format, level info, `bytes.Buffer`ga yozib, output JSON parsable ekanligi va `app=samo`
      borligi tekshiriladi
    - `TestNew_Text_Debug` — text format, level debug
    - `TestNew_InvalidLevel` — error qaytarishi
    - `TestNew_InvalidFormat` — error qaytarishi

**Files:**

- Yaratiladi: `internal/telemetry/log/log.go`, `log_test.go`

**Acceptance:**

- `go test ./internal/telemetry/log/... -race` pass
- Coverage ≥ 80%

**Eslatma:** bu paket global `slog.Default()`'ni o'zgartirmaydi. `cmd/samo/main.go` uni chaqirib,
`slog.SetDefault(logger)` bilan o'rnatadi.

---

### T5 — HTTP server

**Goal:** `:8080`'da ishlaydigan HTTP server, `/healthz` endpoint, graceful shutdown.

**Dependencies:** T3, T4.

**Steps:**

1. Fayl `internal/server/server.go` yaratish. Mazmuni:
    - Package `server`
    - Exported type `Server` — `http.Server` ni o'rab oladi, `*slog.Logger` saqlaydi
    - Exported `New(cfg config.ServerConfig, logger *slog.Logger) *Server`:
        - `http.Server` yaratish va `cfg`'dagi barcha timeout'larni qo'shish
        - Handler — `http.NewServeMux()` bilan `/healthz` handler ro'yxatga olinadi
        - `MaxHeaderBytes` cfg'dan
        - `BaseContext` — `context.Background()` (default)
        - `ErrorLog` — `slog.NewLogLogger(logger.Handler(), slog.LevelError)` — `http.Server` stdlib logini slog'ga yo'
          naltirish
    - Exported `(*Server).Run(ctx context.Context) error`:
        - `ListenAndServe` goroutine'da ishga tushiriladi
        - `ctx.Done()` kutiladi — signal kelgach
        - `shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)` — cancel deferred
        - `srv.Shutdown(shutdownCtx)` chaqiriladi
        - `http.ErrServerClosed` xato holati — normal, nil qaytarish
        - Boshqa xato — wrap qilib qaytarish

2. Fayl `internal/server/health.go` yaratish. Mazmuni:
    - Package `server`
    - Exported `HealthHandler() http.Handler`:
        - `GET /healthz` → status 200, `Content-Type: application/json`, body `{"status":"ok"}`
        - Boshqa method → 405 Method Not Allowed

3. Fayl `internal/server/server_test.go` yaratish. Mazmuni:
    - `TestHealthHandler_GET` — `httptest.NewRecorder`, status 200, body JSON, `status=="ok"`
    - `TestHealthHandler_POST_MethodNotAllowed` — 405
    - `TestServer_Run_ShutdownOnContextCancel` — `context.WithCancel`, goroutine'da `Run`, `cancel()` → `Run` nil
      qaytarishi kerak, timeout 5s
    - `TestServer_Run_PortAlreadyInUse` — ikki server bir portda — ikkinchisi xato qaytarishi kerak (nil emas)

**Files:**

- Yaratiladi: `internal/server/server.go`, `health.go`, `server_test.go`

**Acceptance:**

- `go test ./internal/server/... -race` pass
- Coverage ≥ 75%

---

### T6 — Main binary

**Goal:** CLI entry point — flag parse, config load, logger init, server run.

**Dependencies:** T3, T4, T5.

**Steps:**

1. Fayl `cmd/samo/main.go` yaratish. Mazmuni:
    - Package `main`
    - `main()` funksiyasi:
        1. Flag'lar (stdlib `flag`):
            - `-config string` (default `""`, usage `"path to YAML config"`)
            - `-version bool` (default `false`, usage `"print version and exit"`)
        2. `flag.Parse()`
        3. Agar `-version` — `fmt.Println(Version)` va `os.Exit(0)`. `Version` — `var Version = "dev"` global; CI'da
           ldflags bilan override qilinadi
        4. Agar `-config == ""` — `fmt.Fprintln(os.Stderr, "-config flag required")`, `os.Exit(2)`
        5. `cfg, err := config.New(configPath).Load()` — xato bo'lsa stderr'ga yozib `os.Exit(1)`
        6. `logger, err := logpkg.New(cfg.Telemetry.Log, os.Stderr)` — xato bo'lsa stderr'ga yozib `os.Exit(1)`
        7. `slog.SetDefault(logger)`
        8. `logger.Info("samo starting", "version", Version, "listen", cfg.Server.Listen)`
        9. `signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)` — `ctx, stop`; `defer stop()`
        10. `srv := server.New(cfg.Server, logger)`
        11. `err := srv.Run(ctx)` — xato bo'lsa `logger.Error("server exited", "err", err)`, `os.Exit(1)`
        12. `logger.Info("samo stopped cleanly")`

2. Fayl `cmd/samo/version.go` yaratish. Mazmuni:
   ```go
   package main
   var Version = "dev"
   ```

**Files:**

- Yaratiladi: `cmd/samo/main.go`, `cmd/samo/version.go`

**Acceptance:**

- `go build -o bin/samo ./cmd/samo` muvaffaqiyatli
- `./bin/samo -version` "dev" chiqaradi
- `./bin/samo` (flag'siz) exit 2 va usage yozuv
- Import cycle yo'q (`go vet ./...` pass)

---

### T7 — Example config

**Goal:** `configs/example.yaml` — to'liq, kommentariyalangan, M1 schema'ga mos.

**Dependencies:** T3.

**Steps:**

1. `configs/example.yaml` yaratish. **Mazmuni aynan:**

```yaml
# Samo — example configuration (M1)
# Default qiymatlar bu yerda ko'rsatilgan. Boshqasi kerak bo'lsa env yoki
# shu faylni o'zgartiring. Env overlay namunasi: SAMO_SERVER__LISTEN=:9090

server:
  # HTTP listener manzili
  listen: ":8080"

  # HTTP server timeout'lari
  read_header_timeout: 5s
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 120s

  # Maksimal HTTP header hajmi (1 MiB)
  max_header_bytes: 1048576

  # Graceful shutdown uchun vaqt
  shutdown_timeout: 30s

telemetry:
  log:
    # debug, info, warn, error
    level: info
    # json yoki text
    format: json
```

**Files:**

- Yaratiladi: `configs/example.yaml`

**Acceptance:**

- `./bin/samo -config configs/example.yaml` ishga tushadi
- `curl -fsS http://127.0.0.1:8080/healthz` 200 qaytaradi

---

### T8 — Makefile

**Goal:** Reproducible build/test/lint/run.

**Dependencies:** T1.

**Steps:**

1. `Makefile` yaratish. **Mazmuni aynan** (tab'lar — literal tab, space emas):

```makefile
BINARY      := samo
MODULE      := github.com/techgurulabs/samo
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -s -w -X main.Version=$(VERSION)
PKG         := ./...
COVERAGE    := coverage.out

.PHONY: all build test race lint fmt vet tidy run clean ci help

all: lint test build

build: ## Binary yaratish (./bin/samo)
	@mkdir -p bin
	go build -trimpath -ldflags='$(LDFLAGS)' -o bin/$(BINARY) ./cmd/samo

test: ## Unit testlar
	go test -count=1 -covermode=atomic -coverprofile=$(COVERAGE) $(PKG)

race: ## Race detector bilan test
	go test -race -count=1 $(PKG)

lint: ## golangci-lint
	golangci-lint run

fmt: ## gofmt
	gofmt -l -w .

vet: ## go vet
	go vet $(PKG)

tidy: ## go mod tidy
	go mod tidy

run: build ## Build va run configs/example.yaml bilan
	./bin/$(BINARY) -config configs/example.yaml

clean: ## Build artifact'lari va coverage'ni o'chirish
	rm -rf bin/ $(COVERAGE)

ci: tidy fmt vet lint test race build ## CI lokal simulyatsiyasi

help: ## Mavjud target'lar
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
```

**Files:**

- Yaratiladi: `Makefile`

**Acceptance:**

- `make help` target ro'yxatini chiqaradi
- `make build` binary yaratadi
- `make ci` (T3–T7 tugagandan keyin) to'liq pass qiladi

---

### T9 — golangci-lint config

**Goal:** Lint qoidalari.

**Dependencies:** T1.

**Steps:**

1. `.golangci.yml` yaratish. **Mazmuni aynan:**

```yaml
run:
  timeout: 5m
  go: "1.23"

linters:
  disable-all: true
  enable:
    - errcheck
    - gosimple
    - govet
    - ineffassign
    - staticcheck
    - unused
    - bodyclose
    - misspell
    - gocritic
    - gofmt
    - goimports
    - revive
    - unconvert
    - unparam

linters-settings:
  revive:
    rules:
      - name: exported
        disabled: false
      - name: error-return
      - name: error-naming
      - name: if-return
      - name: var-declaration

issues:
  exclude-rules:
    - path: _test\.go
      linters:
        - errcheck
        - gocritic
  max-issues-per-linter: 0
  max-same-issues: 0
```

**Files:**

- Yaratiladi: `.golangci.yml`

**Acceptance:**

- `golangci-lint run` T3–T7 tugagach toza (0 issue)

---

### T10 — GitHub Actions CI

**Goal:** Har PR'da lint+test+build; main'ga push'da ham.

**Dependencies:** T8, T9.

**Steps:**

1. `.github/workflows/ci.yml` yaratish. **Mazmuni aynan:**

```yaml
name: ci

on:
  push:
    branches: [ main ]
  pull_request:
    branches: [ main ]

permissions:
  contents: read

jobs:
  lint:
    name: lint
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23.0"
          cache: true
      - name: golangci-lint
        uses: golangci/golangci-lint-action@v6
        with:
          version: v1.62.0
          args: --timeout=5m

  test:
    name: test
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23.0"
          cache: true
      - name: go mod download
        run: go mod download
      - name: unit test
        run: go test -count=1 -covermode=atomic -coverprofile=coverage.out ./...
      - name: race test
        run: go test -race -count=1 ./...
      - name: integration test
        run: go test -tags=integration -count=1 ./test/integration/...
      - name: upload coverage
        uses: actions/upload-artifact@v4
        with:
          name: coverage
          path: coverage.out

  build:
    name: build
    runs-on: ubuntu-latest
    needs: [ lint, test ]
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23.0"
          cache: true
      - name: build
        run: make build
      - name: smoke
        run: ./bin/samo -version
```

**Files:**

- Yaratiladi: `.github/workflows/ci.yml`

**Acceptance:**

- GitHub'ga push'dan keyin CI uchta job (lint, test, build) yashil
- `build` job'idagi smoke step `-version` to'g'ri chiqarishi

**Eslatma:** Remote target `git@github.com:techgurulabs/samo.git`. T10 scope'i shu milestone'da **local file** yaratish
bilan cheklanadi; haqiqiy `git push` va GitHub Actions run'ini ko'rish network/push bosqichi bo'lib, escalation
nuqtasi (§7 R2).

---

### T11 — Integration test

**Goal:** Binary'ni real process sifatida oxirgi-oxir smoke qilish; package behavior testlari esa T5 ichida `httptest`
bilan qoladi.

**Dependencies:** T6, T7, T8.

**Steps:**

1. Fayl `test/integration/healthz_test.go` yaratish. Mazmuni:
    - Package `integration_test`
    - Build tag: `//go:build integration` (first line), keyin bo'sh qator
    - `TestHealthz_ReturnsOK(t *testing.T)`:
        1. `go build -o bin/samo-test ./cmd/samo` — `exec.Command` orqali (`t.TempDir()` ishlatib binary tempga build
           qilinadi — repo'ni ifloslantirmaslik uchun)
        2. Free port topish: `net.Listen("tcp", ":0")` → port olish, close
        3. `exec.CommandContext` bilan binary'ni ishga tushirish, `-config` uchun test YAML `t.TempDir()`'da tuzilgan (
           listen topilgan portga moslangan)
        4. Stdout/stderr'ni `bytes.Buffer`'ga yozdirish
        5. 3 soniya kutish, har 100ms'da `GET /healthz` urinish (retry loop, max 30 attempts)
        6. Assert: response 200, body `{"status":"ok"}`
        7. `cmd.Process.Signal(syscall.SIGTERM)`, `cmd.Wait()` — exit code 0 kutilmoqda, max 10s
        8. Har assertion fail — `t.Logf("server logs:\n%s", stderr.String())`

2. `Makefile`'ga target qo'shish (T8'ni yangilash):

```makefile
.PHONY: all build test test-integration race lint fmt vet tidy run clean ci help

test-integration: build ## Integration smoke testlar
	go test -tags=integration -count=1 ./test/integration/...
```

Hamda `ci` targetni yangilash: `ci: tidy fmt vet lint test race build test-integration`.

**Files:**

- Yaratiladi: `test/integration/healthz_test.go`
- O'zgartiriladi: `Makefile`

**Acceptance:**

- `make test-integration` pass (lokal)
- Test `-race` build tag bilan ham ishlashi shart emas (optional)

---

### T12 — README

**Goal:** Build va run yo'riqnomasi, loyihaning hozirgi holati.

**Dependencies:** T1–T11 tugaganligi.

**Steps:**

1. `README.md` yaratish. **Struktura majburiy:**

```markdown
# Samo — L7 Load Balancer

> Go'da yozilgan L7 HTTP load balancer. Status: **M1 — Foundation** (skelet + healthz).

## Hozirgi holat

- [x] M1 — Foundation: binary ishga tushadi, `/healthz` endpoint
- [ ] M2 — Reverse proxy core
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
```

**Files:**

- Yaratiladi: `README.md`

**Acceptance:**

- Har komand README'dan copy-paste qilinsa, terminal'da ishlaydi

---

## 4. Deliverables checklist

Executor har task tugagach quyidagi checkbox'ni `[x]` qiladi. Milestone tayyor bo'lganda hammasi belgilangan:

- [ ] **T1** Repo bootstrap (`go.mod`, kataloglar, `.gitignore`)
- [ ] **T2** Dependencies (koanf v2 + 3 provider)
- [ ] **T3** Config skeleton (config, loader, env, validate, test'lar)
- [ ] **T4** Logger (slog JSON/text handler, test'lar)
- [ ] **T5** HTTP server (`/healthz`, graceful shutdown, test'lar)
- [ ] **T6** Main binary (`cmd/samo`, flag parse, wiring)
- [ ] **T7** Example config (`configs/example.yaml`)
- [ ] **T8** Makefile
- [ ] **T9** `.golangci.yml`
- [ ] **T10** GitHub Actions CI (`ci.yml`)
- [ ] **T11** Integration test (`test/integration/healthz_test.go`)
- [ ] **T12** README
- [ ] `make ci` lokal pass
- [ ] GitHub Actions CI main branch'da yashil (push/merge'dan keyin)

---

## 5. Verification (end-to-end)

Milestone acceptance'ni tasdiqlash uchun **aynan shu ketma-ketlik**:

```bash
# 1. Clean build
make clean
make ci

# 2. Binary version
./bin/samo -version          # kutilgan: dev (yoki git describe natijasi)

# 3. Ishga tushirish
./bin/samo -config configs/example.yaml &
SAMO_PID=$!

# 4. Healthz
sleep 1
curl -fsS -o /tmp/resp.json -w "%{http_code}\n" http://127.0.0.1:8080/healthz
# kutilgan stdout: 200
cat /tmp/resp.json
# kutilgan: {"status":"ok"}

# 5. Graceful shutdown
kill -TERM "$SAMO_PID"
wait "$SAMO_PID"
echo "exit code: $?"
# kutilgan: 0

# 6. Env overlay
SAMO_SERVER__LISTEN=":9091" ./bin/samo -config configs/example.yaml &
SAMO_PID=$!
sleep 1
curl -fsS -w "%{http_code}\n" http://127.0.0.1:9091/healthz
# kutilgan: 200
kill -TERM "$SAMO_PID"
wait "$SAMO_PID"
```

Agar barcha step'lar kutilgan natija chiqarsa, **M1 Completed**.

---

## 6. Commit strategiyasi

- Har task bitta commit (`feat:`, `test:`, `chore:`, `docs:` — CLAUDE.md Conventional Commits)
- Commit message'lar inglizcha (loyihada standart)
- Task ID commit subject'da: `feat(config): T3 koanf-based loader`
- **Squash yo'q** — M1 tarixini saqlaymiz, diplomda referens bo'ladi

**Mustaqil PR sifatida taqdim etilmaydi** — M1 bitta branch (`m1-foundation`) bo'ladi, T1-T6 / T7-T12 ga bo'linmaydi,
barcha task'lar tugagach bitta merge bilan main'ga olinadi.

---

## 7. Risks & escalation

Executor quyidagi hollarda **to'xtab, foydalanuvchiga murojaat qiladi**:

| #  | Hodisa                                                                                | Aksiya                                                                               |
|----|---------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------|
| R1 | koanf v2 latest API plan namunalariga mos kelmasa                                     | To'xtat, API mismatch'ni xabar qil, yangi versiya bilan kelishish so'ra              |
| R2 | `techgurulabs/samo` remote'iga push yoki GitHub Actions verification bajarib bo'lmasa | T10 faylini lokal yaratib qo'y, push/remote verification step'ni skip qil, xabar qil |
| R3 | Go 1.23 environment'da mavjud emas                                                    | To'xtat, Go version qo'llab-quvvatlash uchun plan yangilanishini so'ra               |
| R4 | `make ci` pass qilsa-da, haqiqiy GitHub CI fail bo'lsa                                | Log'ni yig'ib xabar qil, fix strategiyasi so'ra                                      |
| R5 | Task bajarilayotganda plan'da yozilmagan fayl kerak bo'lsa                            | To'xtat, plan update so'ra                                                           |
| R6 | Coverage 70%'dan past bo'lsa                                                          | Qaysi joylarda test yetishmasligini xabar qil, task'ni kengaytirishni so'ra          |
| R7 | Integration test flaky bo'lsa (retry bilan ham)                                       | Log yig', flaky sababini tushuntirish va fix strategiyasi so'ra                      |

**Executor o'zicha qaror qabul qilmaydi.** Noaniqlik — to'xtash sababi.

---

## 8. References

- [`CLAUDE.md`](../../../CLAUDE.md) — loyiha konteksti, tanlovlar, repo struktura
- [`docs/DESIGN.md`](../../DESIGN.md) — arxitektura, §4 komponentlar
- [`docs/MVP-ROADMAP.md §4 M1`](../../MVP-ROADMAP.md) — M1 deliverables va acceptance
- [`docs/adr/0001-plugin-middleware-architecture.md`](../../adr/0001-plugin-middleware-architecture.md) — middleware
  pattern (M2'da ishlatilinadi)
- [`docs/adr/0002-http-library-choice.md`](../../adr/0002-http-library-choice.md) — `net/http` tanlovi
- [`docs/adr/0003-config-format-and-loader.md`](../../adr/0003-config-format-and-loader.md) — koanf + YAML
- Go `net/http` — https://pkg.go.dev/net/http
- `koanf/v2` — https://github.com/knadh/koanf
- `golangci-lint` — https://golangci-lint.run
- Conventional Commits — https://www.conventionalcommits.org/
