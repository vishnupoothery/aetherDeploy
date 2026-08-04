package domain

import (
	"context"
	"io"
)

// ------------------------- Repository ports -------------------------

// UserRepository persists users.
type UserRepository interface {
	Create(ctx context.Context, user *User) error
	FindByUsername(ctx context.Context, username string) (*User, error)
	Count(ctx context.Context) (int64, error)
}

// ProjectRepository persists projects.
type ProjectRepository interface {
	Create(ctx context.Context, p *Project) (*Project, error)
	FindByID(ctx context.Context, id int64) (*Project, error)
	FindAll(ctx context.Context) ([]*Project, error)
	Update(ctx context.Context, p *Project) error
	Delete(ctx context.Context, id int64) error
}

// DeploymentRepository persists deployments and their status transitions.
type DeploymentRepository interface {
	Create(ctx context.Context, d *Deployment) (*Deployment, error)
	FindByID(ctx context.Context, id int64) (*Deployment, error)
	FindByProject(ctx context.Context, projectID int64, limit, offset int) ([]*Deployment, error)
	FindAll(ctx context.Context, filter DeploymentFilter) ([]*Deployment, error)
	UpdateStatus(ctx context.Context, id int64, status DeploymentStatus, errMsg string) error
	SetRunning(ctx context.Context, id int64) error
	SetFinished(ctx context.Context, id int64, status DeploymentStatus, errMsg string) error
	Delete(ctx context.Context, id int64) error
	Count(ctx context.Context, filter DeploymentFilter) (int64, error)
}

// DeploymentFilter narrows deployment queries.
type DeploymentFilter struct {
	ProjectID int64
	Status    DeploymentStatus
	Limit     int
	Offset    int
}

// LogRepository persists deployment log lines.
type LogRepository interface {
	Append(ctx context.Context, deploymentID int64, stream, line string) error
	FindAfter(ctx context.Context, deploymentID, afterSeq int64, limit int) ([]*DeploymentLog, error)
	FindAll(ctx context.Context, deploymentID int64) ([]*DeploymentLog, error)
	LastSeq(ctx context.Context, deploymentID int64) (int64, error)
	Export(ctx context.Context, deploymentID int64, write func(stream, line string)) error
}

// WebhookEventRepository persists webhook deliveries.
type WebhookEventRepository interface {
	Create(ctx context.Context, ev *WebhookEvent) error
	FindByID(ctx context.Context, id int64) (*WebhookEvent, error)
	FindAll(ctx context.Context, projectID int64, limit, offset int) ([]*WebhookEvent, error)
	UpdateStatus(ctx context.Context, id int64, status string) error
}

// SettingRepository persists key/value settings.
type SettingRepository interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
	All(ctx context.Context) (Settings, error)
}

// ------------------------------ Builders ----------------------------

// Artifact describes the output of a build step.
type Artifact struct {
	// Type is one of: compose-clean, image, static-dir
	Type string `json:"type"`
	// Image is the docker image reference when TypeName == "image".
	Image string `json:"image,omitempty"`
	// Dir is the on-disk directory when TypeName == "static-dir" or for
	// compose projects.
	Dir string `json:"dir,omitempty"`
	// Port is the port the artifact listens on inside its container/host.
	Port int `json:"port,omitempty"`
}

// BuildJob carries everything a builder needs.
type BuildJob struct {
	Project   *Project
	Sha        string
	GitRef     string
	WorkingDir string // checkout location
	ImageName  string // generated image reference to produce (if applicable)
	Log        Logger
}

// Logger is how builders/deployers emit progress lines.
type Logger interface {
	Logf(ctx context.Context, stream, format string, args ...any)
}

// Builder turns a checkout into a deployable artifact.
type Builder interface {
	Name() string
	Build(ctx context.Context, job BuildJob) (Artifact, error)
}

// Deployer is responsible for running an artifact so it serves traffic.
type Deployer interface {
	Name() string
	Deploy(ctx context.Context, job DeployJob, artifact Artifact) error
	// Stop terminates the deployed service for this project.
	Stop(ctx context.Context, projectID int64) error
}

// DeployJob describes the runtime parameters for a deploy.
type DeployJob struct {
	Project   *Project
	Sha       string
	Env       []EnvVar
	Log       Logger
	Health    HealthCheckSpec
}

// HealthCheckSpec is the probe configuration handed to health checkers.
type HealthCheckSpec struct {
	Path    string
	Port    int
	Timeout int
	Retries int
}

// HealthChecker verifies a deployed service is up and healthy.
type HealthChecker interface {
	Name() string
	Check(ctx context.Context, spec HealthCheckSpec) error
}

// RollbackProvider reverts a deployment to a previous version (future).
type RollbackProvider interface {
	Rollback(ctx context.Context, job DeployJob, toSha string) error
}

// Env is a single environment variable in deploy env.
type Env struct {
	Key   string
	Value string
}

// Scanner describes a generic completed log line source.
type LogSource interface {
	io.Closer
	Next() (stream, line string, ok bool)
	Err() error
}

// ---------------------------- Hydration ---------------------------

// ProjectViewer is implemented by anything that can fetch projects (the
// application layer wraps ProjectRepository).
type ProjectViewer interface {
	ByID(ctx context.Context, id int64) (*Project, error)
}