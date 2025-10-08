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
	out := composeRAGAnswer(query, contexts, "coconut", fallback, []string{"fluxibri"}, false, 0.5, 12)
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

	if !strings.Contains(reply.FinalAnswer, "Kontext-Highlights") {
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
	if !strings.Contains(reply.EvidenceNote, "ticks=") {
		t.Fatalf("expected evidence note to include tick count: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.FinalAnswer, "Der Himmel erscheint blau") {
		t.Fatalf("expected decoded text to appear in latent plan: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.FinalAnswer, "Simulierte Ticks") {
		t.Fatalf("expected final answer to surface tick summary: %q", reply.FinalAnswer)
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
		text:         "Mehrstufiger Plan: Panel verdichtet die Streuung, anschliessend ONNX-Decoder liefert ein detailliertes Fazit zur Rayleigh-Streuung und den beteiligten Molekülschwingungen.",
		conf:         0.86,
		refineCopies: 5,
		noise:        0.04,
	}

	contextDocs := []string{
		"Spectrometric studies show Rayleigh scattering scales inversely with wavelength to the fourth power.",
		"Atmospheric nitrogen and oxygen dominate scattering interactions for daylight conditions.",
		"Human visual perception peaks in blue wavelengths during clear-sky illumination.",
		"Sunlight entering the troposphere excites rotational-vibrational states whose emission is predominantly in the blue spectrum.",
	}

	profile := latentModeProfile{
		name:          "coconut",
		summarySize:   12,
		planLimit:     32,
		fallbackSteps: 140,
		computeLayers: 140,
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
	if !strings.Contains(reply.EvidenceNote, "latent=") || strings.Contains(reply.EvidenceNote, "latent=0") {
		t.Fatalf("expected latent vector count to be recorded: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.EvidenceNote, "decode_used=true") {
		t.Fatalf("expected decoder usage to be captured: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.EvidenceNote, "ticks=") {
		t.Fatalf("expected evidence note to include tick count: %q", reply.EvidenceNote)
	}
	if reply.Confidence < 0.6 {
		t.Fatalf("expected confidence to reflect decoded signal, got %.2f", reply.Confidence)
	}
	if !strings.Contains(reply.FinalAnswer, "Mehrstufiger Plan") {
		t.Fatalf("expected decoded plan text to appear in answer: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.FinalAnswer, "Kontext-Highlights") {
		t.Fatalf("expected context highlights in final answer")
	}
	if !strings.Contains(reply.FinalAnswer, "Simulierte Ticks") {
		t.Fatalf("expected answer to include tick summary line")
	}

	t.Logf("Deep latent answer preview:\n%s", reply.FinalAnswer)
	t.Logf("Deep latent evidence: %s", reply.EvidenceNote)
}

func TestRunLatentModeMultiTurnSkyIteration(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("LATENT_PANEL_DECAY", 0.96)
	viper.Set("LATENT_CONTEXT_VECTOR_LIMIT", 16)

	store := latent.NewPanelStore(12)
	panel := store.GetOrCreate("session-sky-iterative", 64, 64)

	service := &latentReasonerService{
		panelStore: store,
		embedFunc: func(text string) ([]float32, error) {
			return latent.SimpleTextEmbedding(text, panel.VectorDim), nil
		},
	}
	runner := &stubModelRunner{
		vectorDim:    panel.VectorDim,
		text:         "Antwortkern: Rayleigh-Streuung verteilt kurzwelliges Licht, mehrfach gestreute Photonen verlieren kohärente Richtung und erzeugen den tiefblauen Eindruck am Firmament.",
		conf:         0.84,
		refineCopies: 6,
		noise:        0.03,
	}
	runner.requests = map[string][]string{
		strings.ToLower("welche physikalischen prozesse verstärken den blauen himmel nach hunderten iterationen?"): {
			"Polarisation",
			"Spektrale Erweiterung",
		},
	}
	service.modelRunner = runner

	baseContexts := []string{
		"Lord Rayleigh zeigte 1871, dass das Streuvermoegen kleiner Partikel proportional zu 1 über lambda hoch vier ist.",
		"Messungen der Stratosphäre belegen, dass Moleküle wie N2 und O2 das Sonnenlicht bevorzugt in den blauen Bereich umlenken.",
		"Die optische Dicke der Atmosphäre bestimmt, wie oft Photonen gestreut werden, bevor sie Beobachtern im sichtbaren Spektrum erscheinen.",
		"Moderne LIDAR-Daten quantifizieren den Beitrag von Aerosolen zur Abschwächung, ohne die dominante Rayleigh-Komponente zu verdrängen.",
	}

	profile := latentModeProfile{
		name:          "coconut",
		summarySize:   16,
		planLimit:     48,
		fallbackSteps: 160,
		computeLayers: 160,
	}

	reply, err := service.runLatentMode(
		context.Background(),
		"Warum ist der Himmel tagsüber tiefblau?",
		baseContexts,
		panel,
		profile,
		0,
		[]string{"Rayleigh-Streuung", "Atmosphäre"},
		0.9,
		false,
	)
	if err != nil {
		t.Fatalf("runLatentMode returned error: %v", err)
	}
	if !strings.Contains(reply.FinalAnswer, "Antwort") {
		t.Fatalf("expected condensed answer wording: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.FinalAnswer, "Kontext-Highlights") {
		t.Fatalf("expected context highlights to remain visible: %q", reply.FinalAnswer)
	}
	if !strings.Contains(reply.EvidenceNote, "latent=") || strings.Contains(reply.EvidenceNote, "latent=0") {
		t.Fatalf("expected latent count in evidence note: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.EvidenceNote, "ticks=") {
		t.Fatalf("expected evidence note to include tick count: %q", reply.EvidenceNote)
	}
	if !strings.Contains(reply.FinalAnswer, "Simulierte Ticks") {
		t.Fatalf("expected condensed answer to expose tick summary: %q", reply.FinalAnswer)
	}

	service.persistTurnArtifacts("session-sky-iterative", panel, 0, baseContexts, false, 0.9, reply)

	extendedContexts := append(baseContexts,
		"Eine Monte-Carlo-Simulation mit 240 Iterationen zeigt, dass nach 180 Ticks die spektrale Verteilung stabil konvergiert.",
		"Langzeitbeobachtungen der ISS bestätigen, dass polarisierte Streuung den Blauton bei niedrigem Sonnenstand intensiviert.",
	)

	profileFollow := latentModeProfile{
		name:          "coconut",
		summarySize:   20,
		planLimit:     56,
		fallbackSteps: 220,
		computeLayers: 220,
	}

	replyFollow, err := service.runLatentMode(
		context.Background(),
		"Welche physikalischen Prozesse verstärken den blauen Himmel nach hunderten Iterationen?",
		extendedContexts,
		panel,
		profileFollow,
		180,
		[]string{"Mehrfachstreuung", "Spektrale Verteilung"},
		0.94,
		false,
	)
	if err != nil {
		t.Fatalf("runLatentMode follow-up returned error: %v", err)
	}
	if !strings.Contains(replyFollow.FinalAnswer, "Antwort") {
		t.Fatalf("expected follow-up answer to contain decoder response: %q", replyFollow.FinalAnswer)
	}
	if !strings.Contains(replyFollow.FinalAnswer, "Kontext-Highlights") {
		t.Fatalf("expected follow-up to retain context highlights")
	}
	if !strings.Contains(replyFollow.EvidenceNote, "latent=") || strings.Contains(replyFollow.EvidenceNote, "latent=0") {
		t.Fatalf("expected follow-up latent count in evidence: %q", replyFollow.EvidenceNote)
	}
	if !strings.Contains(replyFollow.EvidenceNote, "ctx=") || strings.Contains(replyFollow.EvidenceNote, "ctx=0") {
		t.Fatalf("expected evidence to reflect contexts: %q", replyFollow.EvidenceNote)
	}
	if !strings.Contains(replyFollow.EvidenceNote, "ticks=") {
		t.Fatalf("expected follow-up evidence to include tick count: %q", replyFollow.EvidenceNote)
	}
	if !strings.Contains(replyFollow.EvidenceNote, "topic_ctx=Polarisation|Spektrale Erweiterung") {
		t.Fatalf("expected follow-up evidence to list requested topics: %q", replyFollow.EvidenceNote)
	}
	if replyFollow.Confidence+0.001 < reply.Confidence {
		t.Fatalf("expected follow-up confidence %.2f to stay at least on par with initial %.2f", replyFollow.Confidence, reply.Confidence)
	}
	if !strings.Contains(strings.ToLower(replyFollow.FinalAnswer), "rayleigh") {
		t.Fatalf("expected follow-up answer to emphasise Rayleigh scattering: %q", replyFollow.FinalAnswer)
	}
	if !strings.Contains(replyFollow.FinalAnswer, "Polarisation der Luftmoleküle") {
		t.Fatalf("expected follow-up answer to include fetched polarisation context: %q", replyFollow.FinalAnswer)
	}
	if !strings.Contains(replyFollow.FinalAnswer, "Spektrale Erweiterung") {
		t.Fatalf("expected follow-up answer to include fetched spectral context: %q", replyFollow.FinalAnswer)
	}
	if !strings.Contains(replyFollow.FinalAnswer, "Simulierte Ticks") {
		t.Fatalf("expected follow-up answer to surface tick summary line")
	}

	traceQualityInitial := assessTraceQuality(reply.Trace)
	traceQualityFollow := assessTraceQuality(replyFollow.Trace)
	if traceQualityFollow+0.01 < traceQualityInitial {
		t.Fatalf("expected improved or equal trace quality (follow %.2f, initial %.2f)", traceQualityFollow, traceQualityInitial)
	}

	t.Logf("Sky iteration answer (turn 1):\n%s", reply.FinalAnswer)
	t.Logf("Sky iteration evidence (turn 1): %s", reply.EvidenceNote)
	t.Logf("Sky iteration answer (turn 2):\n%s", replyFollow.FinalAnswer)
	t.Logf("Sky iteration evidence (turn 2): %s", replyFollow.EvidenceNote)
}

type stubModelRunner struct {
	vectorDim    int
	text         string
	conf         float32
	refineCopies int
	noise        float32
	requests     map[string][]string
	lastContexts []string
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
	q := strings.TrimSpace(question)
	if q == "" {
		return s.buildAnswer(""), s.conf, nil
	}
	answer := s.buildAnswer(q)
	if len(s.requests) > 0 {
		if topics, ok := s.requests[strings.ToLower(q)]; ok {
			for _, topic := range topics {
				answer += fmt.Sprintf(" <<REQUEST_CONTEXT:%s>>", topic)
			}
		}
	}
	return answer, s.conf, nil
}

func (s *stubModelRunner) buildAnswer(question string) string {
	var builder strings.Builder
	base := strings.TrimSpace(s.text)
	if base != "" {
		builder.WriteString(base)
	}
	if question != "" {
		builder.WriteString(fmt.Sprintf("\n\nVertiefung zu \"%s\": ", question))
		builder.WriteString("Die Streuung kleiner Moleküle verteilt das Licht spektral, während wiederholte Iterationen die beobachtete Farbintensität stabilisieren.")
	}
	if len(s.lastContexts) > 0 {
		summary := summarizeContextsForAnswer(s.lastContexts)
		if summary != "" {
			builder.WriteString("\n\nKontext-Synopse: ")
			builder.WriteString(summary)
		}
	}
	return builder.String()
}

func summarizeContextsForAnswer(contexts []string) string {
	maxItems := 2
	parts := make([]string, 0, maxItems)
	for _, ctx := range contexts {
		clean := strings.TrimSpace(ctx)
		if clean == "" {
			continue
		}
		parts = append(parts, clean)
		if len(parts) >= maxItems {
			break
		}
	}
	return strings.Join(parts, " | ")
}

func (s *stubModelRunner) Close() error { return nil }
