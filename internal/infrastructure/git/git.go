// Package git wraps the git CLI for repository mirroring and checkouts.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Client clones and updates repositories.
type Client struct {
	MirrorDir string
	Depth     int
	UserEmail string
	UserName  string
	Timeout   time.Duration
}

// New creates a git client.
func New(mirrorDir string, depth int, userEmail, userName string, timeout time.Duration) *Client {
	if depth <= 0 {
		depth = 50
	}
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	return &Client{MirrorDir: mirrorDir, Depth: depth, UserEmail: userEmail, UserName: userName, Timeout: timeout}
}

// MirrorPath returns the bare-mirror path for a repository URL.
func (c *Client) MirrorPath(repoURL string) string {
	return filepath.Join(c.MirrorDir, sanitizeURL(repoURL)+".git")
}

// Update fetches the latest refs into the mirror, cloning it first if needed.
func (c *Client) Update(ctx context.Context, repoURL string) error {
	mirror := c.MirrorPath(repoURL)
	if _, err := os.Stat(mirror); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(c.MirrorDir, 0o750); err != nil {
			return fmt.Errorf("mkdir mirror dir: %w", err)
		}
		args := []string{"clone", "--mirror", "--quiet", repoURL, mirror}
		if err := c.run(ctx, c.MirrorDir, args...); err != nil {
			return fmt.Errorf("clone mirror: %w", err)
		}
		return nil
	}
	if err := c.run(ctx, mirror, "fetch", "--prune", "--quiet", "origin"); err != nil {
		return fmt.Errorf("fetch mirror: %w", err)
	}
	return nil
}

// Checkout materializes a working copy of the mirror at the given commit sha
// (or branch) into dest. The destination is wiped and re-checked-out.
func (c *Client) Checkout(ctx context.Context, repoURL, dest, ref string) error {
	mirror := c.MirrorPath(repoURL)
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	// Shallow-ish local clone from the mirror for speed and small footprint.
	if err := c.run(ctx, c.MirrorDir, "clone", "--quiet", "--no-checkout", mirror, dest); err != nil {
		return fmt.Errorf("clone working copy: %w", err)
	}
	if err := c.run(ctx, dest, "checkout", "--quiet", ref); err != nil {
		return fmt.Errorf("checkout %s: %w", ref, err)
	}
	// Normalize identity for any future operations the builder may perform.
	_ = c.run(ctx, dest, "config", "user.email", c.UserEmail)
	_ = c.run(ctx, dest, "config", "user.name", c.UserName)
	return nil
}

// ResolveRef converts a ref (branch name, tag, or sha) into a commit sha.
func (c *Client) ResolveRef(ctx context.Context, repoURL, ref string) (string, error) {
	mirror := c.MirrorPath(repoURL)
	if ref == "" {
		return "", errors.New("empty ref")
	}
	var out bytes.Buffer
	err := c.runOut(ctx, &out, mirror, "rev-parse", ref)
	if err != nil {
		// Try origin/ref fallback for plain branch names.
		err = c.runOut(ctx, &out, mirror, "rev-parse", "origin/"+ref)
		if err != nil {
			return "", fmt.Errorf("resolve ref %s: %w", ref, err)
		}
	}
	return strings.TrimSpace(out.String()), nil
}

// ShortSha truncates a sha to its short form.
func ShortSha(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func sanitizeURL(u string) string {
	r := strings.NewReplacer(
		"https://", "", "http://", "", "ssh://", "", "git@", "",
		":", "_", "/", "_", "?", "_", "&", "_", "=", "_",
	)
	return r.Replace(u)
}

func (c *Client) run(ctx context.Context, dir string, args ...string) error {
	return c.runOut(ctx, nil, dir, args...)
}

func (c *Client) runOut(ctx context.Context, out *bytes.Buffer, dir string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	if out != nil {
		cmd.Stdout = out
	}
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}