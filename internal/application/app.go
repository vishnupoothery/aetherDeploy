package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/docker"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/git"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/nginx"
	"github.com/vishnu/aetherdeploy/internal/pipeline"
	"github.com/vishnu/aetherdeploy/internal/queue"
	"github.com/vishnu/aetherdeploy/internal/repository"
)

// App is the composition root for the application layer. It wires
// repositories, the queue, the pipeline, the git client and the proxy.
type App struct {
	Repos   *repository.Repositories
	Queue   *queue.Queue
	Pipe    *pipeline.Pipeline
	Git     *git.Client
	Docker  *docker.Client
	Proxy   *nginx.Provider
	Log     *slog.Logger
	Hub     LogBroadcaster
	WorkDir string

	MaxRetries   int
	RetryBackoff time.Duration
}

// LogBroadcaster forwards lines to the SSE hub (implemented by sse.Hub).
type LogBroadcaster interface {
	Publish(line domain.LogLine)
}

// AppendLine implements pipeline.LogStore by persisting to the DB and
// broadcasting over SSE.
func (a *App) AppendLine(ctx context.Context, deploymentID int64, stream, line string) error {
	if err := a.Repos.Logs.Append(ctx, deploymentID, stream, line); err != nil {
		a.Log.Error("append log line failed", "deployment", deploymentID, "err", err)
		return err
	}
	seq, _ := a.Repos.Logs.LastSeq(ctx, deploymentID)
	if a.Hub != nil {
		a.Hub.Publish(domain.LogLine{DeploymentID: deploymentID, Seq: seq, Stream: stream, Line: line})
	}
	return nil
}

// LogInfo implements pipeline.LogStore for system-level info lines.
func (a *App) LogInfo(ctx context.Context, deploymentID int64, format string, args ...any) error {
	return a.AppendLine(ctx, deploymentID, "system", fmt.Sprintf(format, args...))
}

// HandleJob is the queue handler: transitions status, runs the pipeline and
// applies retry/backoff logic on transient failures.
func (a *App) HandleJob(ctx context.Context, job *queue.Job) error {
	deploymentID := job.Deployment.ID

	if err := a.Repos.Deployments.SetRunning(ctx, deploymentID); err != nil {
		return err
	}
	if err := a.AppendLine(ctx, deploymentID, "system", fmt.Sprintf("deployment accepted by worker (attempt %d)", job.Attempt)); err != nil {
		return err
	}

	err := a.Pipe.Run(ctx, job)

	if err != nil {
		msg := err.Error()
		// Retry transient failures up to MaxRetries with backoff.
		if job.Attempt < a.MaxRetries && !isCancelled(ctx, err) {
			_ = a.AppendLine(ctx, deploymentID, "system", fmt.Sprintf("deployment failed, retrying in %s (attempt %d/%d)", a.RetryBackoff, job.Attempt+1, a.MaxRetries))
			time.Sleep(a.RetryBackoff)
			a.Enqueue(job.Deployment, job.Project, job.Attempt+1)
			return nil
		}
		if err := a.Repos.Deployments.SetFinished(ctx, deploymentID, domain.StatusFailed, msg); err != nil {
			return err
		}
		_ = a.AppendLine(ctx, deploymentID, "system", fmt.Sprintf("deployment #%d failed", deploymentID))
		return nil
	}

	if err := a.Repos.Deployments.SetFinished(ctx, deploymentID, domain.StatusSuccess, ""); err != nil {
		return err
	}
	_ = a.AppendLine(ctx, deploymentID, "system", fmt.Sprintf("deployment #%d finished", deploymentID))
	return nil
}

// Enqueue submits a deployment job for processing.
func (a *App) Enqueue(d *domain.Deployment, project *domain.Project, attempt int) {
	a.Queue.Enqueue(&queue.Job{
		ID:         d.ID,
		Deployment: d,
		Project:    project,
		Attempt:    attempt,
	})
}

// CancelDeployment requests cancellation of a running deployment.
func (a *App) CancelDeployment(ctx context.Context, deploymentID int64) error {
	if !a.Queue.Cancel(deploymentID) {
		return fmt.Errorf("deployment %d is not running", deploymentID)
	}
	return a.Repos.Deployments.UpdateStatus(ctx, deploymentID, domain.StatusCancelled, "cancelled by operator")
}

func isCancelled(ctx context.Context, err error) bool {
	return ctx.Err() != nil
}