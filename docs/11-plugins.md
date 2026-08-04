# 11 — Plugin Guide

AetherDeploy exposes typed extension registries in `internal/domain/plugin.go`.
Plugins implement a small interface and are registered once at startup.

## Registry

| Registry | Interface | Extension point |
|----------|-----------|-----------------|
| Builders | `Builder` | new build strategies keyed by deployment type |
| Deployers | `Deployer` | how artifacts are run |
| HealthCheckers | `HealthChecker` | probe strategies (`http` shipped) |
| Proxies | `ProxyProvider` | reverse proxy backends (nginx shipped) |
| SCM | `SCMProvider` | GitLab / Gitea / Bitbucket webhook providers |
| Notifiers | `Notifier` | Slack/email/ops webhooks on deployment events |
| Auth | `AuthProvider` | SSO / OIDC login backends |
| Storage | `StorageProvider` | artifact/registry storage |

## Adding an SCM provider (e.g. Gitea)

```go
type Gitea struct{}

func (g *Gitea) Name() string { return "gitea" }

func (g *Gitea) VerifySignature(secret string, payload []byte, header string) bool {
    // gitea uses sha256 hmac like github: reuse github.VerifyLogic
    return github.VerifySignature(secret, payload, header)
}

func (g *Gitea) ParseEvent(payload []byte) (*domain.SCMEvent, error) {
    var push struct {
        Ref  string `json:"ref"`
        After string `json:"after"`
    }
    if err := json.Unmarshal(payload, &push); err != nil { return nil, err }
    return &domain.SCMEvent{Ref: push.Ref, Sha: push.After, Event: "push"}, nil
}
```

Then expose a route (e.g. `POST /api/webhooks/gitea/{projectID}`) that calls
`Webhooks.HandlePush` with the provider of your choice.

## Example: notification provider (Slack)

```go
type Slack struct{ WebhookURL string }

func (s *Slack) Name() string { return "slack" }
func (s *Slack) Notify(ctx context.Context, n domain.Notification) error {
    // POST to your slack incoming webhook with deployment status
}
```

Register in `main.go`: `registry.RegisterNotifier(&Slack{...})`. The pipeline
calls all notifiers on terminal states.

## Builder example (wasm / custom)

```go
type WasmBuilder struct{}
func (b *WasmBuilder) Name() string { return "wasm" }
func (b *WasmBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
    // produce artifact{Type:"image", Image:"…"}
}
// Register: registry.RegisterBuilder("wasm", &WasmBuilder{})
// Register a matching Deployer for "wasm".
```

## Loading plugins

Plugins are compiled in for now (Go plugins upstream is experimental and not
recommended). The registry API means adding a provider is additive — no
existing code changes. A plugin marketplace could compile community providers
into a fork or via a build-time import list.