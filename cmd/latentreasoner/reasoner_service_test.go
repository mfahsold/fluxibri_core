//go:build latentpb

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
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

	t.Logf("Generated RAG answer preview:\n%s", out)
}

func TestRunLatentModeWithExplicitContext(t *testing.T) {
	store := latent.NewPanelStore(4)
	panel := store.GetOrCreate("session-explicit", 16, 64)

	service := &latentReasonerService{
		panelStore: store,
		embedFunc: func(text string) ([]float32, error) {
			return latent.SimpleTextEmbedding(text, panel.VectorDim), nil
		},
	}
	service.modelRunner = &stubModelRunner{
		vectorDim: panel.VectorDim,
		text:      "Der Himmel erscheint blau, weil Rayleigh-Streuung kurzwelliges Licht stärker streut.",
		conf:      0.92,
	}

	contextDocs := []string{
		"Rayleigh scattering causes blue wavelengths to scatter more strongly in Earth's atmosphere.",
		"Shorter wavelengths interact with atmospheric particles, leading to the blue appearance of the sky.",
	}

	profile := latentModeProfile{
		name:          "coconut",
		summarySize:   4,
		planLimit:     12,
		fallbackSteps: 4,
		computeLayers: 3,
	}

	reply, err := service.runLatentMode(
		context.Background(),
		"Warum ist der Himmel blau?",
		contextDocs,
		panel,
		profile,
		0,
		[]string{"Rayleigh scattering"},
		0.9,
		true,
	)
	if err != nil {
		t.Fatalf("runLatentMode returned error: %v", err)
	}

	if !strings.Contains(reply.FinalAnswer, "Context Highlights") {
		t.Fatalf("expected context highlights in answer: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.FinalAnswer, "Rayleigh scattering") {
		t.Fatalf("expected synthesized answer to mention Rayleigh scattering: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.EvidenceNote, "ctx=2") {
		t.Fatalf("expected evidence note to reflect provided contexts: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.EvidenceNote, "decode_used=true") {
		t.Fatalf("expected decoder to be used: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.FinalAnswer, "Der Himmel erscheint blau") {
		t.Fatalf("expected decoded text to appear in latent plan: %q", reply.FinalAnswer)
	}

	t.Logf("Latent answer:\n%s", reply.FinalAnswer)
	t.Logf("Evidence note: %s", reply.EvidenceNote)
}

type stubModelRunner struct {
	vectorDim int
	text      string
	conf      float32
}

func (s *stubModelRunner) Refine(ctx context.Context, panel [][]float32) ([][]float32, error) {
	if len(panel) == 0 {
		return [][]float32{{0}}, nil
	}
	refined := make([][]float32, len(panel))
	for i, vec := range panel {
		out := make([]float32, len(vec))
		copy(out, vec)
		if len(out) > 0 {
			out[0] += 0.1
		}
		refined[i] = out
	}
	return refined, nil
}

func (s *stubModelRunner) Decode(ctx context.Context, latent [][]float32, question string) (string, float32, error) {
	return s.text, s.conf, nil
}

func (s *stubModelRunner) Close() error { return nil }
