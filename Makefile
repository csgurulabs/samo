BINARY      := samo
MODULE      := github.com/techgurulabs/samo
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -s -w -X main.Version=$(VERSION)
PKG         := ./...
COVERAGE    := coverage.out

.PHONY: all build test test-integration race lint fmt vet tidy run clean ci help demo-up demo-down demo-logs load-test metrics

all: lint test build

build: ## Binary yaratish (./bin/samo)
	@mkdir -p bin
	go build -trimpath -ldflags='$(LDFLAGS)' -o bin/$(BINARY) ./cmd/samo

test: ## Unit testlar
	go test -count=1 -covermode=atomic -coverprofile=$(COVERAGE) $(PKG)

test-integration: build ## Integration smoke testlar
	go test -tags=integration -count=1 ./test/integration/...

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

ci: tidy fmt vet lint test race build test-integration ## CI lokal simulyatsiyasi

COMPOSE_FILE := deployments/docker/compose.yaml

demo-up: ## Demo stack'ni ishga tushirish (samo + 3 backend)
	docker compose -f $(COMPOSE_FILE) up --build -d
	@echo "samo:    http://127.0.0.1:8080/"
	@echo "healthz: http://127.0.0.1:8080/healthz"
	@echo "metrics: http://127.0.0.1:8080/metrics"

demo-down: ## Demo stack'ni to'xtatish va tozalash
	docker compose -f $(COMPOSE_FILE) down --volumes --remove-orphans

demo-logs: ## Demo stack log'lari (follow)
	docker compose -f $(COMPOSE_FILE) logs -f

RATE      ?= 500
DURATION  ?= 30s
LOAD_OUT  := test/load/results/$(shell date -u +%Y%m%dT%H%M%SZ).txt

load-test: ## Vegeta-based baseline benchmark (500 qps × 30s default)
	@command -v vegeta >/dev/null || { echo "vegeta not installed: go install github.com/tsenart/vegeta/v12@latest"; exit 1; }
	@mkdir -p test/load/results
	@echo "Rate: $(RATE) qps, Duration: $(DURATION)"
	@echo "Make sure 'make demo-up' is running."
	vegeta attack \
	  -rate=$(RATE) \
	  -duration=$(DURATION) \
	  -targets=test/load/targets.txt \
	  | tee $(LOAD_OUT).bin \
	  | vegeta report -type=text \
	  | tee $(LOAD_OUT)

metrics: ## Ishlayotgan samo'dan /metrics ni chiqarish
	curl -s http://127.0.0.1:8080/metrics

help: ## Mavjud target'lar
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
