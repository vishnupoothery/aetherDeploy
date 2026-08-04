// Package scm implements SCMProvider integrations. GitHub is the first
// supported provider; the registry makes it easy to add GitLab/Gitea later.
package scm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

// GitHub implements domain.SCMProvider for GitHub webhooks.
type GitHub struct{}

// NewGitHub creates the GitHub SCM provider.
func NewGitHub() *GitHub { return &GitHub{} }

// Name implements domain.SCMProvider.
func (g *GitHub) Name() string { return "github" }

// VerifySignature checks the X-Hub-Signature-256 header against the payload
// using the project's webhook secret (HMAC-SHA256, hex-encoded sha256=...).
func (g *GitHub) VerifySignature(secret string, payload []byte, header string) bool {
	if secret == "" || header == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.TrimSpace(header)))
}

// githubPushEvent is the subset of the GitHub push payload we care about.
type githubPushEvent struct {
	Ref    string `json:"ref"`
	Head   string `json:"after"`
	Before string `json:"before"`
	Deleted bool  `json:"deleted"`
}

// ParseEvent decodes a GitHub push webhook body into a normalized event.
func (g *GitHub) ParseEvent(payload []byte) (*domain.SCMEvent, error) {
	var ev githubPushEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, fmt.Errorf("invalid github payload: %w", err)
	}
	if ev.Ref == "" {
		return nil, fmt.Errorf("missing ref in github payload")
	}
	return &domain.SCMEvent{
		Ref:   ev.Ref,
		Sha:   ev.Head,
		Event: "push",
	}, nil
}

// ShortRef converts "refs/heads/main" to "main".
func ShortRef(ref string) string {
	if strings.HasPrefix(ref, "refs/heads/") {
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	return ref
}