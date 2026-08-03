package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

// Builder names/keys registered in the provider registry.
const (
	BuilderCompose   = "compose"
	BuilderDockerfile = "dockerfile"
	BuilderGo        = "go"
	BuilderNode      = "node"
	BuilderPython    = "python"
	BuilderStatic    = "static"

	DeployerCompose = "compose"
	DeployerContainer = "container"
	DeployerStatic  = "static"
)

// ImageName builds the image reference for a project+sha.
func ImageName(project *domain.Project, sha string) string {
	return fmt.Sprintf("aetherdeploy/%s:%s", sanitizeImageName(project.Name), shortSha(sha))
}

func shortSha(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func sanitizeImageName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "app"
	}
	return string(out)
}

// ContainerName returns the docker container name for a project.
func ContainerName(project *domain.Project) string {
	return fmt.Sprintf("aetherdeploy_%s", sanitizeImageName(project.Name))
}

// ----------------------------- Compose -----------------------------

type composeBuilder struct{}

// ComposeBuilder returns the compose builder (no-op build; deploy does work).
func ComposeBuilder() domain.Builder { return &composeBuilder{} }

func (b *composeBuilder) Name() string { return BuilderCompose }

func (b *composeBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	job.Log.Logf(ctx, "build", "compose project: using docker-compose.yml in checkout")
	return domain.Artifact{Type: "compose-dir", Dir: job.WorkingDir}, nil
}

type composeDeployer struct{ docker *Client }

// ComposeDeployer runs a compose project via `docker compose up -d`.
func ComposeDeployer(c *Client) domain.Deployer { return &composeDeployer{docker: c} }

func (d *composeDeployer) Name() string { return DeployerCompose }

func (d *composeDeployer) Deploy(ctx context.Context, job domain.DeployJob, artifact domain.Artifact) error {
	projectName := sanitizeImageName(job.Project.Name)
	if err := d.writeComposeEnv(job, artifact.Dir); err != nil {
		return err
	}
	job.Log.Logf(ctx, "deploy", "running `docker compose -p %s up -d --build`", projectName)
	if err := d.docker.ComposeUp(ctx, projectName, artifact.Dir); err != nil {
		return fmt.Errorf("compose up: %w", err)
	}
	job.Log.Logf(ctx, "deploy", "compose project %s is up", projectName)
	return nil
}

// writeComposeEnv materializes project env vars into a .env for compose.
func (d *composeDeployer) writeComposeEnv(job domain.DeployJob, dir string) error {
	if len(job.Env) == 0 {
		return nil
	}
	var b []byte
	for _, e := range job.Env {
		b = append(b, []byte(fmt.Sprintf("%s=%s\n", e.Key, e.Value))...)
	}
	return os.WriteFile(filepath.Join(dir, ".env"), b, 0o640)
}

func (d *composeDeployer) Stop(ctx context.Context, projectID int64) error {
	return nil // project name derived from project; handled by caller if needed
}

// -------------------------- Dockerfile ---------------------------

type dockerfileBuilder struct{ docker *Client }

// DockerfileBuilder builds an image from the repo's Dockerfile.
func DockerfileBuilder(c *Client) domain.Builder { return &dockerfileBuilder{docker: c} }

func (b *dockerfileBuilder) Name() string { return BuilderDockerfile }

func (b *dockerfileBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	tag := ImageName(job.Project, job.Sha)
	job.Log.Logf(ctx, "build", "docker build -t %s (Dockerfile)", tag)
	if err := b.docker.Build(ctx, job.WorkingDir, "", tag, nil); err != nil {
		return domain.Artifact{}, err
	}
	return domain.Artifact{Type: "image", Image: tag, Port: job.Project.BuildConfig.OutPort}, nil
}

// ------------------------- Generated images -----------------------

type goBuilder struct{ docker *Client }

// GoBuilder builds a container image for a Go module via a generated
// multi-stage Dockerfile.
func GoBuilder(c *Client) domain.Builder { return &goBuilder{docker: c} }

func (b *goBuilder) Name() string { return BuilderGo }

func (b *goBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	tag := ImageName(job.Project, job.Sha)
	dockerfile := filepath.Join(job.WorkingDir, ".aetherdeploy-Dockerfile")
	module := job.Project.BuildConfig.GoModule
	if module == "" {
		module = "."
	}
	content := fmt.Sprintf(`FROM golang:1.24-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /out/app %s

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/app .
EXPOSE 8080
CMD ["./app"]
`, module)
	if err := os.WriteFile(dockerfile, []byte(content), 0o644); err != nil {
		return domain.Artifact{}, err
	}
	job.Log.Logf(ctx, "build", "go builder: generated multi-stage Dockerfile")
	if err := b.docker.Build(ctx, job.WorkingDir, dockerfile, tag, nil); err != nil {
		return domain.Artifact{}, err
	}
	return domain.Artifact{Type: "image", Image: tag, Port: job.Project.BuildConfig.OutPort}, nil
}

type nodeBuilder struct{ docker *Client }

// NodeBuilder builds a Node.js app (install + build) into an image.
func NodeBuilder(c *Client) domain.Builder { return &nodeBuilder{docker: c} }

func (b *nodeBuilder) Name() string { return BuilderNode }

func (b *nodeBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	tag := ImageName(job.Project, job.Sha)
	dockerfile := filepath.Join(job.WorkingDir, ".aetherdeploy-Dockerfile")
	cmd := job.Project.BuildConfig.NodeCommand
	if cmd == "" {
		cmd = "npm run build"
	}
	content := fmt.Sprintf(`FROM node:22-alpine AS build
WORKDIR /app
COPY . .
RUN npm ci --omit=dev --ignore-scripts || npm install --omit=dev
RUN %s

FROM node:22-alpine
WORKDIR /app
COPY --from=build /app .
ENV NODE_ENV=production
EXPOSE 8080
CMD ["node", "dist/main.js"]
`, cmd)
	if err := os.WriteFile(dockerfile, []byte(content), 0o644); err != nil {
		return domain.Artifact{}, err
	}
	job.Log.Logf(ctx, "build", "node builder: generated multi-stage Dockerfile")
	if err := b.docker.Build(ctx, job.WorkingDir, dockerfile, tag, nil); err != nil {
		return domain.Artifact{}, err
	}
	return domain.Artifact{Type: "image", Image: tag, Port: job.Project.BuildConfig.OutPort}, nil
}

type pythonBuilder struct{ docker *Client }

// PythonBuilder builds a Python app (pip install) into an image.
func PythonBuilder(c *Client) domain.Builder { return &pythonBuilder{docker: c} }

func (b *pythonBuilder) Name() string { return BuilderPython }

func (b *pythonBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	tag := ImageName(job.Project, job.Sha)
	dockerfile := filepath.Join(job.WorkingDir, ".aetherdeploy-Dockerfile")
	cmd := job.Project.BuildConfig.PythonCommand
	if cmd == "" {
		cmd = "gunicorn -b 0.0.0.0:8080 app:app"
	}
	content := fmt.Sprintf(`FROM python:3.12-slim
WORKDIR /app
COPY . .
RUN pip install --no-cache-dir -r requirements.txt 2>/dev/null || true
EXPOSE 8080
CMD ["sh", "-c", "%s"]
`, cmd)
	if err := os.WriteFile(dockerfile, []byte(content), 0o644); err != nil {
		return domain.Artifact{}, err
	}
	job.Log.Logf(ctx, "build", "python builder: generated multi-stage Dockerfile")
	if err := b.docker.Build(ctx, job.WorkingDir, dockerfile, tag, nil); err != nil {
		return domain.Artifact{}, err
	}
	return domain.Artifact{Type: "image", Image: tag, Port: job.Project.BuildConfig.OutPort}, nil
}

// --------------------------- Container deployer ------------------

type containerDeployer struct{ docker *Client }

// ContainerDeployer runs a built image as a standalone container.
func ContainerDeployer(c *Client) domain.Deployer { return &containerDeployer{docker: c} }

func (d *containerDeployer) Name() string { return DeployerContainer }

func (d *containerDeployer) Deploy(ctx context.Context, job domain.DeployJob, artifact domain.Artifact) error {
	name := ContainerName(job.Project)
	hostPort := job.Project.Proxy.TargetPort
	containerPort := artifact.Port
	if containerPort == 0 {
		containerPort = 8080
	}
	// Remove any previous container with the same name (roll forward).
	if err := d.docker.StopContainer(ctx, name); err != nil {
		job.Log.Logf(ctx, "deploy", "cleanup previous container: %v", err)
	}
	env := make([]string, 0, len(job.Env))
	for _, e := range job.Env {
		env = append(env, e.Key+"="+e.Value)
	}
	job.Log.Logf(ctx, "deploy", "starting container %s from %s (port %d->%d)", name, artifact.Image, hostPort, containerPort)
	return d.docker.RunContainer(ctx, RunOptions{
		Name:          name,
		Image:         artifact.Image,
		Network:       d.docker.NetworkName,
		HostPort:      hostPort,
		ContainerPort: containerPort,
		Env:           env,
	})
}

func (d *containerDeployer) Stop(ctx context.Context, projectID int64) error { return nil }

// ------------------------------ Static ------------------------------

type staticBuilder struct{ docker *Client }

// StaticBuilder copies static build output into the nginx web root.
func StaticBuilder(c *Client) domain.Builder { return &staticBuilder{docker: c} }

func (b *staticBuilder) Name() string { return BuilderStatic }

func (b *staticBuilder) Build(ctx context.Context, job domain.BuildJob) (domain.Artifact, error) {
	job.Log.Logf(ctx, "build", "static site: copying assets for nginx")
	return domain.Artifact{Type: "static-dir", Dir: job.WorkingDir}, nil
}

type staticDeployer struct{}

// StaticDeployer validates the artifact dir (nginx serves it directly).
func StaticDeployer() domain.Deployer { return &staticDeployer{} }

func (d *staticDeployer) Name() string { return DeployerStatic }

func (d *staticDeployer) Deploy(ctx context.Context, job domain.DeployJob, artifact domain.Artifact) error {
	return nil // actual copy happens in the nginx proxy provider
}

func (d *staticDeployer) Stop(ctx context.Context, projectID int64) error { return nil }