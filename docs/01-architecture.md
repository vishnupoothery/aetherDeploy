# 01 — Architecture

## Overview

AetherDeploy is a **single static Go binary** that runs a REST API, an embedded
React web UI, a worker queue, and orchestration clients for Git, Docker, and
Nginx. It is designed to run on **one Linux VM** with less than 100 MB of RAM
idle.

```
                         ┌──────────────────────────────────────────┐
   Browser  ───────────► │  HTTP delivery layer (net/http)          │
                         │   ● embedded SPA + REST /api/*           │
                         │   ● JWT auth, SSE log streaming          │
                         └──────────────┬───────────────────────────┘
                                        │ application services
                    ┌───────────────────▼────────────────────┐
                    │   application layer (use cases)        │
                    │   auth · projects · deployments        │
                    │   webhooks · dashboard · settings      │
                    └───────┬───────────────┬───────────────┘
                            │               │  ports
               ┌────────────▼─────────┐  ┌──▼──────────────────────────┐
               │  domain contracts    │  │  worker queue + pipeline     │
               │  (interfaces only)   │  │  build → deploy → health     │
               └────────────┬─────────┘  └──────────────┬───────────────┘
                            │                            │
                        sqlite repo            ┌─────────┴──────────────┐
                        (modernc, WAL)         git · docker · nginx · sse
```

## Layers (clean architecture)

| Layer | Package | Responsibility | Depends on |
|-------|---------|----------------|------------|
| Domain | `internal/domain` | Entities + port interfaces, registry | Nothing |
| Application | `internal/application` | Use cases, orchestration, queue handler | Domain |
| Repository | `internal/repository` | SQLite persistence, migrations | Domain |
| Infrastructure | `internal/infrastructure/*` | Git/Docker/Nginx/SCM/metrics adapters | Domain |
| Delivery | `internal/delivery/*` | HTTP handlers, middleware, SSE hub | Application |
| Composition | `cmd/aetherdeploy` | DI wiring, config, graceful shutdown | Everything |

**Dependency rule:** inner layers never import outer layers. The
`domain` package must compile with zero external dependencies beyond small
utility libraries, keeping the adapter boundaries explicit and testable.

## Request flow

HTTP → middleware (JWT, logging, recover) → handler → application service →
domain interface → adapter (SQLite/Docker/Git/Nginx). Side effects like
deployment are pushed onto the **in-memory worker queue**; the pipeline then
performs long-running steps and streams progress lines to SQLite + SSE.

## Key decisions

- **stdlib `net/http`** with Go 1.22 `ServeMux` method+wildcard routes.
- **`modernc.org/sqlite`** (pure Go) → CGO-free static binary.
- **Docker control via the `docker` CLI** (exec), not the SDK — smaller
  dependency tree; isolated behind interfaces so it can be swapped.
- **In-process queue** with durable state in SQLite — no external broker.
- **Embedded frontend** (`web/dist`) → one distributable binary.
- **Logs in SQLite** → simple search, export, and SSE fan-out.

## Plugin extension points

`internal/domain/plugin.go` defines typed provider registries for Builders,
Deployers, HealthCheckers, reverse proxies, SCM providers, notifiers, auth,
and storage. The pipeline resolves implementations purely through the
registry, so new deployment types are additive.

## See also

- [02 — Folder structure](02-folder-structure.md)
- [06 — Sequence diagrams](06-sequence-diagrams.md)
- [07 — Deployment diagram](07-deployment-diagram.md)