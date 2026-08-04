# 15 — Production Deployment Guide

## Recommended topology

```
                     Internet
                      │ TLS (certbot / managed LB / CDN)
                      ▼
                host nginx :80/443
                 │                                  ┌── aetherdeploy UI/API :8080 (loopback only)
                 │  proxy_pass 127.0.0.1:PORT ◄─────┤   (reverse proxy vhosts served from nginx)
                 │                                  │
                 │  project containers ─────────────┘
                 │
                 └── static sites (nginx root)
```

AetherDeploy publishes project ports to `127.0.0.1` only; host nginx is the
sole public entry point. TLS terminates at nginx (certbot) or at an upstream
load balancer / CDN.

## Step 1 — VM sizing

| Resource | Budget |
|----------|--------|
| RAM | ≥ 1 GB (AetherDeploy idle ~< 100 MB) |
| CPU | 1–2 vCPU; builds are the bottleneck — raise `queue.workers` accordingly |
| Disk | ≥ 10 GB + build/image cache headroom |
| OS | Debian 12 / Ubuntu 24.04 / Rocky 9 |

## Step 2 — install + TLS

```bash
sudo bash -c "$(curl -fsSL https://example.com/install.sh)"

# HTTPS front (certbot for nginx)
sudo apt install -y certbot python3-certbot-nginx
sudo certbot --nginx -d <your-domain>

# Firewall: only SSH + web ports
sudo apt install -y ufw
sudo ufw allow OpenSSH
sudo ufw allow 'Nginx Full'
sudo ufw --force enable
```

To reach the web UI through nginx on 443 instead of exposing :8080:

```nginx
server {
  server_name aetherdeploy.example.com;
  location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
  }
}
```

Run `certbot --nginx` again afterward to cover it.

## Step 3 — secrets & repository access

- For private repositories, use a fine-grained GitHub token (read-only
  `Contents` + `Metadata`) or a deploy SSH key, embedded in the clone URL or
  via the git credential helper on the box. The webhook secret is stored per
  project and must match GitHub exactly.
- Rotate `AETHER_ADMIN_PASSWORD` and `auth.jwt_secret` periodically.
- Keep `config.yml` mode `0600` and out of version control.

## Step 4 — monitoring

- Liveness: `curl http://127.0.0.1:8080/api/health` (cron/systemd timer).
- Metrics + status: `GET /api/dashboard` (CPU, RAM, disk, docker, nginx,
  queue, containers).
- Logs: `journalctl -u aetherdeploy -f`, plus per-deployment logs in the UI.
- Backups: schedule per docs/13.

## Step 5 — capacity & operations

- Raise `queue.workers` if deployments queue up (one worker = one full
  pipeline).
- Prune build cache nightly:
  ```bash
  docker system prune -af --filter "until=72h"
  ```
- Watch `mirrors/` disk usage; delete per-project mirror + redeploy
  (`Deploy now`) to rebuild it.

## Step 6 — security hygiene

- Keep :8080 loopback-only at the firewall.
- Audit `Settings → Webhook activity` for unexpected deliveries.
- Review secrets handling guidance in docs/08.

## Rollback & SLAs

- Single VM means the restart window is the outage window; keep the previous
  binary and a database snapshot for near-instant rollback (docs/14).
- Options for higher availability: run AetherDeploy on the primary, and on
  standby keep only the static + compose artifacts unmanaged.