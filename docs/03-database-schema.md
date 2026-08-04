# 03 — Database Schema

SQLite, WAL mode, foreign keys on. Schema managed by embedded migrations in
`internal/repository/migrations/`; `_schema_version` tracks applied files.

## users

| Column | Type | Notes |
|--------|------|-------|
| id | INTEGER PK | autoincrement |
| username | TEXT UNIQUE | |
| password_hash | TEXT | bcrypt |
| role | TEXT | `admin` (RBAC future) |
| created_at | TEXT | RFC3339 |

## projects

| Column | Type | Notes |
|--------|------|-------|
| id | INTEGER PK | |
| name | TEXT UNIQUE | |
| repo_url | TEXT | git clone URL |
| branch | TEXT | default `main` |
| deployment_type | TEXT | `docker-compose` \| `dockerfile` \| `go-binary` \| `node` \| `python` \| `static` |
| build_type | TEXT | builder key (kept for SCM-agnostic builds) |
| build_config | TEXT JSON | module path, commands, out port, static path |
| env_json | TEXT JSON | `[{"key","value"}]` |
| webhook_secret | TEXT | HMAC-SHA256 secret per project |
| proxy_config | TEXT JSON | domain, subdomain, target port, flags |
| health_config | TEXT JSON | path, port, timeout, retries |
| auto_deploy | INTEGER | 0/1 |
| created_by | INTEGER | users.id |
| created_at / updated_at | TEXT | RFC3339 |

## deployments

| Column | Type | Notes |
|--------|------|-------|
| id | INTEGER PK | |
| project_id | INTEGER FK → projects | ON DELETE CASCADE |
| trigger | TEXT | `webhook` \| `manual` \| `retry` \| `rollback` |
| status | TEXT | `queued` → `running` → `success` \| `failed` \| `cancelled` |
| git_ref | TEXT | branch/ref deployed |
| sha / short_sha | TEXT | resolved commit |
| error | TEXT | failure message |
| started_at / finished_at | TEXT | nullable RFC3339 |
| created_at | TEXT | |

## deployment_logs

| Column | Type | Notes |
|--------|------|-------|
| id | INTEGER PK | |
| deployment_id | INTEGER FK → deployments | CASCADE |
| seq | INTEGER | per-deployment monotonic |
| stream | TEXT | `build` \| `deploy` \| `health` \| `git` \| `proxy` \| `system` |
| line | TEXT | raw line |
| ts | TEXT | RFC3339 |

Index: `(deployment_id, seq)` — supports `after=seq` polling and export.

## webhook_events

| Column | Type | Notes |
|--------|------|-------|
| id | INTEGER PK | |
| project_id | INTEGER FK | CASCADE |
| delivery_id | TEXT | `X-GitHub-Delivery` |
| event | TEXT | `push` |
| ref / sha | TEXT | payload values |
| status | TEXT | received → valid → deployment_queued / branch_mismatch / invalid_signature / … |
| received_at | TEXT | |

## settings

`key TEXT PK, value TEXT` — jwt_secret, admin_bootstrapped, install_time.

## Migration policy

Add `NNN_name.sql`; the runner applies files after the recorded version
transactionally. Never edit an applied migration.
