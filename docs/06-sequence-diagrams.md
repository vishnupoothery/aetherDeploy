# 06 — Sequence Diagrams

## Automatic deploy via GitHub webhook

```
GitHub      HTTP layer        WebhookService     DB            Queue      Worker (pipeline)
  │ POST /api/webhooks/github/{id}
  │ X-Hub-Signature-256 ──►  │                   │            │           │
  │                          │ find project      │            │           │
  │                          │ record delivery ─►│            │           │
  │                          │ verify HMAC       │            │           │
  │                          │ parse payload     │            │           │
  │                          │ branch == proj?   │            │           │
  │                          │ create deployment─►│           │           │
  │                          │ enqueue ──────────────────────►│           │
  │ 200 {"accepted":true} ◄──│                   │            │           │
  │                          │                   │            │ dequeue   │
  │                          │                   │            │── set running ─► DB
  │                          │                   │            │── git update mirror
  │                          │                   │            │── resolve ref
  │                          │                   │            │── checkout workdir
  │                          │                   │            │── builder.Build
  │                          │                   │            │── deployer.Deploy
  │                          │                   │            │── health check (retries)
  │                          │                   │            │── proxy.Apply (nginx)
  │                          │                   │            │── set success/failed ─► DB
  │                          │                   │            │   + SSE log lines ─► UI
```

## Manual deploy

```
UI (Deploy now) ──► POST /api/projects/{id}/deploy
                    DeploymentService.DeployNow
                    ├─ git update + resolve ref (best effort)
                    ├─ create deployment (queued)
                    └─ enqueue ─► pipeline (same steps as above minus webhook)
```

## Retry / Cancel

```
POST /deployments/{id}/retry   (failed|cancelled only)
   └─ status → queued, requeue with attempt=1

POST /deployments/{id}/cancel  (queued|running only)
   └─ queue.Cancel(deploymentID)  → worker ctx cancelled
   └─ status → cancelled, log line appended
```

## Log streaming

```
UI GET /deployments/{id}/logs/stream
   └─ SSE subscribe(deploymentId)
      pipeline lines ─► logRepo.Append + hub.Publish ─► SSE frame to UI
      UI also polls GET logs?after=<lastSeq> as fallback every 2s
```
