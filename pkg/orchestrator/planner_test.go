package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
)

type plannerStubPreprocessor struct {
	plan PromptPlan
}

func (s plannerStubPreprocessor) Enabled() bool { return true }

func (s plannerStubPreprocessor) Plan(prompt, role string) PromptPlan {
	return s.plan
}

type plannerStubRetriever struct {
	docs []*pb.Document
	err  error
}

func (s plannerStubRetriever) Retrieve(ctx context.Context, in *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{Results: s.docs}, s.err
}

var _ pb.RetrieverClient = plannerStubRetriever{}

func TestPlannerDraftWithoutPreview(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	t.Setenv("PLANNER_PREVIEW_TOPK", "0")
	logger.Step("Creating planner with preview disabled (TOPK=0)")

	pre := plannerStubPreprocessor{plan: PromptPlan{
		SubTasks:       []string{"Clarify scope"},
		RetrievalHints: []string{"fluxibri"},
	}}
	logger.Metric("subtasks_count", 1, "count")
	logger.Metric("initial_hints_count", 1, "count")

	planner := newPlanner(pre, plannerStubRetriever{}, nil, 50*time.Millisecond)
	testutil.AssertNotNil(t, planner, "Planner should be created")
	logger.Success("Planner initialized")

	logger.Step("Drafting plan for 'Investigate Fluxibri' with science role")
	plan, trace := planner.Draft(context.Background(), "Investigate Fluxibri", "science")

	logger.SectionStart("Validate Plan Fields")
	testutil.AssertEqual(t, plan.CanonicalQuestion, "Investigate Fluxibri", "Canonical question should match input")
	logger.Metric("canonical_question", plan.CanonicalQuestion, "text")

	testutil.AssertEqual(t, len(plan.RetrievalHints), 1, "Expected existing hint to be preserved, got %v", plan.RetrievalHints)
	logger.Metric("retrieval_hints_count", len(plan.RetrievalHints), "count")

	testutil.AssertEqual(t, trace.Steps, 1, "Expected 1 step recorded")
	testutil.AssertEqual(t, trace.AddedHints, 0, "Expected no additional hints with preview disabled")
	logger.Metric("trace_steps", trace.Steps, "count")
	logger.Metric("trace_added_hints", trace.AddedHints, "count")

	testutil.AssertTrue(t, plan.Coverage > 0, "Expected coverage > 0, got %.2f", plan.Coverage)
	logger.Metric("coverage", plan.Coverage, "percentage")

	testutil.AssertTrue(t, plan.Escalate, "Expected plan to request escalation when coverage low")
	testutil.AssertTrue(t, plan.StopReason != "", "Expected stop reason to be set for low coverage")
	logger.Metric("escalate", plan.Escalate, "bool")
	logger.Metric("stop_reason", plan.StopReason, "text")

	logger.Success("Plan validated: coverage=%.2f, escalate=%v, stop_reason=%q",
		plan.Coverage, plan.Escalate, plan.StopReason)
	logger.SectionEnd("Validate Plan Fields")
}

func TestPlannerDraftWithPreview(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	t.Setenv("PLANNER_PREVIEW_TOPK", "2")
	logger.Step("Creating planner with preview enabled (TOPK=2)")

	pre := plannerStubPreprocessor{plan: PromptPlan{
		CanonicalQuestion: "How to trim energy usage?",
		SubTasks:          []string{"List constraints"},
		RetrievalHints:    []string{"energy"},
	}}
	logger.Metric("initial_hints", pre.plan.RetrievalHints, "array")

	ret := plannerStubRetriever{docs: []*pb.Document{
		{DocId: "doc-1", Metadata: "Fluxibri energy budget"},
		{DocId: "doc-2", Content: "Detailed solar telemetry"},
	}}
	logger.Metric("preview_docs_count", 2, "count")

	planner := newPlanner(pre, ret, nil, 100*time.Millisecond)
	logger.Success("Planner initialized with preview retriever")

	logger.Step("Drafting plan with preview hints appended")
	plan, trace := planner.Draft(context.Background(), "How to trim energy usage?", "science")

	logger.SectionStart("Validate Preview Integration")
	testutil.AssertTrue(t, len(plan.RetrievalHints) >= 2,
		"Expected preview hints to be appended, got %v", plan.RetrievalHints)
	logger.Metric("final_hints_count", len(plan.RetrievalHints), "count")

	testutil.AssertEqual(t, len(trace.PreviewSources), 2,
		"Expected 2 preview sources, got %v", trace.PreviewSources)
	logger.Metric("preview_sources_count", len(trace.PreviewSources), "count")

	testutil.AssertTrue(t, trace.AddedHints > 0,
		"Expected additional hints from preview, trace=%+v", trace)
	logger.Metric("added_hints_count", trace.AddedHints, "count")

	testutil.AssertFalse(t, plan.Escalate,
		"Did not expect escalation for adequate coverage")
	logger.Metric("escalate", plan.Escalate, "bool")

	logger.Success("Preview integration validated: hints=%v, sources=%d, added=%d",
		plan.RetrievalHints, len(trace.PreviewSources), trace.AddedHints)
	logger.SectionEnd("Validate Preview Integration")
}

func TestPlannerGuardrailBlocksHint(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	t.Setenv("PLANNER_PREVIEW_TOPK", "2")
	t.Setenv("TOOL_DENYLIST", "blocked.example")
	logger.Step("Creating planner with guardrail policy (denylist: blocked.example)")

	guards := newGuardrailPolicyFromEnv()
	testutil.AssertNotNil(t, guards, "Expected guardrail policy")
	logger.Success("Guardrail policy loaded")

	pre := plannerStubPreprocessor{plan: PromptPlan{
		SubTasks:       []string{"Check domains"},
		RetrievalHints: []string{"initial"},
	}}
	logger.Metric("initial_hints", pre.plan.RetrievalHints, "array")

	ret := plannerStubRetriever{docs: []*pb.Document{
		{DocId: "https://blocked.example/path", Metadata: "Blocked Site"},
		{DocId: "https://allowed.example/news", Metadata: "Allowed Site"},
	}}
	logger.Metric("preview_docs", []string{"blocked.example (BLOCKED)", "allowed.example (OK)"}, "sources")

	planner := newPlanner(pre, ret, guards, 100*time.Millisecond)
	logger.Success("Planner initialized with guardrails")

	logger.Step("Drafting plan with blocked source in preview")
	plan, trace := planner.Draft(context.Background(), "Need sources", "research")

	logger.SectionStart("Validate Guardrail Enforcement")
	testutil.AssertTrue(t, trace.GuardrailHits > 0,
		"Expected guardrail hits recorded, got %d", trace.GuardrailHits)
	logger.Metric("guardrail_hits", trace.GuardrailHits, "count")

	testutil.AssertTrue(t, plan.Escalate,
		"Expected escalation due to guardrail hit")
	logger.Metric("escalate", plan.Escalate, "bool")

	logger.Step("Verifying blocked hint is filtered out")
	for _, hint := range plan.RetrievalHints {
		testutil.AssertFalse(t, strings.Contains(strings.ToLower(hint), "blocked"),
			"Blocked hint should not appear in final hints: %v", plan.RetrievalHints)
	}
	logger.Success("Blocked hints successfully filtered")

	testutil.AssertTrue(t, strings.Contains(plan.StopReason, "guardrail"),
		"Expected guardrail stop reason, got %q", plan.StopReason)
	logger.Metric("stop_reason", plan.StopReason, "text")

	logger.Success("Guardrail enforcement validated: hits=%d, escalate=%v, reason=%q",
		trace.GuardrailHits, plan.Escalate, plan.StopReason)
	logger.SectionEnd("Validate Guardrail Enforcement")
}
