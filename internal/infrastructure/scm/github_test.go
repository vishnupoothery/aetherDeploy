package scm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifySignature(t *testing.T) {
	secret := "webhook-secret-123"
	payload := []byte(`{"ref":"refs/heads/main","after":"abc123"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	header := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	g := NewGitHub()
	if !g.VerifySignature(secret, payload, header) {
		t.Fatal("expected valid signature to pass")
	}
	if g.VerifySignature(secret, payload, "sha256=deadbeef") {
		t.Fatal("expected tampered signature to fail")
	}
	if g.VerifySignature("", payload, header) {
		t.Fatal("expected empty secret to fail")
	}
	if g.VerifySignature(secret, payload, "") {
		t.Fatal("expected empty header to fail")
	}
}

func TestParseEvent(t *testing.T) {
	g := NewGitHub()
	ev, err := g.ParseEvent([]byte(`{"ref":"refs/heads/dev","after":"sha-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Ref != "refs/heads/dev" || ev.Sha != "sha-1" || ev.Event != "push" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if _, err := g.ParseEvent([]byte(`{}`)); err == nil {
		t.Fatal("expected error for payload without ref")
	}
	if _, err := g.ParseEvent([]byte(`not json`)); err == nil {
		t.Fatal("expected error for invalid json")
	}
}

func TestShortRef(t *testing.T) {
	if got := ShortRef("refs/heads/main"); got != "main" {
		t.Fatalf("ShortRef = %q", got)
	}
	if got := ShortRef("main"); got != "main" {
		t.Fatalf("ShortRef = %q", got)
	}
}