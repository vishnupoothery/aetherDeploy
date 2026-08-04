package repository

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

func openTestRepo(t *testing.T) *Repositories {
	t.Helper()
	repos, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repos.Close() })
	return repos
}

func TestProjectCRUD(t *testing.T) {
	ctx := context.Background()
	repos := openTestRepo(t)

	p := &domain.Project{
		Name:           "demo",
		RepoURL:        "https://github.com/x/demo.git",
		Branch:         "main",
		DeploymentType: domain.TypeDockerfile,
		Env:            []domain.EnvVar{{Key: "A", Value: "1"}},
		Proxy:          domain.ProxyConfig{Domain: "d.example.com", TargetPort: 8080},
		AutoDeploy:     true,
	}
	created, err := repos.Projects.Create(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 {
		t.Fatal("id not assigned")
	}

	got, err := repos.Projects.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "demo" || got.DeploymentType != domain.TypeDockerfile {
		t.Fatalf("got %+v", got)
	}
	if len(got.Env) != 1 || got.Env[0].Key != "A" {
		t.Fatalf("env roundtrip failed: %+v", got.Env)
	}
	if got.Proxy.TargetPort != 8080 {
		t.Fatalf("proxy roundtrip failed: %+v", got.Proxy)
	}
	if !got.AutoDeploy {
		t.Fatal("auto_deploy roundtrip failed")
	}

	got.Name = "renamed"
	if err := repos.Projects.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	all, err := repos.Projects.FindAll(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "renamed" {
		t.Fatalf("find all: %+v err=%v", all, err)
	}

	if err := repos.Projects.Delete(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	gone, _ := repos.Projects.FindByID(ctx, got.ID)
	if gone != nil {
		t.Fatal("project should be gone")
	}
}

func TestDeploymentAndLogs(t *testing.T) {
	ctx := context.Background()
	repos := openTestRepo(t)

	proj, err := repos.Projects.Create(ctx, &domain.Project{
		Name:           "p",
		RepoURL:        "https://github.com/x/p.git",
		DeploymentType: domain.TypeDockerfile,
	})
	if err != nil {
		t.Fatal(err)
	}

	d := &domain.Deployment{
		ProjectID: proj.ID,
		Trigger:   domain.TriggerManual,
		Status:    domain.StatusQueued,
	}
	d, err = repos.Deployments.Create(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := repos.Deployments.SetRunning(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := repos.Logs.Append(ctx, d.ID, "build", "line one"); err != nil {
		t.Fatal(err)
	}
	if err := repos.Logs.Append(ctx, d.ID, "build", "line two"); err != nil {
		t.Fatal(err)
	}
	logs, err := repos.Logs.FindAll(ctx, d.ID)
	if err != nil || len(logs) != 2 {
		t.Fatalf("logs: %+v err=%v", logs, err)
	}
	if logs[0].Seq != 1 || logs[1].Seq != 2 {
		t.Fatalf("seq ordering broken: %+v", logs)
	}

	after, _ := repos.Logs.FindAfter(ctx, d.ID, 1, 10)
	if len(after) != 1 || after[0].Line != "line two" {
		t.Fatalf("FindAfter: %+v", after)
	}

	if err := repos.Deployments.SetFinished(ctx, d.ID, domain.StatusSuccess, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := repos.Deployments.FindByID(ctx, d.ID)
	if got.Status != domain.StatusSuccess || got.FinishedAt == nil {
		t.Fatalf("final state: %+v", got)
	}

	// Cascade delete removes logs.
	if err := repos.Deployments.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookEvents(t *testing.T) {
	ctx := context.Background()
	repos := openTestRepo(t)

	proj, err := repos.Projects.Create(ctx, &domain.Project{
		Name:           "p",
		RepoURL:        "https://github.com/x/p.git",
		DeploymentType: domain.TypeDockerfile,
	})
	if err != nil {
		t.Fatal(err)
	}

	ev := &domain.WebhookEvent{ProjectID: proj.ID, DeliveryID: "dlv-1", Event: "push", Ref: "refs/heads/main", Sha: "abc"}
	if err := repos.Events.Create(ctx, ev); err != nil {
		t.Fatal(err)
	}
	if ev.ID == 0 {
		t.Fatal("event id missing")
	}
	if err := repos.Events.UpdateStatus(ctx, ev.ID, "accepted"); err != nil {
		t.Fatal(err)
	}
	got, _ := repos.Events.FindByID(ctx, ev.ID)
	if got == nil || got.Status != "accepted" {
		t.Fatalf("event: %+v", got)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	repos := openTestRepo(t)

	if err := repos.Settings.Set(ctx, "k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := repos.Settings.Set(ctx, "k1", "v2"); err != nil {
		t.Fatal(err)
	}
	got, _ := repos.Settings.Get(ctx, "k1")
	if got != "v2" {
		t.Fatalf("settings upsert = %q", got)
	}
	all, _ := repos.Settings.All(ctx)
	if all["k1"] != "v2" {
		t.Fatalf("settings all = %v", all)
	}
}

func TestUserRepo(t *testing.T) {
	ctx := context.Background()
	repos := openTestRepo(t)

	if err := repos.Users.Create(ctx, &domain.User{Username: "u", PasswordHash: "h", Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	u, err := repos.Users.FindByUsername(ctx, "u")
	if err != nil || u == nil || u.Username != "u" {
		t.Fatalf("user: %+v err=%v", u, err)
	}
	missing, _ := repos.Users.FindByUsername(ctx, "nope")
	if missing != nil {
		t.Fatal("expected nil user")
	}
}