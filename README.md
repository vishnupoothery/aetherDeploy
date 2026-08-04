# AetherDeploy

Lightweight, self-hosted deployment platform for small projects and small teams.
One binary. SQLite. Docker. Nginx. GitHub webhooks. **No Kubernetes.**

Install on a Linux VM, connect GitHub repos, and AetherDeploy builds, deploys,
health-checks, and reverse-proxies your apps automatically — with live logs,
a dashboard, and a one-command installer.

## Highlights

- **Single static binary** — Go + `go:embed`, CGO-free, <100 MB RAM idle
- **Zero-dependency DB** — SQLite (WAL), embedded migrations
- **Clean architecture** — strict ports & adapters, plugin extension points
- **Deploy types** — Docker Compose, Dockerfile, Go, Node, Python, Static
- **GitHub webhooks** — HMAC-verified, branch-filtered, delivery history
- **Auto Nginx** — vhost generation, websockets, gzip, HTTPS redirect, reload
- **Real-time logs** — SSE streaming, search, export
- **Worker queue** — retry, cancel, status lifecycle, dashboard
- **One-line installer + systemd** unit

## Quick start

```bash
# On the VM:
sudo bash -c "$(curl -fsSL https://example.com/install.sh)"

# Open http://<vm>:8080, sign in (default admin/admin or AETHER_ADMIN_PASSWORD),
# add a project, copy its webhook URL + secret into GitHub.
```

Local development:

```bash
make dev-api    # API on :8080 (SQLite in .devdata)
make dev-web    # Vite UI on :5173, proxying /api
```

## Documentation

See [`docs/00-README.md`](docs/00-README.md) — 15 guides covering
architecture, schema, API, UI, sequence/deployment diagrams, security,
installation, development, plugins, troubleshooting, backup, upgrades, and
production.

## Repository layout

```
cmd/aetherdeploy/   CLI (serve | init | hash-password | version)
internal/
  domain/           entities + port interfaces + provider registry
  application/      use cases (auth, projects, deployments, webhooks…)
  repository/       sqlite persistence + migrations
  infrastructure/   git · docker · nginx · scm · health · metrics adapters
  queue/            in-process worker pool
  pipeline/         build → deploy → health → proxy orchestration
  delivery/         HTTP routes, middleware, SSE hub
web/                embedded frontend build
frontend/           React + Vite + Tailwind SPA
deploy/             install.sh, systemd unit, example config
docs/               documentation set
```

## Project goals

- Extremely lightweight, easy to install and understand
- No Kubernetes; one Linux VM; minimal dependencies
- Production-ready with excellent docs
- Incremental implementation, long-term maintainability

## Roadmap (future)

Multiple VMs + remote agents · rollbacks · GitLab/Gitea/Bitbucket ·
notifications · Let's Encrypt · RBAC · plugin marketplace

## License

Apache-2.0.