# 10 — Development Guide

## Prerequisites

- Go 1.22+ (`brew install go` / apt / dnf)
- Node 20+ + npm
- Docker (for integration tests; optional for unit tests)
- Make

## Local loop

```bash
# Terminal 1 — API on :8080 (SQLite in .devdata)
make dev-api
# Terminal 2 — Vite dev server on :5173, proxies /api → :8080
make dev-web
```

`make dev-api` sets `AETHER_ADMIN_USERNAME=admin AETHER_ADMIN_PASSWORD=admin`
and a local data dir, so the UI runs against real APIs with zero setup.

## Testing

```bash
make test        # go test ./...
make lint        # go vet ./...
make build       # static binary with embedded frontend
```

Integration tests that require Docker/nginx are kept behind build tags
(`//go:build integration`) and run on the VM.

## Conventions

- **Clean architecture:** domain defines interfaces; application implements
  use cases; infrastructure provides adapters. Inner packages never import
  outer ones — `internal/domain` has no internal imports.
- **Interfaces first:** any external system (git, docker, nginx, SCM) is
  reached through a small interface in `internal/domain` so it can be
  mocked in tests.
- **Structured logging:** `log/slog` JSON handler; never log secrets or env
  values. Add request context (`request` middleware) to every handler log.
- **Errors:** sentinel errors in `application` (`ErrNotFound`,
  `ErrInvalidCredentials`); handlers map them to HTTP codes.
- **Migration rule:** never edit an applied `migrations/NNN_*.sql`; add a
  new file.
- **Tests beside code:** `x_test.go` in the same package; prefer table
  tests; keep tests hermetic (temp dirs, real SQLite in-memory file).

## Adding a deployment type

1. Add the `DeploymentType` constant in `internal/domain`.
2. Implement `Builder` and `Deployer` in `internal/infrastructure/docker`
   (or a new adapter).
3. Register both in `cmd/aetherdeploy/main.go`.
4. Add a validation case in `application/project.go`.
5. Add a test for the builder and an end-to-end project test.

## Debugging

- `AETHER_DATA_DIR=/tmp/x AETHER_ADMIN_PASSWORD=x go run ./cmd/aetherdeploy serve`
- `journalctl -u aetherdeploy -f` on the VM.
- Frontend: open Network tab, watch SSE `…/logs/stream` frames.
- SQLite: `sqlite3 /var/lib/aetherdeploy/aetherdeploy.db '.tables'`.
