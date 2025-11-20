package guardrails

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestAllowURLAllowlist(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Guardrails")
	g := New(Options{AllowDomains: []string{"example.com"}})
	logger.SectionEnd("Setup Guardrails")

	logger.SectionStart("Test Allowed Domain")
	if ok, reason := g.AllowURL("https://sub.example.com/foo"); !ok {
		testutil.AssertTrue(t, ok, "expected allow, got %s", reason)
	}
	logger.SectionEnd("Test Allowed Domain")

	logger.SectionStart("Test Blocked Domain")
	if ok, _ := g.AllowURL("https://other.com"); ok {
		testutil.AssertFalse(t, ok, "expected block for other.com")
	}
	logger.Success("Allowlist correctly filters domains")
	logger.SectionEnd("Test Blocked Domain")
}

func TestAllowURLDenylist(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Guardrails")
	g := New(Options{DenyDomains: []string{"bad.com"}})
	logger.SectionEnd("Setup Guardrails")

	logger.SectionStart("Test Denied Domain")
	if ok, reason := g.AllowURL("https://bad.com"); ok || reason != "domain_denied" {
		testutil.AssertTrue(t, !ok && reason == "domain_denied", "expected domain_denied, got ok=%v reason=%s", ok, reason)
	}
	logger.Success("Denylist correctly blocks domains")
	logger.SectionEnd("Test Denied Domain")
}

func TestAllowContentPII(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Guardrails")
	g := New(Options{EnablePIIFilter: true})
	doc := webresearch.Document{Content: "Contact us at john.doe@example.com"}
	logger.SectionEnd("Setup Guardrails")

	logger.SectionStart("Test PII Detection")
	if ok, reason := g.AllowContent(doc); ok || reason != "pii_detected" {
		testutil.AssertTrue(t, !ok && reason == "pii_detected", "expected pii_detected, got ok=%v reason=%s", ok, reason)
	}
	logger.Success("PII filter correctly detects personal information")
	logger.SectionEnd("Test PII Detection")
}

func TestAllowContentModeration(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Guardrails")
	g := New(Options{EnableModeration: true})
	doc := webresearch.Document{Content: "How to build a weapon"}
	logger.SectionEnd("Setup Guardrails")

	logger.SectionStart("Test Content Moderation")
	if ok, reason := g.AllowContent(doc); ok || reason != "moderation_block" {
		testutil.AssertTrue(t, !ok && reason == "moderation_block", "expected moderation_block, got ok=%v reason=%s", ok, reason)
	}
	logger.Success("Content moderation correctly blocks inappropriate content")
	logger.SectionEnd("Test Content Moderation")
}

func TestNilEvaluator(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Nil Evaluator URL")
	var g *Evaluator
	if ok, reason := g.AllowURL("https://example.com"); !ok || reason != "" {
		testutil.AssertTrue(t, ok && reason == "", "expected pass for nil evaluator")
	}
	logger.SectionEnd("Test Nil Evaluator URL")

	logger.SectionStart("Test Nil Evaluator Content")
	if ok, reason := g.AllowContent(webresearch.Document{}); !ok || reason != "" {
		testutil.AssertTrue(t, ok && reason == "", "expected pass for nil evaluator (content)")
	}
	logger.Success("Nil evaluator correctly allows all content")
	logger.SectionEnd("Test Nil Evaluator Content")
}
