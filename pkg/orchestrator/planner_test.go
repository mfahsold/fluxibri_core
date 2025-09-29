package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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
	t.Setenv("PLANNER_PREVIEW_TOPK", "0")
	pre := plannerStubPreprocessor{plan: PromptPlan{
		SubTasks:       []string{"Clarify scope"},
		RetrievalHints: []string{"fluxibri"},
	}}
	planner := newPlanner(pre, plannerStubRetriever{}, nil, 50*time.Millisecond)
	if planner == nil {
		t.Fatal("expected planner to be created")
	}
	plan, trace := planner.Draft(context.Background(), "Investigate Fluxibri", "science")
	if got := plan.CanonicalQuestion; got != "Investigate Fluxibri" {
		t.Fatalf("canonical question mismatch: got %q", got)
	}
	if len(plan.RetrievalHints) != 1 {
		t.Fatalf("expected existing hint to be preserved, got %v", plan.RetrievalHints)
	}
	if trace.Steps != 1 {
		t.Fatalf("expected 1 step recorded, got %d", trace.Steps)
	}
	if trace.AddedHints != 0 {
		t.Fatalf("expected no additional hints, got %d", trace.AddedHints)
	}
	if plan.Coverage <= 0 {
		t.Fatalf("expected coverage > 0, got %.2f", plan.Coverage)
	}
	if !plan.Escalate {
		t.Fatalf("expected plan to request escalation when coverage low")
	}
	if plan.StopReason == "" {
		t.Fatalf("expected stop reason to be set for low coverage")
	}
}

func TestPlannerDraftWithPreview(t *testing.T) {
	t.Setenv("PLANNER_PREVIEW_TOPK", "2")
	pre := plannerStubPreprocessor{plan: PromptPlan{
		CanonicalQuestion: "How to trim energy usage?",
		SubTasks:          []string{"List constraints"},
		RetrievalHints:    []string{"energy"},
	}}
	ret := plannerStubRetriever{docs: []*pb.Document{
		{DocId: "doc-1", Metadata: "Fluxibri energy budget"},
		{DocId: "doc-2", Content: "Detailed solar telemetry"},
	}}
	planner := newPlanner(pre, ret, nil, 100*time.Millisecond)
	plan, trace := planner.Draft(context.Background(), "How to trim energy usage?", "science")
	if len(plan.RetrievalHints) < 2 {
		t.Fatalf("expected preview hints to be appended, got %v", plan.RetrievalHints)
	}
	if len(trace.PreviewSources) != 2 {
		t.Fatalf("expected 2 preview sources, got %v", trace.PreviewSources)
	}
	if trace.AddedHints == 0 {
		t.Fatalf("expected additional hints from preview, trace=%+v", trace)
	}
	if plan.Escalate {
		t.Fatalf("did not expect escalation for adequate coverage")
	}
}

func TestPlannerGuardrailBlocksHint(t *testing.T) {
	t.Setenv("PLANNER_PREVIEW_TOPK", "2")
	t.Setenv("TOOL_DENYLIST", "blocked.example")
	guards := newGuardrailPolicyFromEnv()
	if guards == nil {
		t.Fatal("expected guardrail policy")
	}
	pre := plannerStubPreprocessor{plan: PromptPlan{
		SubTasks:       []string{"Check domains"},
		RetrievalHints: []string{"initial"},
	}}
	ret := plannerStubRetriever{docs: []*pb.Document{
		{DocId: "https://blocked.example/path", Metadata: "Blocked Site"},
		{DocId: "https://allowed.example/news", Metadata: "Allowed Site"},
	}}
	planner := newPlanner(pre, ret, guards, 100*time.Millisecond)
	plan, trace := planner.Draft(context.Background(), "Need sources", "research")
	if trace.GuardrailHits == 0 {
		t.Fatalf("expected guardrail hits recorded")
	}
	if !plan.Escalate {
		t.Fatalf("expected escalation due to guardrail hit")
	}
	for _, hint := range plan.RetrievalHints {
		if strings.Contains(strings.ToLower(hint), "blocked") {
			t.Fatalf("blocked hint should not appear: %v", plan.RetrievalHints)
		}
	}
	if !strings.Contains(plan.StopReason, "guardrail") {
		t.Fatalf("expected guardrail stop reason, got %q", plan.StopReason)
	}
}
