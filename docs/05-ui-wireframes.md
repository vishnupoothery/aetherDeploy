# 05 — UI Wireframes

The UI is a single-page app with a persistent left sidebar. Tailwind,
dark theme (slate). All pages use the same layout shell.

```
┌──────────┬────────────────────────────────────────────┐
│ Aether   │  [Page title]                    [actions]  │
│ Deploy   ├────────────────────────────────────────────┤
│          │                                            │
│ ◎ Dash   │  content…                                  │
│ ▦ Projects│                                          │
│ ⬆ Deploy │                                            │
│ ⚙ Settings│                                          │
│          │                                            │
│ user     │                                            │
│ sign out │                                            │
└──────────┴────────────────────────────────────────────┘
```

## Login (`/login`)
Centered card: username, password, submit. Error line on failure.

## Dashboard (`/`)
- **Stats row:** 4 cards — CPU %, Memory used/total, Disk used/total, Uptime.
- **Resource usage card:** three progress meters (CPU, memory, disk).
- **System status card:** rows for Docker, Nginx, Queue (running/queued),
  Containers, Projects.
- **Recent deployments:** list rows → link to `/deployments/{id}`,
  status badge.
- **Containers:** first 8 from `docker ps`.
- Auto-refreshes every 5 s.

## Projects (`/projects`)
Card grid. Each card: name (link to detail), type · branch · repo, domain,
`auto` pill, delete ✕. "New project" button opens an inline form:
name, repo URL, branch, deployment type select, domain, target port,
auto-deploy checkbox.

## Project detail (`/projects/{id}`)
- Header: name, type · branch · repo, **Deploy now** button.
- **Reverse proxy card:** domain, target port, toggles (compression,
  websockets, HTTPS redirect), Save.
- **Environment variables card:** key/value rows, add/remove, Save.
- **Webhook card:** full URL `…/api/webhooks/github/{id}`, masked secret
  with show/hide, Regenerate.
- **Deployments section:** recent 10 with status badges, links to detail.
- Auto-refreshes every 5 s.

## Deployments (`/deployments`)
Filterable table rows: project, sha, #id, trigger, started-at, badge.
Status filter dropdown. Refreshes every 4 s.

## Deployment detail (`/deployments/{id}`)
- Header: `Deployment #N`, project link, sha, trigger, error line.
- Actions: Retry (failed/cancelled), Cancel (running/queued), Export.
- Live terminal: mono font, stream-colored prefixes (`build` sky,
  `deploy` emerald, `health` amber, `git` fuchsia, `system` slate),
  seq numbers, auto-scroll. Stream filter input; counts and legend.
- Polls logs every 2 s + subscribes to SSE for instant updates.

## Settings (`/settings`)
- Version + install time cards.
- **Webhook activity:** delivery id, ref, status pill, received-at.
  Refreshes every 8 s.
