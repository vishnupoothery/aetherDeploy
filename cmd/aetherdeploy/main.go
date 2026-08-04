// Command aetherdeploy is the AetherDeploy deployment platform server.
//
// Usage:
//
//	aetherdeploy serve                  start the server (default)
//	aetherdeploy init                   generate a sample config file
//	aetherdeploy hash-password [pass]   print a bcrypt hash
//	aetherdeploy version                print version information
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/vishnu/aetherdeploy/internal/application"
	"github.com/vishnu/aetherdeploy/internal/config"
	httpd "github.com/vishnu/aetherdeploy/internal/delivery/http"
	"github.com/vishnu/aetherdeploy/internal/delivery/sse"
	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/docker"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/git"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/health"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/nginx"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/scm"
	"github.com/vishnu/aetherdeploy/internal/pipeline"
	"github.com/vishnu/aetherdeploy/internal/queue"
	"github.com/vishnu/aetherdeploy/internal/repository"
	"github.com/vishnu/aetherdeploy/web"
	"golang.org/x/crypto/bcrypt"
)

var version = "0.1.0-dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "aetherdeploy:", err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-v":
			fmt.Println("aetherdeploy " + version)
			return nil
		case "hash-password":
			return hashPasswordCmd(args[1:])
		case "init":
			return initConfigCmd(args[1:])
		case "serve", "server":
			return serveCmd(args[1:])
		case "help", "--help", "-h":
			printUsage()
			return nil
		}
	}
	// default: serve with no extra args
	if len(args) == 0 {
		return serveCmd(nil)
	}
	fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
	printUsage()
	return errors.New("unknown command")
}

func printUsage() {
	fmt.Println(`AetherDeploy — lightweight self-hosted deployment platform.

Usage:
  aetherdeploy serve [--config path]      start the server (default command)
  aetherdeploy init [--output path]       write a sample config file
  aetherdeploy hash-password [password]   print a bcrypt hash for config
  aetherdeploy version                    print version`)
}

func hashPasswordCmd(args []string) error {
	password := args
	if len(password) == 0 {
		return errors.New("usage: aetherdeploy hash-password <password>")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password[0]), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	fmt.Println(string(hash))
	return nil
}

func initConfigCmd(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	out := fs.String("output", "aetherdeploy.yml", "output file path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	secret, err := config.GenerateSecret(32)
	if err != nil {
		return err
	}
	cfg := config.Default()
	cfg.Auth.JWTSecret = secret
	sample := sampleConfig(cfg)
	if err := os.WriteFile(*out, []byte(sample), 0o600); err != nil {
		return err
	}
	fmt.Printf("wrote config to %s\n", *out)
	return nil
}

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to config file (aetherdeploy.yml)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	log.Info("aetherdeploy starting", "version", version, "data_dir", cfg.Server.DataDir, "port", cfg.Server.Port)

	if err := ensureDirs(cfg); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Persistence.
	repos, err := repository.Open(ctx, filepath.Join(cfg.Server.DataDir, "aetherdeploy.db"))
	if err != nil {
		return err
	}
	defer repos.Close()

	// JWT secret: prefer settings store, fall back to config, else generate.
	jwtSecret := cfg.Auth.JWTSecret
	if jwtSecret == "" {
		jwtSecret, _ = repos.Settings.Get(ctx, application.SettingJWTSecret)
	}
	if jwtSecret == "" {
		jwtSecret, err = config.GenerateSecret(32)
		if err != nil {
			return err
		}
		_ = repos.Settings.Set(ctx, application.SettingJWTSecret, jwtSecret)
	}
	if _, err := repos.Settings.Get(ctx, application.SettingInstallTime); err == nil {
		_ = repos.Settings.Set(ctx, application.SettingInstallTime, time.Now().UTC().Format(time.RFC3339))
	}

	// Auth bootstrap.
	authSvc, err := application.NewAuthService(repos.Users, repos.Settings, jwtSecret, cfg.Auth.JWTExpiry)
	if err != nil {
		return err
	}
	if err := authSvc.BootstrapAdmin(ctx, cfg.Auth.AdminUsername, cfg.Auth.AdminPassword); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}

	// Infrastructure.
	gitClient := git.New(cfg.Git.MirrorDir, cfg.Git.CloneDepth, cfg.Git.UserEmail, cfg.Git.UserName, cfg.Git.Timeout)
	dockerClient := docker.New(cfg.Docker.Socket, cfg.Docker.ComposePath, cfg.Docker.NetworkName)
	nginxProvider := nginx.NewProvider(cfg.Nginx.ConfigDir, cfg.Nginx.WebRoot, cfg.Nginx.TestCmd, cfg.Nginx.ReloadCmd, cfg.Nginx.Enabled)
	healthChecker := health.NewHTTPChecker()
	githubSCM := scm.NewGitHub()

	// Provider registry.
	registry := domain.NewProviderRegistry()
	registry.RegisterBuilder(domain.TypeCompose, docker.ComposeBuilder())
	registry.RegisterDeployer(domain.TypeCompose, docker.ComposeDeployer(dockerClient))
	registry.RegisterBuilder(domain.TypeDockerfile, docker.DockerfileBuilder(dockerClient))
	registry.RegisterDeployer(domain.TypeDockerfile, docker.ContainerDeployer(dockerClient))
	registry.RegisterBuilder(domain.TypeGo, docker.GoBuilder(dockerClient))
	registry.RegisterDeployer(domain.TypeGo, docker.ContainerDeployer(dockerClient))
	registry.RegisterBuilder(domain.TypeNode, docker.NodeBuilder(dockerClient))
	registry.RegisterDeployer(domain.TypeNode, docker.ContainerDeployer(dockerClient))
	registry.RegisterBuilder(domain.TypePython, docker.PythonBuilder(dockerClient))
	registry.RegisterDeployer(domain.TypePython, docker.ContainerDeployer(dockerClient))
	registry.RegisterBuilder(domain.TypeStatic, docker.StaticBuilder(dockerClient))
	registry.RegisterDeployer(domain.TypeStatic, docker.StaticDeployer())
	registry.RegisterHealthChecker("http", healthChecker)
	registry.RegisterProxy(nginxProvider)
	registry.RegisterSCM(githubSCM)

	// Application wiring.
	hub := sse.NewHub(log)
	app := &application.App{
		Repos:        repos,
		Git:          gitClient,
		Docker:       dockerClient,
		Proxy:        nginxProvider,
		Log:          log,
		Hub:          hub,
		WorkDir:      filepath.Join(cfg.Server.DataDir, "work"),
		MaxRetries:   cfg.Queue.MaxRetries,
		RetryBackoff: cfg.Queue.RetryBackoff,
	}
	pipe := &pipeline.Pipeline{
		Git:        gitClient,
		Registry:   registry,
		Logs:       app,
		WorkDir:    app.WorkDir,
		HealthPort: cfg.Nginx.DefaultUpstreamPort,
	}
	app.Pipe = pipe

	// Queue.
	workerQueue := queue.New(cfg.Queue.Workers, log, app.HandleJob)
	app.Queue = workerQueue
	workerQueue.Start()
	defer workerQueue.Stop(context.Background())

	// Services.
	projectSvc := application.NewProjectService(repos.Projects, nginxProvider)
	deploySvc := application.NewDeploymentService(repos.Deployments, repos.Projects, repos.Logs, app, gitClient)
	webhookSvc := application.NewWebhookService(repos.Projects, repos.Events, repos.Deployments, githubSCM, app)
	settingsSvc := application.NewSettingsService(repos.Settings, version)
	dashSvc := application.NewDashboardService(repos.Projects, repos.Deployments, repos.Events, dockerClient, nginxProvider, workerQueue)

	// HTTP server.
	server := &httpd.Server{
		Log:      log,
		Auth:     authSvc,
		Projects: projectSvc,
		Deploys:  deploySvc,
		Webhooks: webhookSvc,
		Settings: settingsSvc,
		Dash:     dashSvc,
		Hub:      hub,
		FS:       web.Handler(),
	}
	httpSrv := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", httpSrv.Addr)
		errCh <- httpSrv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Warn("http shutdown", "err", err)
		}
		return nil
	}
}

func ensureDirs(cfg *config.Config) error {
	for _, d := range []string{cfg.Server.DataDir, cfg.Git.MirrorDir, cfg.Nginx.ConfigDir, cfg.Nginx.WebRoot, cfg.Nginx.WebRoot} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return fmt.Errorf("ensure dir %s: %w", d, err)
		}
	}
	return nil
}

func sampleConfig(cfg *config.Config) string {
	return fmt.Sprintf(`# AetherDeploy configuration
server:
  host: %s
  port: %d
  data_dir: %s

auth:
  admin_username: %s
  # admin_password: "change-me"        # set on first boot (or via AETHER_ADMIN_PASSWORD)
  jwt_secret: %s
  jwt_expiry: 24h

queue:
  workers: %d
  job_timeout: 30m
  retry_backoff: 5s
  max_retries: 3

git:
  mirror_dir: %s
  clone_depth: 50
  user_email: %s
  user_name: %s
  timeout: 30m

nginx:
  enabled: true
  config_dir: %s
  reload_cmd: "nginx -s reload"
  test_cmd: "nginx -t"
  web_root: %s
  default_upstream_port: 8080

docker:
  socket: unix:///var/run/docker.sock
  compose_path: docker
  network_name: aetherdeploy
`,
		cfg.Server.Host, cfg.Server.Port, cfg.Server.DataDir,
		cfg.Auth.AdminUsername, cfg.Auth.JWTSecret,
		cfg.Queue.Workers,
		cfg.Git.MirrorDir, cfg.Git.UserEmail, cfg.Git.UserName,
		cfg.Nginx.ConfigDir, cfg.Nginx.WebRoot)
}

