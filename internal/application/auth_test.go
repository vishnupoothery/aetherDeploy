package application

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/vishnu/aetherdeploy/internal/config"
	"github.com/vishnu/aetherdeploy/internal/repository"
)

func setupAuth(t *testing.T) (*AuthService, *repository.Repositories) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	repos, err := repository.Open(ctx, filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repos.Close() })

	secret, _ := config.GenerateSecret(32)
	svc, err := NewAuthService(repos.Users, repos.Settings, secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return svc, repos
}

func TestBootstrapAdminAndLogin(t *testing.T) {
	ctx := context.Background()
	svc, repos := setupAuth(t)

	if err := svc.BootstrapAdmin(ctx, "admin", "hunter2"); err != nil {
		t.Fatal(err)
	}
	n, _ := repos.Users.Count(ctx)
	if n != 1 {
		t.Fatalf("users = %d", n)
	}

	// Second bootstrap must not duplicate.
	if err := svc.BootstrapAdmin(ctx, "admin", "hunter2"); err != nil {
		t.Fatal(err)
	}
	n, _ = repos.Users.Count(ctx)
	if n != 1 {
		t.Fatalf("users after second bootstrap = %d", n)
	}

	token, err := svc.Login(ctx, "admin", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("empty token")
	}

	if _, err := svc.Login(ctx, "admin", "wrong"); err != ErrInvalidCredentials {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
	if _, err := svc.Login(ctx, "nobody", "hunter2"); err != ErrInvalidCredentials {
		t.Fatalf("expected invalid credentials for unknown user, got %v", err)
	}
}

func TestParseTokenRoundtrip(t *testing.T) {
	ctx := context.Background()
	svc, _ := setupAuth(t)
	if err := svc.BootstrapAdmin(ctx, "admin", "pw"); err != nil {
		t.Fatal(err)
	}
	token, err := svc.Login(ctx, "admin", "pw")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Username != "admin" || claims.Role != "admin" {
		t.Fatalf("claims = %+v", claims)
	}
	if _, err := svc.ParseToken("garbage.token.here"); err == nil {
		t.Fatal("expected parse failure for garbage token")
	}
}