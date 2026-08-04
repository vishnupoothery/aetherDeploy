# 13 — Backup & Restore

## What to back up

| Path | Contents |
|------|----------|
| `/var/lib/aetherdeploy/aetherdeploy.db` | projects, deployments, logs, events, users, settings |
| `/etc/aetherdeploy/config.yml` | config + JWT secret (keep, or restore admin password separately) |
| `/var/lib/aetherdeploy/mirrors/` | git mirrors (rebuildable; optional) |
| `/var/lib/aetherdeploy/webroot/` | static deployments (rebuildable from git; optional) |

The git mirrors, webroot and containers are **rebuildable artifacts** — only
the SQLite database and config are source of truth.

## Online backup (recommended)

```bash
# sqlite WAL allows a safe backup while the service runs:
sqlite3 /var/lib/aetherdeploy/aetherdeploy.db ".backup /backups/aetherdeploy-$(date +%F).db"
# config
cp /etc/aetherdeploy/config.yml /backups/
# optional rebuildable dirs (cheap: tar them)
tar czf /backups/aetherdeploy-extra-$(date +%F).tgz -C /var/lib/aetherdeploy mirrors webroot
```

Schedule with cron/systemd timer; encrypt the backup target.

## Restore

```bash
sudo systemctl stop aetherdeploy
# replace db (config first so the JWT secret matches)
sudo install -o aetherdeploy -g aetherdeploy /backups/aetherdeploy-<date>.db \
     /var/lib/aetherdeploy/aetherdeploy.db
sudo systemctl start aetherdeploy
```

## Point-in-time guarantees

- Logs and deployments are append-only; restoring an old db snapshot
  drops newer rows.
- A full redeploy is possible without a mirror backup: delete
  `mirrors/`, start a manual deploy for each project, and nginx vhosts
  regenerate on the next deploy. To regenerate vhosts without code
  changes, run `Deploy now` once per project.

## Disaster recovery

1. Fresh install (docs/09).
2. Stop service, restore db + config.
3. `systemctl start aetherdeploy`.
4. Verify: `curl /api/health`, login, list projects; trigger one
   manual deploy per project.
