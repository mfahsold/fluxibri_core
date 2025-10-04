//go:build latentpb

package main

import (
	"strings"
	"testing"
)

func TestStripContextMarkers(t *testing.T) {
	raw := "What is Fluxibri?\n\n[CONTEXT_SNIPPETS]\n- Fluxibri is a retrieval engine.\n[END_CONTEXT]\n"
	clean := stripContextMarkers(raw)
	if clean != "What is Fluxibri?" {
		t.Fatalf("stripContextMarkers returned %q", clean)
	}
}

func TestParseExplicitContext(t *testing.T) {
	raw := "Question\n[CONTEXT_SNIPPETS]\n- First context.\n- Second context\n[END_CONTEXT]\n"
	contexts, ok := parseExplicitContext(raw)
	if !ok {
		t.Fatalf("expected context block to be detected")
	}
	if len(contexts) != 2 {
		t.Fatalf("expected 2 contexts, got %d", len(contexts))
	}
	if contexts[0] != "First context." {
		t.Fatalf("unexpected context[0]: %q", contexts[0])
	}
}

func TestComposeRAGAnswerUsesContexts(t *testing.T) {
	query := "Explain Fluxibri latent reasoning"
	contexts := []string{
		"Source A: Fluxibri combines retrieval with latent planning for efficiency.",
		"Source B: Latent reasoning builds panels of vectors drawn from Warp-Core results.",
	}
	fallback := "fallback template"
	out := composeRAGAnswer(query, contexts, "coconut", fallback, []string{"fluxibri"})
	if out == fallback {
		t.Fatalf("expected RAG answer when contexts are available")
	}
	if !strings.Contains(out, "Context Highlights") {
		t.Fatalf("expected context highlights section: %q", out)
	}
	if !strings.Contains(out, "Sources [1-2]") {
		t.Fatalf("expected synthesis to reference sources: %q", out)
	}
}
