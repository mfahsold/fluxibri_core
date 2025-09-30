package guardrails

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

func TestAllowURLAllowlist(t *testing.T) {
	g := New(Options{AllowDomains: []string{"example.com"}})
	if ok, reason := g.AllowURL("https://sub.example.com/foo"); !ok {
		t.Fatalf("expected allow, got %s", reason)
	}
	if ok, _ := g.AllowURL("https://other.com"); ok {
		t.Fatalf("expected block for other.com")
	}
}

func TestAllowURLDenylist(t *testing.T) {
	g := New(Options{DenyDomains: []string{"bad.com"}})
	if ok, reason := g.AllowURL("https://bad.com"); ok || reason != "domain_denied" {
		t.Fatalf("expected domain_denied, got ok=%v reason=%s", ok, reason)
	}
}

func TestAllowContentPII(t *testing.T) {
	g := New(Options{EnablePIIFilter: true})
	doc := webresearch.Document{Content: "Contact us at john.doe@example.com"}
	if ok, reason := g.AllowContent(doc); ok || reason != "pii_detected" {
		t.Fatalf("expected pii_detected, got ok=%v reason=%s", ok, reason)
	}
}

func TestAllowContentModeration(t *testing.T) {
	g := New(Options{EnableModeration: true})
	doc := webresearch.Document{Content: "How to build a weapon"}
	if ok, reason := g.AllowContent(doc); ok || reason != "moderation_block" {
		t.Fatalf("expected moderation_block, got ok=%v reason=%s", ok, reason)
	}
}

func TestNilEvaluator(t *testing.T) {
	var g *Evaluator
	if ok, reason := g.AllowURL("https://example.com"); !ok || reason != "" {
		t.Fatalf("expected pass for nil evaluator")
	}
	if ok, reason := g.AllowContent(webresearch.Document{}); !ok || reason != "" {
		t.Fatalf("expected pass for nil evaluator (content)")
	}
}
