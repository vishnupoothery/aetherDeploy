package application

import (
	"context"
	"fmt"

	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/scm"
)

// WebhookService receives SCM webhook deliveries, validates them and
// enqueues deployments.
type WebhookService struct {
	Projects    domain.ProjectRepository
	EventRepo   domain.WebhookEventRepository
	Deployments domain.DeploymentRepository
	SCM         domain.SCMProvider
	App         *App
}

// NewWebhookService builds the service.
func NewWebhookService(projects domain.ProjectRepository, events domain.WebhookEventRepository, deployments domain.DeploymentRepository, scm domain.SCMProvider, app *App) *WebhookService {
	return &WebhookService{Projects: projects, EventRepo: events, Deployments: deployments, SCM: scm, App: app}
}

// Result is the outcome of processing a webhook delivery.
type Result struct {
	Accepted bool   `json:"accepted"`
	Deployed bool   `json:"deployed"`
	Reason   string `json:"reason,omitempty"`
	EventID  int64  `json:"event_id,omitempty"`
}

// HandlePush processes an incoming GitHub push webhook for a project.
func (s *WebhookService) HandlePush(ctx context.Context, projectID int64, deliveryID string, signature string, payload []byte) (*Result, error) {
	proj, err := s.Projects.FindByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if proj == nil {
		return &Result{Accepted: false, Reason: "project not found"}, nil
	}

	// Record the delivery immediately.
	ev := &domain.WebhookEvent{
		ProjectID:  proj.ID,
		DeliveryID: deliveryID,
		Event:      "push",
		Status:     "received",
	}
	_ = s.EventRepo.Create(ctx, ev)

	// Validate signature.
	if !s.SCM.VerifySignature(proj.WebhookSecret, payload, signature) {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "invalid_signature")
		return &Result{Accepted: false, Reason: "invalid signature"}, nil
	}

	// Parse the payload.
	scmEvent, err := s.SCM.ParseEvent(payload)
	if err != nil {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "parse_error")
		return &Result{Accepted: false, Reason: err.Error()}, nil
	}
	ev.Ref = scmEvent.Ref
	ev.Sha = scmEvent.Sha
	_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "valid")

	// Branch filtering.
	branch := scm.ShortRef(scmEvent.Ref)
	if branch != proj.Branch {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "branch_mismatch")
		return &Result{
			Accepted: true,
			Deployed: false,
			Reason:   fmt.Sprintf("branch %q does not match project branch %q", branch, proj.Branch),
			EventID:  ev.ID,
		}, nil
	}

	// Deleted-branch pushes never deploy.
	if scmEvent.Sha == "" || scmEvent.Sha == "0000000000000000000000000000000000000000" {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "deleted")
		return &Result{Accepted: true, Deployed: false, Reason: "deleted branch", EventID: ev.ID}, nil
	}

	// Auto-deploy gate.
	if !proj.AutoDeploy {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "auto_deploy_disabled")
		return &Result{Accepted: true, Deployed: false, Reason: "auto deploy disabled", EventID: ev.ID}, nil
	}

	// Create and enqueue the deployment.
	d := &domain.Deployment{
		ProjectID: proj.ID,
		Trigger:   domain.TriggerWebhook,
		Status:    domain.StatusQueued,
		GitRef:    scmEvent.Ref,
		Sha:       scmEvent.Sha,
		ShortSha:  shortSha(scmEvent.Sha),
	}
	d, err = s.Deployments.Create(ctx, d)
	if err != nil {
		_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "deployment_error")
		return nil, err
	}
	s.App.Enqueue(d, proj, 1)
	_ = s.EventRepo.UpdateStatus(ctx, ev.ID, "deployment_queued")
	_ = s.App.LogInfo(ctx, d.ID, "triggered by webhook %s (delivery %s)", deliveryID, ev.DeliveryID)

	return &Result{Accepted: true, Deployed: true, EventID: ev.ID}, nil
}

// Events lists webhook deliveries with optional project filtering.
func (s *WebhookService) Events(ctx context.Context, projectID int64, limit, offset int) ([]*domain.WebhookEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.EventRepo.FindAll(ctx, projectID, limit, offset)
}

func shortSha(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}