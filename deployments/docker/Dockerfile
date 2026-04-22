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
