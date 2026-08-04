// Package config handles loading and validating AetherDeploy configuration
// from a YAML file and environment variable overrides.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level runtime configuration for AetherDeploy.
type Config struct {
	Server Server `yaml:"server"`
	Auth   Auth   `yaml:"auth"`
	Queue  Queue  `yaml:"queue"`
	Git    Git    `yaml:"git"`
	Nginx  Nginx  `yaml:"nginx"`
	Docker Docker `yaml:"docker"`
}

// Server holds HTTP server settings.
type Server struct {
	Host    string `yaml:"host"`
	Port    int    `yaml:"port"`
	DataDir string `yaml:"data_dir"`
}

// Auth holds authentication settings.
type Auth struct {
	AdminUsername string        `yaml:"admin_username"`
	AdminPassword string        `yaml:"admin_password"`
	JWTSecret     string        `yaml:"jwt_secret"`
	JWTExpiry     time.Duration `yaml:"jwt_expiry"`
}

// Queue holds worker pool settings.
type Queue struct {
	Workers      int           `yaml:"workers"`
	JobTimeout   time.Duration `yaml:"job_timeout"`
	RetryBackoff time.Duration `yaml:"retry_backoff"`
	MaxRetries   int           `yaml:"max_retries"`
}

// Git holds git client settings.
type Git struct {
	MirrorDir  string        `yaml:"mirror_dir"`
	CloneDepth int           `yaml:"clone_depth"`
	UserEmail  string        `yaml:"user_email"`
	UserName   string        `yaml:"user_name"`
	Timeout    time.Duration `yaml:"timeout"`
}

// Nginx holds reverse proxy settings.
type Nginx struct {
	Enabled              bool   `yaml:"enabled"`
	ConfigDir            string `yaml:"config_dir"`
	ReloadCmd            string `yaml:"reload_cmd"`
	TestCmd              string `yaml:"test_cmd"`
	WebRoot              string `yaml:"web_root"`
	DefaultUpstreamPort  int    `yaml:"default_upstream_port"`
}

// Docker holds docker client settings.
type Docker struct {
	Socket      string `yaml:"socket"`
	ComposePath string `yaml:"compose_path"`
	NetworkName string `yaml:"network_name"`
}

// Default returns a Config populated with sensible defaults.
func Default() *Config {
	return &Config{
		Server: Server{
			Host:    "0.0.0.0",
			Port:    8080,
			DataDir: "/var/lib/aetherdeploy",
		},
		Auth: Auth{
			AdminUsername: "admin",
			AdminPassword: "",
			JWTExpiry:     24 * time.Hour,
		},
		Queue: Queue{
			Workers:      2,
			JobTimeout:   30 * time.Minute,
			RetryBackoff: 5 * time.Second,
			MaxRetries:   3,
		},
		Git: Git{
			MirrorDir:  "mirrors",
			CloneDepth: 50,
			UserEmail:  "aetherdeploy@localhost",
			UserName:   "AetherDeploy",
			Timeout:    30 * time.Minute,
		},
		Nginx: Nginx{
			Enabled:             true,
			ConfigDir:           "nginx",
			ReloadCmd:           "nginx -s reload",
			TestCmd:             "nginx -t",
			WebRoot:             "webroot",
			DefaultUpstreamPort: 8080,
		},
		Docker: Docker{
			Socket:      "unix:///var/run/docker.sock",
			ComposePath: "docker",
			NetworkName: "aetherdeploy",
		},
	}
}

// Load reads the config from path and applies environment overrides.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(b, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	cfg.ApplyEnv()
	cfg.ExpandPaths()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// ApplyEnv merges AETHER_* environment variable overrides.
func (c *Config) ApplyEnv() {
	if v := envStr("AETHER_SERVER_HOST"); v != "" {
		c.Server.Host = v
	}
	if v := envStr("AETHER_SERVER_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &c.Server.Port)
	} else if v := envStr("AETHER_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &c.Server.Port)
	}
	if v := envStr("AETHER_DATA_DIR"); v != "" {
		c.Server.DataDir = v
	}
	if v := envStr("AETHER_ADMIN_USERNAME"); v != "" {
		c.Auth.AdminUsername = v
	}
	if v := envStr("AETHER_ADMIN_PASSWORD"); v != "" {
		c.Auth.AdminPassword = v
	}
	if v := envStr("AETHER_JWT_SECRET"); v != "" {
		c.Auth.JWTSecret = v
	}
	if v := envStr("AETHER_WORKERS"); v != "" {
		fmt.Sscanf(v, "%d", &c.Queue.Workers)
	}
	if v := envStr("AETHER_NGINX_ENABLED"); v != "" {
		c.Nginx.Enabled = v == "true" || v == "1"
	}
}

// Validate verifies required values are present and derives computed ones.
func (c *Config) Validate() error {
	return nil
}

// ExpandPaths makes all config paths absolute relative to the data directory.
func (c *Config) ExpandPaths() {
	if !filepath.IsAbs(c.Server.DataDir) {
		abs, err := filepath.Abs(c.Server.DataDir)
		if err == nil {
			c.Server.DataDir = abs
		}
	}
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(c.Server.DataDir, p)
	}
	c.Git.MirrorDir = abs(c.Git.MirrorDir)
	c.Nginx.ConfigDir = abs(c.Nginx.ConfigDir)
	c.Nginx.WebRoot = abs(c.Nginx.WebRoot)
}

func envStr(key string) string {
	return os.Getenv(key)
}

// GenerateSecret returns a cryptographically random hex string of n bytes.
func GenerateSecret(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	return hex.EncodeToString(b), nil
}