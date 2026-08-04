package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	cfg := Default()
	if cfg.Server.Port != 8080 {
		t.Fatalf("default port = %d", cfg.Server.Port)
	}
	if cfg.Queue.Workers != 2 {
		t.Fatalf("default workers = %d", cfg.Queue.Workers)
	}
}

func TestLoadYAMLAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.yml")
	content := `
server:
  host: 127.0.0.1
  port: 9000
auth:
  admin_username: ops
queue:
  workers: 4
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AETHER_DATA_DIR", dir)
	t.Setenv("AETHER_PORT", "9999")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Host != "127.0.0.1" {
		t.Fatalf("host = %q", cfg.Server.Host)
	}
	if cfg.Server.Port != 9999 {
		t.Fatalf("env override port = %d", cfg.Server.Port)
	}
	if cfg.Auth.AdminUsername != "ops" {
		t.Fatalf("admin username = %q", cfg.Auth.AdminUsername)
	}
	if cfg.Queue.Workers != 4 {
		t.Fatalf("workers = %d", cfg.Queue.Workers)
	}
	// Relative paths must be expanded against the data dir.
	if filepath.IsAbs(cfg.Git.MirrorDir) != true {
		t.Fatalf("mirror dir not absolute: %q", cfg.Git.MirrorDir)
	}
	if filepath.Dir(cfg.Git.MirrorDir) != dir {
		t.Fatalf("mirror dir not under data dir: %q", cfg.Git.MirrorDir)
	}
}

func TestGenerateSecret(t *testing.T) {
	a, err := GenerateSecret(32)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := GenerateSecret(32)
	if a == b {
		t.Fatal("secrets should differ")
	}
	if len(a) != 64 {
		t.Fatalf("hex length = %d", len(a))
	}
}

func TestJWTExpiryDefault(t *testing.T) {
	if Default().Auth.JWTExpiry != 24*time.Hour {
		t.Fatal("unexpected default expiry")
	}
}