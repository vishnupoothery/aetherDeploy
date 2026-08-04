package application

import (
	"context"
	"errors"

	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/git"
)

// DeploymentService creates, queries and controls deployments.
type DeploymentService struct {
	Deployments domain.DeploymentRepository
	Projects    domain.ProjectRepository
	LogStore    domain.LogRepository
	App         *App
	Git         *git.Client
}

// NewDeploymentService builds the service.
func NewDeploymentService(d domain.DeploymentRepository, p domain.ProjectRepository, l domain.LogRepository, app *App, g *git.Client) *DeploymentService {
	return &DeploymentService{Deployments: d, Projects: p, LogStore: l, App: app, Git: g}
}

// List returns deployments with optional project/status filtering.
func (s *DeploymentService) List(ctx context.Context, projectID int64, status domain.DeploymentStatus, limit, offset int) ([]*domain.Deployment, int64, error) {
	filter := domain.DeploymentFilter{ProjectID: projectID, Status: status, Limit: limit, Offset: offset}
	deployments, err := s.Deployments.FindAll(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	count, err := s.Deployments.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	// Hydrate project names.
	for _, d := range deployments {
		if proj, err := s.Projects.FindByID(ctx, d.ProjectID); err == nil && proj != nil {
			d.ProjectName = proj.Name
		}
	}
	return deployments, count, nil
}

// Get returns a single deployment.
func (s *DeploymentService) Get(ctx context.Context, id int64) (*domain.Deployment, error) {
	d, err := s.Deployments.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrNotFound
	}
	return d, nil
}

// DeployNow triggers a manual deployment for a project at an optional ref.
func (s *DeploymentService) DeployNow(ctx context.Context, projectID int64, ref string) (*domain.Deployment, error) {
	proj, err := s.Projects.FindByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, ErrNotFound
	}
	if ref == "" {
		ref = proj.Branch
	}
	sha := ""
	if s.Git != nil {
		_ = s.Git.Update(ctx, proj.RepoURL)
		if resolved, err := s.Git.ResolveRef(ctx, proj.RepoURL, ref); err == nil {
			sha = resolved
		}
	}
	d := &domain.Deployment{
		ProjectID: proj.ID,
		Trigger:   domain.TriggerManual,
		Status:    domain.StatusQueued,
		GitRef:    ref,
		Sha:       sha,
		ShortSha:  git.ShortSha(sha),
	}
	d, err = s.Deployments.Create(ctx, d)
	if err != nil {
		return nil, err
	}
	s.App.Enqueue(d, proj, 1)
	return d, nil
}

// Retry requeues a failed deployment.
func (s *DeploymentService) Retry(ctx context.Context, deploymentID int64) (*domain.Deployment, error) {
	d, err := s.Deployments.FindByID(ctx, deploymentID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrNotFound
	}
	if d.Status != domain.StatusFailed && d.Status != domain.StatusCancelled {
		return nil, errors.New("only failed or cancelled deployments can be retried")
	}
	proj, err := s.Projects.FindByID(ctx, d.ProjectID)
	if err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, ErrNotFound
	}
	// Reset status to queued and requeue.
	if err := s.Deployments.UpdateStatus(ctx, d.ID, domain.StatusQueued, ""); err != nil {
		return nil, err
	}
	d.Status = domain.StatusQueued
	d.Error = ""
	s.App.Enqueue(d, proj, 1)
	return d, nil
}

// Cancel aborts a running deployment.
func (s *DeploymentService) Cancel(ctx context.Context, deploymentID int64) error {
	d, err := s.Deployments.FindByID(ctx, deploymentID)
	if err != nil {
		return err
	}
	if d == nil {
		return ErrNotFound
	}
	if d.Status != domain.StatusQueued && d.Status != domain.StatusRunning {
		return errors.New("deployment is not running")
	}
	if err := s.App.CancelDeployment(ctx, deploymentID); err != nil {
		return err
	}
	_ = s.App.LogInfo(ctx, deploymentID, "deployment cancelled by operator")
	return s.Deployments.SetFinished(ctx, deploymentID, domain.StatusCancelled, "cancelled by operator")
}

// Logs returns the persisted log lines for a deployment.
func (s *DeploymentService) Logs(ctx context.Context, deploymentID int64, afterSeq int64, limit int) ([]*domain.DeploymentLog, error) {
	if _, err := s.Get(ctx, deploymentID); err != nil {
		return nil, err
	}
	if afterSeq > 0 {
		return s.LogStore.FindAfter(ctx, deploymentID, afterSeq, limit)
	}
	return s.LogStore.FindAll(ctx, deploymentID)
}

// ExportLogs streams a deployment's logs as plain text.
func (s *DeploymentService) ExportLogs(ctx context.Context, deploymentID int64, write func(stream, line string)) error {
	if _, err := s.Get(ctx, deploymentID); err != nil {
		return err
	}
	return s.LogStore.Export(ctx, deploymentID, write)
}