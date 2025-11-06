//go:build deprecated_llmd_api

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// plannerPreviewLimit bounds how many snippets we pull from the retriever to
// seed retrieval hints. Hard capped to avoid long prompts and large metrics
// cardinality.
const plannerPreviewLimit = 6

// PlannerDraft encapsulates the results of an individual planning pass. It is
// used for instrumentation and debug logging.
type PlannerDraft struct {
	Role           string
	Steps          int
	Hints          int
	AddedHints     int
	PreviewSources []string
	Duration       time.Duration
	Errored        bool
	Coverage       float64
	Confidence     float64
	GuardrailHits  int
	Escalate       bool
}

// Planner produces PromptPlan structures by combining the keyword preprocessor
// with lightweight retrieval previews. The first iteration keeps the logic
// intentionally simple while establishing observability hooks.
type Planner struct {
	preprocessor      PromptPreprocessor
	retriever         pb.RetrieverClient
	guardrails        *GuardrailPolicy
	timeout           time.Duration
	maxHints          int
	maxPreview        int
	targetHints       int
	coverageStop      float64
	confidenceStop    float64
	escalateThreshold float64
}

func newPlanner(pre PromptPreprocessor, r pb.RetrieverClient, guards *GuardrailPolicy, timeout time.Duration) *Planner {
	if pre == nil || !pre.Enabled() {
		return nil
	}
	maxHints := 6
	if kp, ok := pre.(*keywordPreprocessor); ok && kp != nil {
		maxHints = clamp(kp.maxHints, 0, 8)
	}
	preview := clamp(parseEnvIntLocal("PLANNER_PREVIEW_TOPK", 3), 0, plannerPreviewLimit)
	targetHints := clamp(parseEnvIntLocal("PLANNER_HINT_TARGET", maxHints), 1, 16)
	coverageStop := clampFloat64(parseEnvFloatLocal("PLANNER_COVERAGE_STOP", 0.75))
	confidenceStop := clampFloat64(parseEnvFloatLocal("PLANNER_CONFIDENCE_THRESHOLD", 0.65))
	escalateThreshold := clampFloat64(parseEnvFloatLocal("PLANNER_ESCALATE_THRESHOLD", 0.25))
	pl := &Planner{
		preprocessor:      pre,
		retriever:         r,
		guardrails:        guards,
		timeout:           timeout,
		maxHints:          maxHints,
		maxPreview:        preview,
		targetHints:       targetHints,
		coverageStop:      coverageStop,
		confidenceStop:    confidenceStop,
		escalateThreshold: escalateThreshold,
	}
	if preview == 0 {
		pl.retriever = nil
	}
	return pl
}

func (p *Planner) Enabled() bool {
	return p != nil && p.preprocessor != nil && p.preprocessor.Enabled()
}

// Draft prepares a PromptPlan and records instrumentation data. The returned
// PromptPlan is safe to mutate by callers.
func (p *Planner) Draft(ctx context.Context, prompt, role string) (PromptPlan, PlannerDraft) {
	trimmed := strings.TrimSpace(prompt)
	plan := PromptPlan{CanonicalQuestion: trimmed}
	trace := PlannerDraft{Role: plannerRoleKey(role)}
	if !p.Enabled() {
		return plan, trace
	}
	start := time.Now()
	base := p.preprocessor.Plan(trimmed, role)
	plan = base
	trace.Steps = len(plan.SubTasks)
	initialHints := len(plan.RetrievalHints)
	plan.CanonicalQuestion = strings.TrimSpace(plan.CanonicalQuestion)
	if plan.CanonicalQuestion == "" {
		plan.CanonicalQuestion = trimmed
	}
	if p.retriever != nil && p.maxPreview > 0 && plan.CanonicalQuestion != "" {
		plan = p.enrichWithPreviews(ctx, plan, &trace)
	}
	if p.maxHints >= 0 && len(plan.RetrievalHints) > p.maxHints {
		plan.RetrievalHints = plan.RetrievalHints[:p.maxHints]
	}
	trace.AddedHints = len(plan.RetrievalHints) - initialHints
	trace.Hints = len(plan.RetrievalHints)
	trace.Duration = time.Since(start)
	plan.Coverage = p.estimateCoverage(len(plan.RetrievalHints))
	plan.Confidence = p.estimateConfidence(plan, trace)
	trace.Coverage = plan.Coverage
	trace.Confidence = plan.Confidence
	if plan.StopReason == "" {
		if plan.Coverage >= p.coverageStop {
			plan.StopReason = "coverage-target-met"
		}
	}
	if plan.StopReason == "" {
		if plan.Confidence >= p.confidenceStop {
			plan.StopReason = "confidence-threshold-met"
		}
	}
	if plan.Coverage < p.escalateThreshold || trace.Errored {
		plan.Escalate = true
		trace.Escalate = true
		if plan.StopReason == "" {
			if trace.Errored {
				plan.StopReason = "retriever-error"
			} else {
				plan.StopReason = "coverage-low"
			}
		}
	}
	p.observe(trace)
	return plan, trace
}

func (p *Planner) enrichWithPreviews(ctx context.Context, plan PromptPlan, trace *PlannerDraft) PromptPlan {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	resp, err := p.retriever.Retrieve(ctx, &pb.RetrievalRequest{
		QueryText: plan.CanonicalQuestion,
		TopK:      int32(p.maxPreview),
	})
	if err != nil {
		trace.Errored = true
		logging.Logger.Sugar().Debugw("planner retriever preview failed", "error", err)
		return plan
	}
	existing := make(map[string]struct{}, len(plan.RetrievalHints))
	for _, hint := range plan.RetrievalHints {
		key := strings.ToLower(strings.TrimSpace(hint))
		if key != "" {
			existing[key] = struct{}{}
		}
	}
	added := 0
	for _, doc := range resp.GetResults() {
		if added >= p.maxPreview {
			break
		}
		hint := summarizeDocHint(doc)
		if hint == "" {
			continue
		}
		if p.guardrails != nil {
			if ok, reason := p.guardrails.CheckDocument(doc); !ok {
				trace.GuardrailHits++
				p.guardrails.RecordViolation(reason)
				plan.Escalate = true
				trace.Escalate = true
				if plan.StopReason == "" {
					plan.StopReason = "guardrail-" + reason
				}
				if plan.CriticNotes == nil {
					plan.CriticNotes = make([]string, 0, 1)
				}
				if p.guardrails.NeedsEvaluation() {
					plan.CriticNotes = append(plan.CriticNotes, "Guardrail violation: "+reason)
				}
				continue
			}
		}
		key := strings.ToLower(hint)
		if _, seen := existing[key]; seen {
			continue
		}
		plan.RetrievalHints = append(plan.RetrievalHints, hint)
		existing[key] = struct{}{}
		if id := strings.TrimSpace(doc.GetDocId()); id != "" {
			trace.PreviewSources = append(trace.PreviewSources, id)
		} else {
			trace.PreviewSources = append(trace.PreviewSources, "snippet")
		}
		added++
	}
	return plan
}

func (p *Planner) observe(trace PlannerDraft) {
	role := trace.Role
	if role == "" {
		role = "unspecified"
	}
	metrics.PlannerSteps.WithLabelValues(role).Observe(float64(trace.Steps))
	metrics.PlannerHints.WithLabelValues(role).Observe(float64(trace.Hints))
	metrics.PlannerDuration.WithLabelValues(role).Observe(trace.Duration.Seconds())
	if len(trace.PreviewSources) > 0 {
		metrics.PlannerPreview.WithLabelValues(role).Observe(float64(len(trace.PreviewSources)))
	}
	if trace.Errored {
		metrics.PlannerErrors.WithLabelValues(role, "retriever").Inc()
	}
	if trace.Coverage > 0 {
		metrics.PlannerCoverage.WithLabelValues(role).Observe(trace.Coverage)
	}
	if trace.Confidence > 0 {
		metrics.PlannerConfidence.WithLabelValues(role).Observe(trace.Confidence)
	}
	if trace.GuardrailHits > 0 {
		metrics.PlannerGuardrailHits.WithLabelValues(role).Observe(float64(trace.GuardrailHits))
	}
	if trace.Escalate {
		metrics.PlannerEscalations.WithLabelValues(role).Inc()
	}
}

func plannerRoleKey(role string) string {
	role = strings.TrimSpace(strings.ToLower(role))
	if role == "" {
		return "chat"
	}
	return role
}

func (p *Planner) estimateCoverage(hints int) float64 {
	if p == nil || p.targetHints <= 0 {
		return clampFloat64(float64(hints))
	}
	return clampFloat64(float64(hints) / float64(p.targetHints))
}

func (p *Planner) estimateConfidence(plan PromptPlan, trace PlannerDraft) float64 {
	base := plan.Coverage
	if trace.Steps > 0 {
		base += 0.05
	}
	if trace.Hints >= p.targetHints {
		base += 0.1
	}
	if len(plan.SubTasks) > 1 {
		base += 0.05
	}
	if trace.Errored {
		base *= 0.5
	}
	return clampFloat64(base)
}

func summarizeDocHint(doc *pb.Document) string {
	if doc == nil {
		return ""
	}
	id := strings.TrimSpace(doc.GetDocId())
	meta := sanitizeText(strings.TrimSpace(doc.GetMetadata()))
	content := sanitizeText(strings.TrimSpace(doc.GetContent()))
	if len(content) > 96 {
		content = content[:96] + "…"
	}
	switch {
	case meta != "" && id != "":
		return fmt.Sprintf("Consult %s (%s)", meta, id)
	case meta != "":
		return fmt.Sprintf("Consult %s", meta)
	case id != "":
		return fmt.Sprintf("Review source %s", id)
	case content != "":
		return fmt.Sprintf("Check snippet: %s", content)
	default:
		return ""
	}
}
