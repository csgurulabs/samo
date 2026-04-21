BINARY      := samo
MODULE      := github.com/techgurulabs/samo
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -s -w -X main.Version=$(VERSION)
PKG         := ./...
COVERAGE    := coverage.out

.PHONY: all build test test-integration race lint fmt vet tidy run clean ci help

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

help: ## Mavjud target'lar
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
