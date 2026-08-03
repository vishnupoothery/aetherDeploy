// Package pipeline orchestrates a deployment from checkout through build,
// deploy, health check and proxy update.
package pipeline

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/git"
	"github.com/vishnu/aetherdeploy/internal/queue"
)

// Logger writes deployment progress lines.
type Logger interface {
	Logf(ctx context.Context, stream, format string, args ...any)
}

// NopLogger discards all log lines.
type NopLogger struct{}

// Logf implements Logger.
func (NopLogger) Logf(context.Context, string, string, ...any) {}

// Pipeline runs a single deployment job end to end.
type Pipeline struct {
	Git        *git.Client
	Registry   *domain.ProviderRegistry
	Logs       LogStore
	WorkDir    string
	HealthPort int // host port probed when the project sets none
}

// LogStore persists log lines (implemented by the application layer).
type LogStore interface {
	AppendLine(ctx context.Context, deploymentID int64, stream, line string) error
	LogInfo(ctx context.Context, deploymentID int64, format string, args ...any) error
}

// Run executes the deployment referenced by job.DeploymentID.
func (p *Pipeline) Run(ctx context.Context, job *queue.Job) error {
	log := &dbLogger{store: p.Logs, deploymentID: job.Deployment.ID, ctx: ctx}
	proj := job.Project

	log.Logf(ctx, "system", "deployment #%d started (trigger=%s)", job.Deployment.ID, job.Deployment.Trigger)

	// 1. Update mirror + resolve sha.
	log.Logf(ctx, "git", "updating mirror for %s", proj.RepoURL)
	if err := p.Git.Update(ctx, proj.RepoURL); err != nil {
		return p.fail(ctx, job, err)
	}
	ref := job.Deployment.GitRef
	if ref == "" {
		ref = proj.Branch
	}
	sha, err := p.Git.ResolveRef(ctx, proj.RepoURL, ref)
	if err != nil {
		return p.fail(ctx, job, err)
	}
	job.Deployment.Sha = sha
	job.Deployment.ShortSha = git.ShortSha(sha)
	log.Logf(ctx, "git", "resolved %s to %s", ref, sha)

	// 2. Checkout.
	dest := filepath.Join(p.WorkDir, fmt.Sprintf("project-%d-%s", proj.ID, git.ShortSha(sha)))
	log.Logf(ctx, "git", "checking out into %s", dest)
	if err := p.Git.Checkout(ctx, proj.RepoURL, dest, sha); err != nil {
		return p.fail(ctx, job, err)
	}

	// 3. Build.
	builder := p.Registry.Builder(proj.DeploymentType)
	if builder == nil {
		return p.fail(ctx, job, fmt.Errorf("no builder registered for %q", proj.DeploymentType))
	}
	log.Logf(ctx, "build", "builder: %s", builder.Name())
	artifact, err := builder.Build(ctx, domain.BuildJob{
		Project:    proj,
		Sha:        sha,
		GitRef:     ref,
		WorkingDir: dest,
		ImageName:  dockerImage(proj, sha),
		Log:        log,
	})
	if err != nil {
		return p.fail(ctx, job, fmt.Errorf("build failed: %w", err))
	}

	// 4. Deploy.
	deployer := p.Registry.Deployer(proj.DeploymentType)
	if deployer == nil {
		return p.fail(ctx, job, fmt.Errorf("no deployer registered for %q", proj.DeploymentType))
	}
	log.Logf(ctx, "deploy", "deployer: %s", deployer.Name())
	healthSpec := domain.HealthCheckSpec{
		Path:    proj.HealthCheck.Path,
		Port:    proj.HealthCheck.Port,
		Timeout: proj.HealthCheck.TimeoutSeconds,
		Retries: proj.HealthCheck.Retries,
	}
	if healthSpec.Port <= 0 {
		healthSpec.Port = proj.Proxy.TargetPort
	}
	if healthSpec.Port <= 0 {
		healthSpec.Port = p.HealthPort
	}
	if err := deployer.Deploy(ctx, domain.DeployJob{
		Project: proj,
		Sha:     sha,
		Env:     proj.Env,
		Log:     log,
		Health:  healthSpec,
	}, artifact); err != nil {
		return p.fail(ctx, job, fmt.Errorf("deploy failed: %w", err))
	}

	// 5. Health check.
	checker := p.Registry.HealthChecker("http")
	log.Logf(ctx, "health", "probing http://127.0.0.1:%d%s", healthSpec.Port, healthSpec.Path)
	if err := checker.Check(ctx, healthSpec); err != nil {
		return p.fail(ctx, job, fmt.Errorf("health check failed: %w", err))
	}
	log.Logf(ctx, "health", "service is healthy")

	// 6. Proxy update.
	if proxy := p.Registry.Proxy(); proxy != nil {
		log.Logf(ctx, "proxy", "applying reverse proxy config")
		if err := proxy.Apply(ctx, proj); err != nil {
			return p.fail(ctx, job, fmt.Errorf("proxy apply failed: %w", err))
		}
	}

	// 7. Static asset copy (only relevant for static deployments).
	if proj.DeploymentType == domain.TypeStatic {
		log.Logf(ctx, "deploy", "static assets prepared at %s", artifact.Dir)
	}

	log.Logf(ctx, "system", "deployment #%d finished successfully", job.Deployment.ID)
	return nil
}

// fail marks the deployment failed and returns the error.
func (p *Pipeline) fail(ctx context.Context, job *queue.Job, err error) error {
	_ = p.Logs.LogInfo(ctx, job.Deployment.ID, "deployment failed: %s", err)
	return fmt.Errorf("deployment %d failed: %w", job.Deployment.ID, err)
}

// dbLogger forwards lines to the log store.
type dbLogger struct {
	store        LogStore
	deploymentID int64
	ctx          context.Context
}

// Logf implements domain.Logger.
func (l *dbLogger) Logf(ctx context.Context, stream, format string, args ...any) {
	_ = l.store.AppendLine(ctx, l.deploymentID, stream, fmt.Sprintf(format, args...))
}

// NopLogger compatibility: keep time import used by pipeline for future hooks.
var _ = time.Second

// dockerImage is a small helper to avoid importing the docker package here.
func dockerImage(proj *domain.Project, sha string) string {
	return fmt.Sprintf("aetherdeploy/%s:%s", sanitizeName(proj.Name), shortSha(sha))
}

func sanitizeName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			out = append(out, r)
		} else {
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "app"
	}
	return string(out)
}

func shortSha(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}