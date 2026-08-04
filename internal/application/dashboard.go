package application

import (
	"context"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/docker"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/metrics"
)

// DashboardData is the aggregate view shown on the dashboard page.
type DashboardData struct {
	Metrics      metrics.Snapshot  `json:"metrics"`
	Docker       docker.SystemInfo `json:"docker"`
	NginxOK      bool              `json:"nginx_ok"`
	Containers   []docker.Container `json:"containers"`
	Projects     []*domain.Project `json:"projects"`
	Deployments  []*domain.Deployment `json:"recent_deployments"`
	WebhookCount int64             `json:"webhook_count"`
	QueuePending int               `json:"queue_pending"`
	QueueRunning int               `json:"queue_running"`
	Uptime       time.Duration     `json:"server_uptime"`
}

// DashboardService aggregates status for the dashboard.
type DashboardService struct {
	Projects    domain.ProjectRepository
	Deployments domain.DeploymentRepository
	Events      domain.WebhookEventRepository
	Docker      *docker.Client
	Proxy       domain.ProxyProvider
	Queue       QueueStats
	StartedAt   time.Time
}

// QueueStats reports live queue occupancy.
type QueueStats interface {
	Len() int
	Running() int
}

// NewDashboardService builds the service.
func NewDashboardService(projects domain.ProjectRepository, deployments domain.DeploymentRepository, events domain.WebhookEventRepository, dockerClient *docker.Client, proxy domain.ProxyProvider, queue QueueStats) *DashboardService {
	return &DashboardService{
		Projects:    projects,
		Deployments: deployments,
		Events:      events,
		Docker:      dockerClient,
		Proxy:       proxy,
		Queue:       queue,
		StartedAt:   time.Now(),
	}
}

// Summary builds the dashboard payload.
func (s *DashboardService) Summary(ctx context.Context) (*DashboardData, error) {
	data := &DashboardData{}

	data.Metrics = metrics.Read()
	if s.Docker != nil {
		data.Docker = s.Docker.SystemInfo(ctx)
	}
	if data.Docker.DockerOK {
		containers, err := s.Docker.Ps(ctx)
		if err == nil {
			data.Containers = containers
		}
	}
	if s.Proxy != nil {
		data.NginxOK = s.Proxy.Status(ctx) == nil
	}

	projects, err := s.Projects.FindAll(ctx)
	if err == nil {
		data.Projects = projects
	}
	deployments, err := s.Deployments.FindAll(ctx, domain.DeploymentFilter{Limit: 10, Offset: 0})
	if err == nil {
		data.Deployments = deployments
		for _, d := range data.Deployments {
			for _, p := range projects {
				if p.ID == d.ProjectID {
					d.ProjectName = p.Name
					break
				}
			}
		}
	}

	if s.Queue != nil {
		data.QueuePending = s.Queue.Len()
		data.QueueRunning = s.Queue.Running()
	}
	data.Uptime = time.Since(s.StartedAt)
	return data, nil
}