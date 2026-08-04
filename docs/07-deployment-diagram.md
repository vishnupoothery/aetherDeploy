# 07 — Deployment Topology

## Single VM (recommended)

```
                    ┌──────────────────────────── Linux VM ───────────────────────────┐
                    │                                                                 │
 Browser ◄───────────────────────────────────►  aetherdeploy.service  (systemd)       │
   HTTPS/HTTP ─────────► :80 (nginx)               │ user: aetherdeploy               │
                       │                           │ binary: /usr/local/bin/…        │
              ┌───────────────────┐                │ data:  /var/lib/aetherdeploy    │
              │   host nginx      │◄───────────────┤   ├─ aetherdeploy.db (SQLite)   │
              │ (system-level)    │                │   ├─ mirrors/  (git mirrors)    │
              │ vhost per project │                │   ├─ works/    (checkouts)      │
              └────────┬──────────┘                │   └─ webroot/  (static sites)   │
                       │ proxy_pass 127.0.0.1:PORT ├─────────────────────────────┐    │
                       ▼                            │  ┌──────────────────────────▼┐  │
              ┌─────────────────────────┐          └──┤  Docker daemon             │  │
              │  project containers     │             │  ├─ aetherdeploy network   │  │
              │  (docker run/compose,   │  hosted     │  ├─ aetherdeploy_<app>     │  │
              │   published to 127.0.0.1)◄───────────►└─── for image builds        │  │
              └─────────────────────────┘             └───────────────────────────┘  │
                    └──────────────► git fetch/checkout from GitHub (webhooks)  ◄────┘
```

Key points:
- The AetherDeploy process never listens publicly on a container port;
  containers publish to `127.0.0.1` and host nginx is the sole front door.
- Docker CLI (`docker`) talks to the local socket; the service user is in
  the `docker` group.
- Git mirrors store full refs so webhook deployments checkout the exact SHA.
- Health probes hit `http://127.0.0.1:<target-port><path>`.

## Process model

```
┌──────────────────────── aetherdeploy ─────────────────────────┐
│ goroutine: HTTP server (REST + SPA + SSE)                     │
│ goroutine x N: queue workers → pipeline per job               │
│ data: SQLite (WAL) · SSE hub · in-memory FIFO                 │
└──────────────────────────────────────────────────────────────┘
```

## Deployment types → runtime mapping

| Type | Build | Run |
|------|-------|-----|
| docker-compose | none (checkout) | `docker compose -p <name> up -d --build` (+ `.env`) |
| dockerfile | `docker build` from repo Dockerfile | `docker run -d` on shared network |
| go-binary | generated multi-stage Dockerfile (build → scratch/alpine) | container |
| node | generated Dockerfile (`npm run build`, CMD dist/main.js) | container |
| python | generated Dockerfile (pip install + gunicorn) | container |
| static | copy to `webroot/<name>` | nginx `root` + SPA fallback |

## See also

- [09 — Installation](09-installation.md)
- [15 — Production](15-production.md)