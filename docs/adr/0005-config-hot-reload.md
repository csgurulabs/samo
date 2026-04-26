# ADR 0005: Config Hot Reload

- **Status:** Accepted
- **Date:** 2026-04-26
- **Related:** M5 Observability + Hot Reload

## Context

Samo M5 needs runtime observability and operational reloads without restarting the process. Backend
lists, balancing mode, health settings, TLS certificates, and log level are expected to change during
operations. Listener shape and handler topology are more expensive to mutate safely.

## Decision

Use `SIGHUP` as the only M5 reload trigger. On each signal, Samo reloads the YAML config through the
same validation path used at startup, builds a fresh backend pool, balancer, and active checker, then
swaps them through `internal/runtime.Runtime` using an atomic revision pointer.

Reloadable fields:

- `backends`
- `balancer`
- `health.active.*`
- `health.passive.*`
- `telemetry.log.level`
- `server.tls.cert_file` and `server.tls.key_file`

Non-reloadable fields are accepted by the config parser but ignored at runtime with a warning:

- `server.listen`
- server timeout and header size settings
- `server.shutdown_timeout`
- `server.tls.enabled`
- `server.tls.min_version`
- `telemetry.log.format`
- `telemetry.metrics.enabled` and `telemetry.metrics.path`

TLS certificate reload uses `tls.Config.GetCertificate` and an atomic certificate pointer. Log level
reload uses `slog.LevelVar`.

## Alternatives Considered

- `fsnotify` auto reload: useful post-MVP, but adds file watching edge cases outside M5 scope.
- Full process restart: simpler, but does not preserve in-flight work.
- Admin API or gRPC control plane: useful later, but too much surface area for MVP.

## Consequences

The reload model is simple and race-safe. In-flight requests finish on the revision they started with,
while new requests use the newest revision. The tradeoff is a limited reload subset: listener topology,
metrics endpoint path, and TLS mode still require process restart.
