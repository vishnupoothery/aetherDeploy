// Package domain holds the core entities of AetherDeploy and the interface
// contracts (ports) that the rest of the system depends upon. This package
// must not import any infrastructure packages.
package domain

import "github.com/golang-jwt/jwt/v5"

// DeploymentType enumerates the supported build/deploy strategies.
type DeploymentType string

const (
	// TypeCompose deploys a docker-compose.yml from the repository.
	TypeCompose DeploymentType = "docker-compose"
	// TypeDockerfile builds and runs a Dockerfile from the repository.
	TypeDockerfile DeploymentType = "dockerfile"
	// TypeGo builds a Go binary and runs it in a minimal container.
	TypeGo DeploymentType = "go-binary"
	// TypeNode builds a Node.js application.
	TypeNode DeploymentType = "node"
	// TypePython builds a Python application.
	TypePython DeploymentType = "python"
	// TypeStatic deploys static assets served by Nginx.
	TypeStatic DeploymentType = "static"
)

// BuildType enumerates how a project should be built.
type BuildType string

const (
	BuildCompose   BuildType = "compose"   // source includes docker-compose.yml
	BuildDockerfile BuildType = "dockerfile"
	BuildGo        BuildType = "go"
	BuildNode      BuildType = "node"
	BuildPython    BuildType = "python"
	BuildStatic    BuildType = "static"
)

// Deployment status transitions: queued -> running -> success|failed|cancelled.
type DeploymentStatus string

const (
	StatusQueued    DeploymentStatus = "queued"
	StatusRunning   DeploymentStatus = "running"
	StatusSuccess   DeploymentStatus = "success"
	StatusFailed    DeploymentStatus = "failed"
	StatusCancelled DeploymentStatus = "cancelled"
)

// Trigger records how a deployment was started.
type Trigger string

const (
	TriggerWebhook Trigger = "webhook"
	TriggerManual  Trigger = "manual"
	TriggerRetry   Trigger = "retry"
	TriggerRollback Trigger = "rollback"
)

// User is the account used to access the control plane.
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    CreatedAt `json:"created_at"`
}

// Project represents a deployable application configuration.
type Project struct {
	ID             int64          `json:"id" yaml:"id"`
	Name           string         `json:"name" yaml:"name"`
	RepoURL        string         `json:"repo_url" yaml:"repo_url"`
	Branch         string         `json:"branch" yaml:"branch"`
	DeploymentType DeploymentType `json:"deployment_type" yaml:"deployment_type"`
	BuildType      BuildType      `json:"build_type" yaml:"build_type"`
	// BuildConfig holds builder-specific options (dockerfile path, output
	// ports, command, etc).
	BuildConfig BuildConfig `json:"build_config" yaml:"build_config"`
	// Env is the list of environment variables applied at deploy time.
	Env []EnvVar `json:"env" yaml:"env"`
	// WebhookSecret authenticates GitHub webhook delivery (HMAC-SHA256).
	WebhookSecret string `json:"webhook_secret,omitempty" yaml:"webhook_secret,omitempty"`
	// Proxy holds the Nginx reverse-proxy configuration.
	Proxy ProxyConfig `json:"proxy" yaml:"proxy"`
	// HealthCheck configures the post-deploy verification probe.
	HealthCheck HealthConfig `json:"health_check" yaml:"health_check"`
	// AutoDeploy enables automatic deployments on webhook push.
	AutoDeploy bool `json:"auto_deploy" yaml:"auto_deploy"`
	// CreatedBy is the owning user id.
	CreatedBy int64  `json:"created_by"`
	CreatedAt CreatedAt `json:"created_at"`
	UpdatedAt CreatedAt `json:"updated_at"`
}

// EnvVar is a single environment variable definition.
type EnvVar struct {
	Key   string `json:"key" yaml:"key"`
	Value string `json:"value" yaml:"value"`
}

// BuildConfig carries builder-specific parameters.
type BuildConfig struct {
	// GoModule is used by the go builder to locate the main package.
	GoModule string `json:"go_module,omitempty" yaml:"go_module,omitempty"`
	// NodeCommand is the build command for node builders (default `npm run build`).
	NodeCommand string `json:"node_command,omitempty" yaml:"node_command,omitempty"`
	// PythonCommand is the command used to start the Python app.
	PythonCommand string `json:"python_command,omitempty" yaml:"python_command,omitempty"`
	// OutPort is the port the built service listens on / is expected to run on.
	OutPort int `json:"out_port,omitempty" yaml:"out_port,omitempty"`
	// StaticPath is the directory to copy static assets from (default `dist`).
	StaticPath string `json:"static_path,omitempty" yaml:"static_path,omitempty"`
}

// ProxyConfig describes how Nginx routes traffic to an application.
type ProxyConfig struct {
	// Domain is the primary hostname the app is served at.
	Domain string `json:"domain,omitempty" yaml:"domain,omitempty"`
	// Subdomain is the subdomain under the server's base domain.
	Subdomain string `json:"subdomain,omitempty" yaml:"subdomain,omitempty"`
	// ServerName is the computed nginx server_name (host[:port]).
	ServerName string `json:"server_name,omitempty" yaml:"-"`
	// TargetPort is the upstream port nginx proxies to.
	TargetPort int `json:"target_port,omitempty" yaml:"target_port,omitempty"`
	// HTTPSRedirect forces http -> https redirect (requires TLS offload,
	// e.g. behind a load balancer; sets `proxy_redirect` off otherwise).
	HTTPSRedirect bool `json:"https_redirect,omitempty" yaml:"https_redirect,omitempty"`
	// Compression enables gzip for text content.
	Compression bool `json:"compression,omitempty" yaml:"compression,omitempty"`
	// WebSockets enables upgrade headers for websocket proxying.
	WebSockets bool `json:"web_sockets,omitempty" yaml:"web_sockets,omitempty"`
}

// Domain returns the effective nginx server name for the project.
func (p *ProxyConfig) DomainName() string {
	if p.Domain != "" {
		return p.Domain
	}
	return p.Subdomain
}

// HealthConfig is the post-deploy health probe.
type HealthConfig struct {
	// Path is the HTTP path to probe (e.g. "/healthz").
	Path string `json:"path,omitempty" yaml:"path,omitempty"`
	// Port overrides the port probed (defaults to Proxy.TargetPort).
	Port int `json:"port,omitempty" yaml:"port,omitempty"`
	// TimeoutSeconds per probe attempt.
	TimeoutSeconds int `json:"timeout_seconds,omitempty" yaml:"timeout_seconds,omitempty"`
	// Retries is the number of attempts before failing the deployment.
	Retries int `json:"retries,omitempty" yaml:"retries,omitempty"`
}

// Deployment is one atomic deploy attempt for a project.
type Deployment struct {
	ID         int64              `json:"id"`
	ProjectID  int64              `json:"project_id"`
	ProjectName string            `json:"project_name,omitempty"`
	Trigger    Trigger            `json:"trigger"`
	Status     DeploymentStatus   `json:"status"`
	Sha        string             `json:"sha,omitempty"`
	ShortSha   string             `json:"short_sha,omitempty"`
	GitRef     string             `json:"git_ref,omitempty"`
	Error      string             `json:"error,omitempty"`
	StartedAt  *Time              `json:"started_at,omitempty"`
	FinishedAt *Time              `json:"finished_at,omitempty"`
}

// DeploymentLog is a single log line captured during a deployment.
type DeploymentLog struct {
	ID           int64  `json:"id"`
	DeploymentID int64  `json:"deployment_id"`
	Seq          int64  `json:"seq"`
	Stream       string `json:"stream"` // build|deploy|health|system
	Line         string `json:"line"`
}

// LogLine is the realtime broadcast unit for deployment logs.
type LogLine struct {
	DeploymentID int64  `json:"deployment_id"`
	Seq          int64  `json:"seq"`
	Stream       string `json:"stream"`
	Line         string `json:"line"`
}

// Claims is the authenticated identity carried by a valid JWT.
type Claims struct {
	Username string `json:"sub"`
	UserID   int64  `json:"uid"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// WebhookEvent records one GitHub webhook delivery.
type WebhookEvent struct {
	ID         int64     `json:"id"`
	ProjectID  int64     `json:"project_id"`
	DeliveryID string    `json:"delivery_id"` // X-GitHub-Delivery
	Event      string    `json:"event"`
	Ref        string    `json:"ref"`
	Sha        string    `json:"sha"`
	Status     string    `json:"status"` // received|accepted|ignored|failed
	ReceivedAt CreatedAt `json:"received_at"`
}

// Settings is a key/value store for runtime settings.
type Settings map[string]string

// QueueJob is a unit of work submitted to the deployment queue.
type QueueJob struct {
	Type         string      `json:"type"`          // "deploy" | "rollback" (future)
	DeploymentID int64       `json:"deployment_id"` // link to stored deployment
	Project      *Project    `json:"project"`
	Attempt      int         `json:"attempt"`
}

// Kind returns the job kind.
func (q *QueueJob) Kind() string { return q.Type }