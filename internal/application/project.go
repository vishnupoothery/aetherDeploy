package application

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/vishnu/aetherdeploy/internal/config"
	"github.com/vishnu/aetherdeploy/internal/domain"
)

// ProjectService manages project CRUD and webhook secrets.
type ProjectService struct {
	Projects  domain.ProjectRepository
	Proxy     domain.ProxyProvider
	SecretGen func(int) (string, error)
}

// NewProjectService builds the service.
func NewProjectService(projects domain.ProjectRepository, proxy domain.ProxyProvider) *ProjectService {
	return &ProjectService{Projects: projects, Proxy: proxy, SecretGen: config.GenerateSecret}
}

// Create validates and persists a new project, generating a webhook secret.
func (s *ProjectService) Create(ctx context.Context, p *domain.Project) (*domain.Project, error) {
	if err := validateProject(p); err != nil {
		return nil, err
	}
	if p.WebhookSecret == "" {
		secret, err := s.SecretGen(24)
		if err != nil {
			return nil, err
		}
		p.WebhookSecret = secret
	}
	p.Proxy.TargetPort = normalizeTargetPort(p.Proxy.TargetPort)
	return s.Projects.Create(ctx, p)
}

// Update persists project changes.
func (s *ProjectService) Update(ctx context.Context, p *domain.Project) error {
	if err := validateProject(p); err != nil {
		return err
	}
	p.Proxy.TargetPort = normalizeTargetPort(p.Proxy.TargetPort)
	return s.Projects.Update(ctx, p)
}

// Delete removes a project and its proxy config.
func (s *ProjectService) Delete(ctx context.Context, id int64) error {
	proj, err := s.Projects.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if proj == nil {
		return ErrNotFound
	}
	if s.Proxy != nil {
		_ = s.Proxy.Remove(ctx, proj)
	}
	return s.Projects.Delete(ctx, id)
}

// RegenerateSecret replaces a project's webhook secret.
func (s *ProjectService) RegenerateSecret(ctx context.Context, id int64) (string, error) {
	proj, err := s.Projects.FindByID(ctx, id)
	if err != nil {
		return "", err
	}
	if proj == nil {
		return "", ErrNotFound
	}
	secret, err := s.SecretGen(24)
	if err != nil {
		return "", err
	}
	proj.WebhookSecret = secret
	if err := s.Projects.Update(ctx, proj); err != nil {
		return "", err
	}
	return secret, nil
}

// List returns all projects sorted by name.
func (s *ProjectService) List(ctx context.Context) ([]*domain.Project, error) {
	projects, err := s.Projects.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(projects, func(i, j int) bool {
		return strings.ToLower(projects[i].Name) < strings.ToLower(projects[j].Name)
	})
	return projects, nil
}

// Get returns a single project.
func (s *ProjectService) Get(ctx context.Context, id int64) (*domain.Project, error) {
	p, err := s.Projects.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNotFound
	}
	return p, nil
}

// ParseCreate decodes a project create request body.
func ParseCreate(b []byte) (*domain.Project, error) {
	var p domain.Project
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func validateProject(p *domain.Project) error {
	if p == nil {
		return errors.New("project is required")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.RepoURL = strings.TrimSpace(p.RepoURL)
	if p.Name == "" {
		return errors.New("name is required")
	}
	if p.RepoURL == "" {
		return errors.New("repo_url is required")
	}
	if p.Branch == "" {
		p.Branch = "main"
	}
	if p.DeploymentType == "" {
		return errors.New("deployment_type is required")
	}
	switch p.DeploymentType {
	case domain.TypeCompose, domain.TypeDockerfile, domain.TypeGo, domain.TypeNode, domain.TypePython, domain.TypeStatic:
	default:
		return errors.New("unsupported deployment_type: " + string(p.DeploymentType))
	}
	if p.HealthCheck.Retries <= 0 {
		p.HealthCheck.Retries = 10
	}
	if p.HealthCheck.TimeoutSeconds <= 0 {
		p.HealthCheck.TimeoutSeconds = 5
	}
	return nil
}

func normalizeTargetPort(port int) int {
	if port <= 0 {
		return 8080
	}
	return port
}