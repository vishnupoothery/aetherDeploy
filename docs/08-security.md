# 08 — Security Guide

## Threat model

Attacker capabilities assumed: unauthenticated network access to the web UI
and webhook endpoints; read access to any leaked deployment artifacts;
compromise of one deployed application.

## Controls

### Authentication
- Single admin account, bcrypt-hashed passwords.
- JWT (HS256) with per-install secret; stored in SQLite `settings`
  (file perms 0700 on the data dir).
- Login endpoint returns uniform `401` for unknown user or bad password;
  bcrypt comparison runs even for unknown users (timing mitigation).
- Token expiry default 24 h (configurable via `auth.jwt_expiry`).

### Webhooks
- Every project gets a random 48-char hex webhook secret.
- Requests to `/api/webhooks/github/{id}` verify
  `X-Hub-Signature-256` (HMAC-SHA256) with constant-time compare.
- Signature validation happens **before** any deployment work; the
  payload is only parsed after verification.
- Invalid deliveries are recorded (status `invalid_signature`) and
  never enqueue work.

### Web app
- CORS is not enabled (same-origin SPA; no cross-site reads possible).
- JWT stored in localStorage (documented trade-off; nothing else readable
  without the token). `X-Accel-Buffering: no` on SSE.
- Request body caps (1 MB API bodies, 5 MB webhook payloads).

### Secrets handling
- Project env vars are stored in SQLite (plaintext at rest; the db is
  root-owned with 0600 config). For production, prefer the system
  package secret store / mount `env` via docker secrets or an
  external vault.
- Never log env values; the log line writer only stores text it is given
  by builders — builders do not echo `-e` flags.

### System hardening (installer + unit)
- `aetherdeploy` runs as a dedicated system user in the `docker` group.
- systemd unit: `NoNewPrivileges=true`, `PrivateTmp=true`,
  `ProtectSystem=strict`, `ProtectHome=true`, read-write only on
  `/var/lib/aetherdeploy` + `/etc/aetherdeploy`.
- Data dir created 0750, config file 0600.
- Docker containers run `--restart unless-stopped` on the private
  `aetherdeploy` network; ports publish to loopback only.

## Checklist

- [ ] Strong admin password (or `AETHER_ADMIN_PASSWORD` at first boot)
- [ ] `jwt_secret` generated (installer does this)
- [ ] VM firewall: allow 22/80/443 + AetherDeploy port; nothing else
- [ ] TLS in front (nginx certbot / reverse LB) — see docs/15
- [ ] Webhook URL registered only for your repo, payload `push`
- [ ] Least-privilege GitHub token if repo is private: read-only `contents` + `webhooks`
- [ ] Backups encrypted (docs/13)
