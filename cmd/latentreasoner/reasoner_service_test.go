//go:build latentpb

package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/spf13/viper"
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

func TestRunLatentModePlanLimitAndConfidence(t *testing.T) {
	store := latent.NewPanelStore(6)
	panel := store.GetOrCreate("session-deep", 32, 64)

	service := &latentReasonerService{
		panelStore: store,
		embedFunc: func(text string) ([]float32, error) {
			return latent.SimpleTextEmbedding(text, panel.VectorDim), nil
		},
	}
	service.modelRunner = &stubModelRunner{
		vectorDim:    panel.VectorDim,
		text:         "Mehrstufiger Plan: Panel verdichtet die Streuung, anschliessend ONNX-Decoder liefert das praezise Fazit.",
		conf:         0.81,
		refineCopies: 3,
		noise:        0.05,
	}

	contextDocs := []string{
		"Spectrometric studies show Rayleigh scattering scales inversely with wavelength to the fourth power.",
		"Atmospheric nitrogen and oxygen dominate scattering interactions for daylight conditions.",
		"Human color perception peaks in blue wavelengths during clear sky scenarios.",
	}

	profile := latentModeProfile{
		name:          "coconut",
		summarySize:   6,
		planLimit:     5,
		fallbackSteps: 6,
		computeLayers: 6,
	}

	reply, err := service.runLatentMode(
		context.Background(),
		"Wie laesst sich der blaue Himmel modellieren?",
		contextDocs,
		panel,
		profile,
		0,
		[]string{"Rayleigh scattering", "atmospheric physics"},
		0.82,
		false,
	)
	if err != nil {
		t.Fatalf("runLatentMode returned error: %v", err)
	}
	if len(reply.Trace) != panel.VectorDim {
		t.Fatalf("expected latent trace dim %d, got %d", panel.VectorDim, len(reply.Trace))
	}
	if !strings.Contains(reply.EvidenceNote, "latent=5") {
		t.Fatalf("expected plan limit to cap latent vectors: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.EvidenceNote, "decode_used=true") {
		t.Fatalf("expected decoder usage to be captured: %q", reply.EvidenceNote)
	}
	if reply.Confidence < 0.6 {
		t.Fatalf("expected confidence to reflect decoded signal, got %.2f", reply.Confidence)
	}
	if !strings.Contains(reply.FinalAnswer, "Mehrstufiger Plan") {
		t.Fatalf("expected decoded plan text to appear in answer: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.FinalAnswer, "Context Highlights") {
		t.Fatalf("expected context highlights in final answer")
	}

	t.Logf("Deep latent answer preview:\n%s", reply.FinalAnswer)
	t.Logf("Deep latent evidence: %s", reply.EvidenceNote)
}

func TestRunLatentModeProviderVariantsConfidence(t *testing.T) {
	cases := []struct {
		name         string
		provider     string
		decay        float64
		refineCopies int
		noise        float32
		retrieval    float64
	}{
		{
			name:         "cpu_decay95",
			provider:     "cpu",
			decay:        0.95,
			refineCopies: 3,
			noise:        0.08,
			retrieval:    0.88,
		},
		{
			name:         "cuda_decay92",
			provider:     "cuda",
			decay:        0.92,
			refineCopies: 4,
			noise:        0.06,
			retrieval:    0.9,
		},
		{
			name:         "tensorrt_decay90",
			provider:     "tensorrt",
			decay:        0.90,
			refineCopies: 5,
			noise:        0.05,
			retrieval:    0.87,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set("LATENT_MODEL_PROVIDER", tc.provider)
			viper.Set("LATENT_PANEL_DECAY", tc.decay)
			viper.Set("LATENT_CONTEXT_VECTOR_LIMIT", 8)

			store := latent.NewPanelStore(8)
			panel := store.GetOrCreate("session-"+tc.name, 40, 64)

			service := &latentReasonerService{
				panelStore: store,
				embedFunc: func(text string) ([]float32, error) {
					return latent.SimpleTextEmbedding(text, panel.VectorDim), nil
				},
			}
			service.modelRunner = &stubModelRunner{
				vectorDim:    panel.VectorDim,
				text:         fmt.Sprintf("Provider %s liefert dekodierte Antwort mit stabiler Panel-Dichte und vermeidet Jitter durch vorgezogene Panel-Normalisierung. Im zweiten Schritt nutzt Provider %s adaptive Batchgrößen, um mehrstufige Pläne konsistent zu halten.", tc.provider, tc.provider),
				conf:         0.78,
				refineCopies: tc.refineCopies,
				noise:        tc.noise,
			}

			baseContexts := []string{
				"Atmospheric scattering follows a wavelength^-4 relationship under clear-sky conditions, explaining the baseline query.",
				"Panel compression benefits from preserving high-variance latent dimensions before decode.",
				"Confidence improves when retrievers surface mutually supporting evidence across snippets.",
			}

			switch tc.provider {
			case "cpu":
				baseContexts = append(baseContexts,
					"CPU execution relies on threaded BLAS kernels; batching latent panels reduces cache churn.",
					"Provider cpu keeps memory locality high, which helps deterministic latent panel decay.")
			case "cuda":
				baseContexts = append(baseContexts,
					"CUDA execution overlaps decode streams with host uploads to hide latency spikes.",
					"Provider cuda leverages Tensor Cores for mixed-precision latent matmuls, boosting throughput.")
			case "tensorrt":
				baseContexts = append(baseContexts,
					"TensorRT engines fuse layer norms and attention ops, trimming decode latency for small panels.",
					"Provider tensorrt prefers INT8 calibration, so latent vectors must stay within normalised bounds.")
			}

			contextDocs := baseContexts

			profile := latentModeProfile{
				name:          "coconut",
				summarySize:   8,
				planLimit:     6,
				fallbackSteps: 5,
				computeLayers: 5,
			}

			reply, err := service.runLatentMode(
				context.Background(),
				"Welche Provider optimieren die latente Himmelsmodellierung?",
				contextDocs,
				panel,
				profile,
				0,
				[]string{"Rayleigh scattering", "provider tuning"},
				tc.retrieval,
				false,
			)
			if err != nil {
				t.Fatalf("runLatentMode returned error: %v", err)
			}
			if len(reply.Trace) != panel.VectorDim {
				t.Fatalf("expected latent trace dim %d, got %d", panel.VectorDim, len(reply.Trace))
			}

			traceQuality := assessTraceQuality(reply.Trace)
			if traceQuality < 0.55 {
				t.Fatalf("expected trace quality >=0.55, got %.2f", traceQuality)
			}
			if traceQuality > 0.9 {
				t.Fatalf("trace quality should respect upper clamp, got %.2f", traceQuality)
			}

			if !strings.Contains(reply.EvidenceNote, "latent=6") {
				t.Fatalf("expected latent plan size to respect plan limit: %q", reply.EvidenceNote)
			}
			if !strings.Contains(reply.EvidenceNote, "decode_used=true") {
				t.Fatalf("expected decoder usage to be captured: %q", reply.EvidenceNote)
			}
			if reply.Confidence <= 0.68 {
				t.Fatalf("expected blended confidence to remain high, got %.2f", reply.Confidence)
			}
			if reply.Confidence > 0.95 {
				t.Fatalf("expected confidence clamp to 0.95, got %.2f", reply.Confidence)
			}
			if !strings.Contains(reply.FinalAnswer, "Provider "+tc.provider) {
				t.Fatalf("expected decoded output to reference provider %q", tc.provider)
			}
			if !strings.Contains(reply.FinalAnswer, "Context Highlights") {
				t.Fatalf("expected context highlights in final answer")
			}

			// Simulate persistence to feed panel memory for follow-up turn
			service.persistTurnArtifacts("session-"+tc.name, panel, 0, contextDocs, false, float64(tc.retrieval), reply)

			extendedContexts := append(contextDocs,
				"Historical telemetry shows provider "+tc.provider+" maintains confidence above 0.75 over long traces.",
				"Multi-turn latent plans benefit from decay factors near "+fmt.Sprintf("%.2f", tc.decay)+" when batching queries.")

			profileFollow := latentModeProfile{
				name:          "coconut",
				summarySize:   10,
				planLimit:     8,
				fallbackSteps: 7,
				computeLayers: 7,
			}

			replyFollow, err := service.runLatentMode(
				context.Background(),
				"Wie stabilisiert Provider "+tc.provider+" mehrstufige latente Pläne?",
				extendedContexts,
				panel,
				profileFollow,
				8,
				[]string{"latente Plaene", "stabilisierung"},
				tc.retrieval+0.04,
				false,
			)
			if err != nil {
				t.Fatalf("runLatentMode follow-up returned error: %v", err)
			}
			if len(replyFollow.Trace) != panel.VectorDim {
				t.Fatalf("expected follow-up latent trace dim %d, got %d", panel.VectorDim, len(replyFollow.Trace))
			}
			if !strings.Contains(replyFollow.EvidenceNote, "latent=8") {
				t.Fatalf("expected extended plan limit in evidence note: %q", replyFollow.EvidenceNote)
			}
			if !strings.Contains(replyFollow.EvidenceNote, "ctx=7") {
				t.Fatalf("expected follow-up evidence to reflect additional contexts: %q", replyFollow.EvidenceNote)
			}
			if replyFollow.Confidence <= reply.Confidence {
				t.Fatalf("expected follow-up confidence %.2f to exceed initial %.2f", replyFollow.Confidence, reply.Confidence)
			}
			if !strings.Contains(strings.ToLower(replyFollow.FinalAnswer), "mehrstufige") {
				t.Fatalf("expected follow-up answer to mention multi-stage planning: %q", replyFollow.FinalAnswer)
			}
			if !strings.Contains(replyFollow.FinalAnswer, "Provider "+tc.provider) {
				t.Fatalf("expected follow-up answer to maintain provider attribution: %q", replyFollow.FinalAnswer)
			}
			if !strings.Contains(replyFollow.FinalAnswer, "Context Highlights") {
				t.Fatalf("expected follow-up answer to retain highlights section")
			}

			traceQualityFollow := assessTraceQuality(replyFollow.Trace)
			if traceQualityFollow+0.01 < traceQuality {
				t.Fatalf("expected follow-up trace quality %.2f to build on initial %.2f", traceQualityFollow, traceQuality)
			}

			t.Logf("Provider %s latent answer preview (turn 1):\n%s", tc.provider, reply.FinalAnswer)
			t.Logf("Provider %s evidence (turn 1): %s", tc.provider, reply.EvidenceNote)
			t.Logf("Provider %s latent answer preview (turn 2):\n%s", tc.provider, replyFollow.FinalAnswer)
			t.Logf("Provider %s evidence (turn 2): %s", tc.provider, replyFollow.EvidenceNote)
		})
	}
}

type stubModelRunner struct {
	vectorDim    int
	text         string
	conf         float32
	refineCopies int
	noise        float32
}

func (s *stubModelRunner) Refine(ctx context.Context, panel [][]float32) ([][]float32, error) {
	if len(panel) == 0 {
		return [][]float32{{0}}, nil
	}
	copies := s.refineCopies
	if copies <= 1 {
		copies = 1
	}
	refined := make([][]float32, 0, len(panel)*copies)
	for _, vec := range panel {
		if len(vec) == 0 {
			continue
		}
		for i := 0; i < copies; i++ {
			out := make([]float32, len(vec))
			copy(out, vec)
			if len(out) > 0 {
				if s.noise != 0 {
					out[i%len(out)] += s.noise
				} else {
					out[0] += 0.1
				}
			}
			refined = append(refined, out)
		}
	}
	if len(refined) == 0 {
		return [][]float32{{0}}, nil
	}
	return refined, nil
}

func (s *stubModelRunner) Decode(ctx context.Context, latent [][]float32, question string) (string, float32, error) {
	return s.text, s.conf, nil
}

func (s *stubModelRunner) Close() error { return nil }
