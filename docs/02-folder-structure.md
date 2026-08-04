# 02 — Folder Structure

```
aetherdeploy/
├── cmd/aetherdeploy/            # entrypoint: serve | init | hash-password | version
│   └── main.go                  # DI wiring, config load, graceful shutdown
├── internal/
│   ├── config/                  # config.go — YAML + AETHER_* env overrides
│   ├── domain/                  # models.go, ports.go, plugin.go, time.go
│   ├── application/             # auth.go, project.go, deployment.go,
│   │                            # webhook.go, dashboard.go, settings.go, app.go
│   ├── repository/              # repository.go (open/migrate) + *_repo.go,
│   │   └── migrations/          # 001_init.sql …
│   ├── infrastructure/
│   │   ├── git/                 # mirror clone/fetch, checkout, ref resolve
│   │   ├── docker/              # CLI wrapper, builders, deployers
│   │   ├── nginx/               # vhost generator, reload, status
│   │   ├── scm/                 # GitHub webhook provider
│   │   ├── health/              # HTTP health checker
│   │   └── metrics/             # /proc metrics + darwin fallback
│   ├── queue/                   # in-memory worker pool + cancellation
│   ├── pipeline/                # deployment orchestration
│   └── delivery/
│       ├── http/                # server.go — routes + handlers
│       ├── middleware/          # auth, logging, recover
│       └── sse/                 # event-stream hub
├── web/                         # go:embed of the built SPA
│   └── dist/                    # frontend build output (gitignored source)
├── frontend/                    # React + Vite + Tailwind
│   └── src/
│       ├── api/                 # types.ts, client.ts (fetch + SSE)
│       ├── components/          # Layout, StatusBadge
│       ├── hooks/               # useAuth
│       └── pages/               # Login, Dashboard, Projects, ProjectDetail,
│                                # Deployments, DeploymentDetail, Settings
├── deploy/                      # install.sh, systemd unit, example config
├── docs/                        # this documentation set
├── .github/workflows/           # CI
└── Makefile
```

## Package rules

- `internal/domain` — no imports of other internal packages.
- `internal/application` — depends on domain only (plus config for secret gen).
- `internal/infrastructure/*` — depend on domain only.
- `internal/delivery/http` — depends on application + middleware + sse + web.
- Tests live beside their package (`_test.go`).
