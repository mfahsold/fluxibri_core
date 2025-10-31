package orchestrator

import (
	"testing"

	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestBuildCascadeHintsHighConfidence(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing cascade hints for high confidence (0.9)")
	reply := &latentpb.LatentReply{Confidence: 0.9}
	logger.Metric("input_confidence", 0.9, "probability")
	logger.Metric("complexity", ComplexityMedium.String(), "tier")

	hints := buildCascadeHints(reply, ComplexityMedium)
	testutil.AssertNotNil(t, hints, "Expected hints for high confidence")

	logger.Step("Validating confidence delta (should be negative)")
	testutil.AssertTrue(t, hints.ConfidenceDelta < 0, "Expected negative delta for high confidence, got %v", hints.ConfidenceDelta)
	logger.Metric("confidence_delta", hints.ConfidenceDelta, "adjustment")

	logger.Step("Validating confidence floor")
	testutil.AssertTrue(t, hints.ConfidenceFloor >= 0.6, "Expected floor set for high confidence, got %v", hints.ConfidenceFloor)
	logger.Metric("confidence_floor", hints.ConfidenceFloor, "threshold")

	logger.Step("Validating tier override (should be empty for high confidence)")
	testutil.AssertEqual(t, hints.InitialTier, "", "Expected no tier override for high confidence, got %s", hints.InitialTier)

	logger.Success("High confidence hints validated: delta=%.3f, floor=%.2f, tier=%q",
		hints.ConfidenceDelta, hints.ConfidenceFloor, hints.InitialTier)
}

func TestBuildCascadeHintsLowConfidence(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing cascade hints for low confidence (0.35)")
	reply := &latentpb.LatentReply{Confidence: 0.35}
	logger.Metric("input_confidence", 0.35, "probability")
	logger.Metric("complexity", ComplexityMedium.String(), "tier")

	hints := buildCascadeHints(reply, ComplexityMedium)
	testutil.AssertNotNil(t, hints, "Expected hints for low confidence")

	logger.Step("Validating confidence delta (should be positive)")
	testutil.AssertTrue(t, hints.ConfidenceDelta > 0, "Expected positive delta for low confidence, got %v", hints.ConfidenceDelta)
	logger.Metric("confidence_delta", hints.ConfidenceDelta, "adjustment")

	logger.Step("Validating confidence ceiling")
	testutil.AssertTrue(t, hints.ConfidenceCeiling > 0.9, "Expected ceiling near 0.98 for low confidence, got %v", hints.ConfidenceCeiling)
	logger.Metric("confidence_ceiling", hints.ConfidenceCeiling, "threshold")

	logger.Step("Validating tier override (should escalate to 'small')")
	testutil.AssertEqual(t, hints.InitialTier, "small", "Expected small tier override for low confidence, got %s", hints.InitialTier)

	logger.Success("Low confidence hints validated: delta=%.3f, ceiling=%.2f, tier=%q",
		hints.ConfidenceDelta, hints.ConfidenceCeiling, hints.InitialTier)
}

func TestBuildCascadeHintsComplexEscalation(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing cascade hints for complex query with very low confidence (0.2)")
	reply := &latentpb.LatentReply{Confidence: 0.2}
	logger.Metric("input_confidence", 0.2, "probability")
	logger.Metric("complexity", ComplexityComplex.String(), "tier")

	hints := buildCascadeHints(reply, ComplexityComplex)
	testutil.AssertNotNil(t, hints, "Expected hints for low confidence")

	logger.Step("Validating tier escalation to 'big' for complex query")
	testutil.AssertEqual(t, hints.InitialTier, "big", "Expected big tier override for complex low-confidence query, got %s", hints.InitialTier)
	logger.Metric("escalated_tier", hints.InitialTier, "routing")

	logger.Success("Complex escalation validated: tier=%q", hints.InitialTier)
}
