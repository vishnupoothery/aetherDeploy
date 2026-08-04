package nginx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

func TestRenderVhostProxy(t *testing.T) {
	dir := t.TempDir()
	p := NewProvider(dir, filepath.Join(dir, "web"), "", "", true)

	proj := &domain.Project{
		Name: "My App",
		Proxy: domain.ProxyConfig{
			Domain:      "app.example.com",
			TargetPort:  8080,
			WebSockets:  true,
			Compression: true,
		},
	}
	if err := p.Apply(context.Background(), proj); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, vhostFileName(proj)))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(b)
	for _, want := range []string{
		"server_name app.example.com;",
		"proxy_pass http://127.0.0.1:8080;",
		"proxy_set_header Upgrade $http_upgrade;",
		"gzip on;",
	} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("config missing %q:\n%s", want, cfg)
		}
	}
}

func TestRenderVhostStatic(t *testing.T) {
	dir := t.TempDir()
	p := NewProvider(dir, filepath.Join(dir, "web"), "", "", true)

	proj := &domain.Project{
		Name:           "site",
		DeploymentType: domain.TypeStatic,
		Proxy: domain.ProxyConfig{
			Subdomain:   "blog",
			Compression: true,
		},
	}
	if err := p.Apply(context.Background(), proj); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, vhostFileName(proj)))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(b)
	if !strings.Contains(cfg, "server_name blog;") {
		t.Fatalf("static vhost missing server_name:\n%s", cfg)
	}
	if !strings.Contains(cfg, "root "+filepath.Join(p.WebRoot, "site")) {
		t.Fatalf("static vhost missing root:\n%s", cfg)
	}
	if !strings.Contains(cfg, "try_files $uri /index.html;") {
		t.Fatalf("static vhost missing SPA fallback:\n%s", cfg)
	}
}

func TestDomainPriorityAndSanitize(t *testing.T) {
	if got := sanitize("My App/1!"); got != "My-App-1-" {
		t.Fatalf("sanitize = %q", got)
	}
	p := domain.ProxyConfig{Domain: "a.com", Subdomain: "b"}
	if p.DomainName() != "a.com" {
		t.Fatalf("domain should win, got %q", p.DomainName())
	}
	p = domain.ProxyConfig{Subdomain: "b"}
	if p.DomainName() != "b" {
		t.Fatalf("subdomain fallback got %q", p.DomainName())
	}
}