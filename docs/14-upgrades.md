# 14 — Upgrade Strategy

## Versioning

Semantic versioning (`vX.Y.Z`). The schema version is tracked separately in
the database, so **database migrations are independent of releases**.

## Safe upgrade path

```bash
# 1. backup (docs/13) — always
sudo sqlite3 /var/lib/aetherdeploy/aetherdeploy.db ".backup /backups/pre-upgrade.db"

# 2. replace binary (keep config + data)
sudo install -m 0755 ./bin/aetherdeploy /usr/local/bin/aetherdeploy

# 3. restart; migrations run automatically on start
sudo systemctl restart aetherdeploy

# 4. verify
curl -fsS http://127.0.0.1:8080/api/health
sudo journalctl -u aetherdeploy -n 20
```

## Migration mechanics

- `internal/repository/migrations/*.sql` are applied in filename order at
  startup inside a transaction each.
- Downgrades are **not** supported; to roll back, restore the pre-upgrade
  database snapshot and the previous binary.
- Forward-only policy: `NNN_*` files are immutable once released.

## Frontend

The SPA is embedded in the binary — no separate deploy step. Build via
`make build` (runs `npm run build` into `web/dist`).

## Multi-instance notes

AetherDeploy is designed for a single VM; the deployment queue is
in-process. Do not run two instances against the same SQLite file —
WAL serializes but webhook deliveries would be ambiguous.

## Checklist per release

1. `make test && make lint`
2. `make build` and smoke-test on a VM
3. Backup database on production
4. Deploy binary, restart, verify health + one manual deploy
