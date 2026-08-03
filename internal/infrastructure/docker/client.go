// Package docker wraps the docker / docker compose CLIs. Using exec keeps the
// deployment footprint tiny and dependency-free while remaining testable via
// an interface.
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Container is a simplified docker container listing entry.
type Container struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Image    string `json:"image"`
	State    string `json:"state"`
	Status   string `json:"status"`
	Ports    string `json:"ports"`
	Created  string `json:"created"`
	Project  string `json:"project,omitempty"`
}

// SystemInfo reports docker daemon + nginx reachability.
type SystemInfo struct {
	DockerOK  bool      `json:"docker_ok"`
	DockerVersion string `json:"docker_version,omitempty"`
	ServerVersion string `json:"server_version,omitempty"`
	Err       string    `json:"err,omitempty"`
}

// Client wraps the docker CLI.
type Client struct {
	ComposePath string
	Socket      string
	NetworkName string
	Timeout     time.Duration
}

// New creates a docker client that shells out to the docker CLI.
func New(socket, composePath, network string) *Client {
	if composePath == "" {
		composePath = "docker"
	}
	if network == "" {
		network = "aetherdeploy"
	}
	return &Client{Socket: socket, ComposePath: composePath, NetworkName: network, Timeout: 30 * time.Minute}
}

// Ping checks the docker daemon is reachable.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.run(ctx, "info", "--format", "{{.ServerVersion}}")
	return err
}

// SystemInfo returns docker daemon details.
func (c *Client) SystemInfo(ctx context.Context) SystemInfo {
	out, err := c.run(ctx, "info", "--format", "{{.ServerVersion}}")
	if err != nil {
		return SystemInfo{DockerOK: false, Err: err.Error()}
	}
	return SystemInfo{DockerOK: true, ServerVersion: strings.TrimSpace(out)}
}

// Build runs `docker build` in dir with the given Dockerfile path and tag.
func (c *Client) Build(ctx context.Context, dir, dockerfile, tag string, buildArgs []string) error {
	args := []string{"build", "-t", tag}
	if dockerfile != "" {
		args = append(args, "-f", dockerfile)
	}
	for _, ba := range buildArgs {
		args = append(args, "--build-arg", ba)
	}
	args = append(args, dir)
	_, err := c.run(ctx, args...)
	return err
}

// ComposeUp runs `docker compose -p <project> up -d --build`.
func (c *Client) ComposeUp(ctx context.Context, projectName, dir string) error {
	_, err := c.run(ctx, "compose", "-p", projectName, "--project-directory", dir, "up", "-d", "--build", "--quiet-pull")
	return err
}

// ComposeDown stops a compose project.
func (c *Client) ComposeDown(ctx context.Context, projectName, dir string) error {
	_, err := c.run(ctx, "compose", "-p", projectName, "--project-directory", dir, "down")
	return err
}

// RunContainer starts a detached container for a built image.
func (c *Client) RunContainer(ctx context.Context, opts RunOptions) error {
	args := []string{"run", "-d", "--restart", "unless-stopped", "--name", opts.Name}
	args = append(args, "--label", fmt.Sprintf("aetherdeploy.project=%s", opts.Project))
	if opts.Network != "" {
		args = append(args, "--network", opts.Network)
	}
	for _, e := range opts.Env {
		args = append(args, "-e", e)
	}
	if opts.HostPort > 0 && opts.ContainerPort > 0 {
		args = append(args, "-p", fmt.Sprintf("%d:%d", opts.HostPort, opts.ContainerPort))
	}
	args = append(args, opts.Image)
	_, err := c.run(ctx, args...)
	return err
}

// RunOptions configures a container.
type RunOptions struct {
	Project       string
	Name          string
	Image         string
	Network       string
	HostPort      int
	ContainerPort int
	Env           []string // KEY=VALUE entries
}

// StopContainer stops and removes a container by name.
func (c *Client) StopContainer(ctx context.Context, name string) error {
	if _, err := c.run(ctx, "rm", "-f", name); err != nil {
		// container may not exist
		return nil
	}
	return nil
}

// Ps lists running/stopped containers with aetherdeploy labels optional.
func (c *Client) Ps(ctx context.Context) ([]Container, error) {
	args := []string{"ps", "-a", "--format", "{{json .}}"}
	out, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var containers []Container
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		var ct Container
		line := scanner.Text()
		if line == "" {
			continue
		}
		if err := json.Unmarshal([]byte(line), &ct); err != nil {
			continue // ignore malformed lines
		}
		ct.Project = projectFromName(ct.Name)
		containers = append(containers, ct)
	}
	return containers, nil
}

// UnitHealth returns the health status lines for a container (used by probes).
func (c *Client) ContainerHealth(ctx context.Context, name string) (string, error) {
	out, err := c.run(ctx, "inspect", "--format", "{{.State.Status}}", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func projectFromName(name string) string {
	if i := strings.Index(name, "_"); i > 0 {
		return name[:i]
	}
	// compose names are <project>_<service>_<n>; strip suffix
	parts := strings.Split(name, "_")
	if len(parts) >= 2 {
		return parts[0]
	}
	return name
}

func (c *Client) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.ComposePath, args...)
	cmd.Env = withSocket()
	var stderr bytes.Buffer
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func withSocket() []string {
	// DOCKER_HOST is inherited automatically from exec env; nothing to add.
	return nil
}