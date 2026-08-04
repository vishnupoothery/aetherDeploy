# 04 — API Specification

Base URL: `/api`. JSON bodies. Authentication: `Authorization: Bearer <JWT>`
except where noted. Errors: `{"error": "message"}` with appropriate status.

## Auth

### POST /auth/login — public
```
{"username":"admin","password":"secret"} → 200 {"token":"<jwt>"}
```
401 on bad credentials.

### GET /auth/me — auth
→ 200 `{"username","user_id","role"}`

## System

### GET /health — public
→ 200 `{"status":"ok","service":"aetherdeploy"}`

### GET /settings — auth
→ 200 `{"version","install_time","jwt_configured","admin_bootstrapped"}`

## Projects

| Method | Path | Body | Response |
|--------|------|------|----------|
| GET | /projects | — | `{"projects":[...]}` |
| POST | /projects | `{"name","repo_url","branch","deployment_type","build_config","env","proxy","health_check","auto_deploy"}` | 201 project (webhook_secret generated) |
| GET | /projects/{id} | — | project |
| PUT | /projects/{id} | full project | project |
| DELETE | /projects/{id} | — | 204 |
| POST | /projects/{id}/secret | — | `{"webhook_secret"}` |
| POST | /projects/{id}/deploy | `{"ref"?}` | 202 deployment (manual deploy) |
| GET | /projects/{id}/deployments | `?limit&offset` | `{"deployments":[...]}` |

## Deployments

| Method | Path | Response |
|--------|------|----------|
| GET | /deployments?project_id&status&limit&offset | `{"deployments","count","limit","offset"}` |
| GET | /deployments/{id} | deployment |
| GET | /deployments/{id}/logs?after=<seq>&limit | `{"logs":[...]}` |
| GET | /deployments/{id}/logs/export | `text/plain` attachment |
| GET | /deployments/{id}/logs/stream | `text/event-stream` (SSE) |
| POST | /deployments/{id}/retry | 202 deployment (failed/cancelled only) |
| POST | /deployments/{id}/cancel | 202 (queued/running only) |

### SSE event format
```
data: {"deployment_id":1,"seq":42,"stream":"build","line":"..."}\n\n
```

## Webhooks

### POST /webhooks/github/{projectID} — public
Headers: `X-GitHub-Delivery`, `X-Hub-Signature-256: sha256=<hex>`,
`Content-Type: application/json`. Body: GitHub push payload.
→ 200 `{"accepted":true,"deployed":true,"reason":"","event_id":N}`
Rejections return 200 with `accepted:false` and a `reason`
(`invalid signature`, `branch mismatch`, `auto deploy disabled`, …).

### GET /webhooks/events?project_id&limit&offset — auth
→ `{"events":[...]}` delivery history.

## Dashboard

### GET /dashboard — auth
→ 200:
```
{
  "metrics":  {"cpu_percent","mem_total","mem_used","mem_percent","disk_total","disk_used","disk_percent","uptime_secs","os","arch"},
  "docker":   {"docker_ok","server_version","err"},
  "nginx_ok": bool,
  "containers":[...],
  "projects":[...],
  "recent_deployments":[...],
  "queue_pending": n, "queue_running": n,
  "server_uptime": ns
}
```

## Status codes

- 200 OK · 201 Created · 202 Accepted · 204 No Content
- 400 bad request · 401 unauthenticated · 404 not found · 500 internal
