package http

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/vishnu/aetherdeploy/internal/application"
	"github.com/vishnu/aetherdeploy/internal/config"
	"github.com/vishnu/aetherdeploy/internal/delivery/sse"
	"github.com/vishnu/aetherdeploy/internal/domain"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/nginx"
	"github.com/vishnu/aetherdeploy/internal/infrastructure/scm"
	"github.com/vishnu/aetherdeploy/internal/queue"
	"github.com/vishnu/aetherdeploy/internal/repository"
	"github.com/vishnu/aetherdeploy/web"
)

func newTestServer(t *testing.T) (*Server, *repository.Repositories, *application.ProjectService) {
	t.Helper()
	ctx := context.Background()
	repos, err := repository.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repos.Close() })

	secret, _ := config.GenerateSecret(32)
	authSvc, err := application.NewAuthService(repos.Users, repos.Settings, secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := authSvc.BootstrapAdmin(ctx, "admin", "pass"); err != nil {
		t.Fatal(err)
	}

	proxy := nginx.NewProvider(filepath.Join(t.TempDir(), "nginx"), filepath.Join(t.TempDir(), "web"), "", "", true)
	projectSvc := application.NewProjectService(repos.Projects, proxy)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	q := queue.New(1, log, func(ctx context.Context, job *queue.Job) error { return nil })
	q.Start()
	t.Cleanup(func() { q.Stop(ctx) })

	githubSCM := scm.NewGitHub()
	app := &application.App{Repos: repos, Log: log, Hub: sse.NewHub(log), Queue: q, MaxRetries: 1, RetryBackoff: time.Millisecond}
	deploySvc := application.NewDeploymentService(repos.Deployments, repos.Projects, repos.Logs, app, nil)
	webhookSvc := application.NewWebhookService(repos.Projects, repos.Events, repos.Deployments, githubSCM, app)
	settingsSvc := application.NewSettingsService(repos.Settings, "test")
	dashSvc := application.NewDashboardService(repos.Projects, repos.Deployments, repos.Events, nil, proxy, q)

	server := &Server{
		Log:      log,
		Auth:     authSvc,
		Projects: projectSvc,
		Deploys:  deploySvc,
		Webhooks: webhookSvc,
		Settings: settingsSvc,
		Dash:     dashSvc,
		Hub:      sse.NewHub(log),
		FS:       web.Handler(),
	}
	return server, repos, projectSvc
}

func doLogin(t *testing.T, srv *Server) string {
	t.Helper()
	body := bytes.NewBufferString(`{"username":"admin","password":"pass"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Token
}

func authed(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	token := doLogin(t, srv)
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "http://test"+path, r)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	return rec
}

func TestHealthPublic(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://test/api/health", nil))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("ok")) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}
}

func TestUnauthorized(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://test/api/projects", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestProjectLifecycle(t *testing.T) {
	srv, repos, _ := newTestServer(t)

	rec := authed(t, srv, http.MethodPost, "/api/projects", map[string]any{
		"name":            "myapp",
		"repo_url":        "https://github.com/org/myapp.git",
		"branch":          "main",
		"deployment_type": "dockerfile",
		"auto_deploy":     true,
		"proxy":           map[string]any{"domain": "myapp.example.com", "target_port": 8080},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var p domain.Project
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if p.WebhookSecret == "" {
		t.Fatal("webhook secret should be generated")
	}

	rec = authed(t, srv, http.MethodGet, "/api/projects", nil)
	if rec.Code != 200 {
		t.Fatalf("list: %d", rec.Code)
	}

	rec = authed(t, srv, http.MethodPost, "/api/projects/"+itoa(p.ID)+"/deploy", map[string]any{})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("deploy: %d %s", rec.Code, rec.Body.String())
	}

	// The webhook secret must be usable for a signed delivery.
	delivery := `{"ref":"refs/heads/main","after":"deadbeefdeadbeefdeadbeefdeadbeefdeadbeef","deleted":false}`
	mac := hmac.New(sha256.New, []byte(p.WebhookSecret))
	mac.Write([]byte(delivery))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "http://test/api/webhooks/github/"+itoa(p.ID), bytes.NewReader([]byte(delivery)))
	req.Header.Set("X-GitHub-Delivery", "dlv-123")
	req.Header.Set("X-Hub-Signature-256", sig)
	rec = httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	var result application.Result
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if !result.Accepted || !result.Deployed {
		t.Fatalf("webhook result: %+v", result)
	}

	// Auth: after a webhook-triggered deployment, there should be a row.
	count, _ := repos.Deployments.Count(t.Context(), domain.DeploymentFilter{})
	if count < 2 {
		t.Fatalf("expected >= 2 deployments, got %d", count)
	}
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	srv, _, projectSvc := newTestServer(t)
	p, err := projectSvc.Create(t.Context(), &domain.Project{
		Name:           "proj",
		RepoURL:        "https://github.com/org/proj.git",
		DeploymentType: domain.TypeDockerfile,
		WebhookSecret:  "the-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"ref":"refs/heads/main","after":"abc"}`)
	sig := "sha256=deadbeef"
	req := httptest.NewRequest(http.MethodPost, "http://test/api/webhooks/github/"+itoa(p.ID), bytes.NewReader(body))
	req.Header.Set("X-GitHub-Delivery", "d1")
	req.Header.Set("X-Hub-Signature-256", sig)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("webhook should 200 even when rejected: %d", rec.Code)
	}
	var result application.Result
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Accepted {
		t.Fatal("bad signature should be rejected")
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}