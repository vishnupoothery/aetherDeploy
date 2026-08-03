package domain

import (
	"context"
	"io"
)

// Plugin defines the minimal contract every AetherDeploy plugin adheres to.
type Plugin interface {
	// Name returns a stable plugin identifier.
	Name() string
}

// SCMProvider integrates a source-control system (GitHub, GitLab, Gitea...).
type SCMProvider interface {
	Plugin
	// VerifySignature checks an incoming webhook payload signature.
	VerifySignature(secret string, payload []byte, header string) bool
	// ParseEvent decodes a webhook body into a scm event.
	ParseEvent(payload []byte) (*SCMEvent, error)
}

// SCMEvent is a normalized push event from any SCM provider.
type SCMEvent struct {
	Ref        string
	Sha        string
	Event      string
	DeliveryID string
}

// Notifier sends deployment notifications (Slack, email, webhooks...).
type Notifier interface {
	Plugin
	Notify(ctx context.Context, n Notification) error
}

// Notification is a deployment lifecycle notification.
type Notification struct {
	ProjectName string
	Deployment  *Deployment
}

// ProxyProvider manages reverse proxy configuration (nginx currently).
type ProxyProvider interface {
	Plugin
	// Apply writes and reloads the proxy config for the given project.
	Apply(ctx context.Context, project *Project) error
	// Remove deletes the proxy config for the given project.
	Remove(ctx context.Context, project *Project) error
	// Status reports whether the proxy is operational.
	Status(ctx context.Context) error
}

// AuthProvider implements a method of authentication (password today,
// SSO later).
type AuthProvider interface {
	Plugin
	// Authenticate verifies credentials and returns a user identity.
	Authenticate(ctx context.Context, username, password string) (*User, error)
}

// StorageProvider persists binary artifacts (docker registry, S3, local...).
type StorageProvider interface {
	Plugin
	// Upload stores an artifact and returns its identifier.
	Upload(ctx context.Context, name string, r io.Reader) (string, error)
}

// ProviderRegistry is a typed map used by the plugin system.
type ProviderRegistry struct {
	builders     map[string]Builder
	deployers    map[string]Deployer
	healthCheck  map[string]HealthChecker
	proxies      map[string]ProxyProvider
	scms         map[string]SCMProvider
	notifiers    map[string]Notifier
	auths        map[string]AuthProvider
	storages     map[string]StorageProvider
}

// NewProviderRegistry creates an empty registry.
func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{
		builders:    map[string]Builder{},
		deployers:   map[string]Deployer{},
		healthCheck: map[string]HealthChecker{},
		proxies:     map[string]ProxyProvider{},
		scms:        map[string]SCMProvider{},
		notifiers:   map[string]Notifier{},
		auths:       map[string]AuthProvider{},
		storages:    map[string]StorageProvider{},
	}
}

// RegisterBuilder registers a builder under its deployment type key.
func (r *ProviderRegistry) RegisterBuilder(t DeploymentType, b Builder) {
	r.builders[string(t)] = b
}

// Builder returns the builder registered for a deployment type.
func (r *ProviderRegistry) Builder(t DeploymentType) Builder {
	return r.builders[string(t)]
}

// RegisterDeployer registers a deployer under a deployment type key.
func (r *ProviderRegistry) RegisterDeployer(t DeploymentType, d Deployer) {
	r.deployers[string(t)] = d
}

// Deployer returns the deployer for a deployment type.
func (r *ProviderRegistry) Deployer(t DeploymentType) Deployer {
	return r.deployers[string(t)]
}

// RegisterHealthChecker registers a health checker.
func (r *ProviderRegistry) RegisterHealthChecker(name string, h HealthChecker) {
	r.healthCheck[name] = h
}

// HealthChecker returns a named health checker.
func (r *ProviderRegistry) HealthChecker(name string) HealthChecker {
	if name == "" {
		name = "http"
	}
	return r.healthCheck[name]
}

// RegisterProxy registers a reverse proxy provider.
func (r *ProviderRegistry) RegisterProxy(p ProxyProvider) {
	r.proxies[p.Name()] = p
}

// Proxy returns the registered proxy provider.
func (r *ProviderRegistry) Proxy() ProxyProvider {
	for _, p := range r.proxies {
		return p
	}
	return nil
}

// RegisterSCM registers an SCM provider.
func (r *ProviderRegistry) RegisterSCM(p SCMProvider) {
	r.scms[p.Name()] = p
}

// SCM returns the SCM provider with the given name.
func (r *ProviderRegistry) SCM(name string) SCMProvider {
	return r.scms[name]
}

// RegisterNotifier registers a notifier.
func (r *ProviderRegistry) RegisterNotifier(n Notifier) {
	r.notifiers[n.Name()] = n
}

// Notifiers returns all registered notifiers.
func (r *ProviderRegistry) Notifiers() []Notifier {
	out := make([]Notifier, 0, len(r.notifiers))
	for _, n := range r.notifiers {
		out = append(out, n)
	}
	return out
}

// RegisterAuth registers an auth provider.
func (r *ProviderRegistry) RegisterAuth(a AuthProvider) {
	r.auths[a.Name()] = a
}

// Auth returns the primary auth provider.
func (r *ProviderRegistry) Auth() AuthProvider {
	for _, a := range r.auths {
		return a
	}
	return nil
}

// RegisterStorage registers a storage provider.
func (r *ProviderRegistry) RegisterStorage(s StorageProvider) {
	r.storages[s.Name()] = s
}

// Storage returns a named storage provider.
func (r *ProviderRegistry) Storage(name string) StorageProvider {
	if name == "" {
		for _, s := range r.storages {
			return s
		}
		return nil
	}
	return r.storages[name]
}