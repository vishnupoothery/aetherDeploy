# 12 — Troubleshooting

## Service state

| Symptom | Cause / Fix |
|---------|-------------|
| `systemctl status aetherdeploy` inactive | Not enabled: `systemctl enable --now aetherdeploy` |
| Crash loop (`RestartSec=5`) | `journalctl -u aetherdeploy -n 100`; usually bad config path or DB permission |
| `no JWT secret configured` | Set `auth.jwt_secret` (or `AETHER_JWT_SECRET`), delete the settings row or keep it consistent |
| `read-only file system` on start | `ProtectSystem=strict` + missing `ReadWritePaths`; ensure `/var/lib/aetherdeploy` and `/etc/aetherdeploy` are in the unit |

## Webhooks

| Symptom | Cause / Fix |
|---------|-------------|
| GitHub shows "We couldn't deliver…" | VM not reachable / port 8080 firewalled; check `curl http://<vm>:8080/api/health` |
| Delivery marked `invalid_signature` | Secret mismatch — regenerate project secret and update GitHub; confirm content type is `application/json` |
| No deployment on push | Branch mismatch (`branch_mismatch` event), auto-deploy off, or wrong project id in URL |
| Payload URL 404 | Project id in URL wrong; verify `…/api/webhooks/github/<id>` |

## Deployments

| Symptom | Cause / Fix |
|---------|-------------|
| `no builder registered for "X"` | Deployment type unsupported or builder not registered — check binary version |
| `git … : exit status 128` | Repo URL wrong, private repo without deploy key, or `mirror_dir` not writable |
| `docker … permission denied` | Service user missing from `docker` group: `sudo usermod -aG docker aetherdeploy` + restart |
| `port is already allocated` | Previous container still bound: restart container manager or stop the old container (`docker rm -f aetherdeploy_<app>`) |
| Health check fails after deploy | Wrong `health_check.path`/port, app needs more startup time (raise `retries`), or app binds a different port than `out_port` |
| `compose up` fails | Compose file uses services not on the shared network — set `network: aetherdeploy` or leave compose defaults; check `docker compose -p <name> up` manually |
| Deployment stuck `queued` | Worker count 0? (`queue.workers`); restart service |

## UI / API

| Symptom | Cause / Fix |
|---------|-------------|
| Login returns 401 repeatedly | Wrong password, or first boot without `AETHER_ADMIN_PASSWORD` — the admin is only created if no users exist |
| Logs not streaming | SSE blocked by proxy buffering — add `proxy_buffering off` in your nginx for `/api/deployments/` or rely on 2 s polling |
| Dashboard shows Docker unreachable | Docker not installed/running on the VM, or socket path wrong in config |
| Static site 404 | Domain not pointed at the VM, or `web_root` mismatch; check generated vhost in `/etc/aetherdeploy/nginx/` |

## General

- Reset the data store: stop service, move `/var/lib/aetherdeploy/aetherdeploy.db`
  aside, restart (fresh install state).
- `nginx -t` after manual edits; AetherDeploy runs it before every reload.
- Check logs: `journalctl -u aetherdeploy -f`, and per-deployment logs in
  the UI (Export button).
