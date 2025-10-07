package orchestrator

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestComputeWarpProbeScaleSimple(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Computing Warp probe scale for simple query")
	query := "What is Fluxibri?"
	contextCount := 5
	complexity := ComplexitySimple

	testutil.TableRow(t, "Test Parameters", map[string]interface{}{
		"query":        query,
		"contextCount": contextCount,
		"complexity":   complexity.String(),
	})

	scale := computeWarpProbeScale(query, contextCount, complexity)
	logger.Metric("probe_scale", scale, "multiplier")

	testutil.AssertTrue(t, scale >= 0.84 && scale <= 0.86, "Expected scale ~0.85 for simple query, got %v", scale)
	logger.Success("Simple query probe scale: %.3f (within 0.84-0.86 range)", scale)
}

func TestComputeWarpProbeScaleComplexKeyword(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Computing Warp probe scale for complex query with keywords")
	query := "Explain the deployment plan for GPU clusters"
	contextCount := 12
	complexity := ComplexityComplex

	testutil.TableRow(t, "Test Parameters", map[string]interface{}{
		"query":        query,
		"contextCount": contextCount,
		"complexity":   complexity.String(),
		"keywords":     "deployment, plan, GPU",
	})

	scale := computeWarpProbeScale(query, contextCount, complexity)
	logger.Metric("probe_scale", scale, "multiplier")

	testutil.AssertTrue(t, scale >= 1.37 && scale <= 1.39, "Expected scale ~1.38 for complex query, got %v", scale)
	logger.Success("Complex query probe scale: %.3f (within 1.37-1.39 range)", scale)
}

func TestComputeWarpCandidateMultiplierBounds(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Test 1: Simple Query Multiplier")
	logger.Step("Computing multiplier for simple 'Summarize' query")
	mult := computeWarpCandidateMultiplier("Summarize", 4, ComplexitySimple)
	logger.Metric("candidate_multiplier", mult, "factor")

	testutil.AssertTrue(t, mult <= 0.9, "Expected multiplier <=0.9 for simple queries, got %v", mult)
	logger.Success("Simple query multiplier: %.3f (≤0.9)", mult)
	logger.SectionEnd("Test 1: Simple Query Multiplier")

	logger.SectionStart("Test 2: Complex Query Multiplier Boost")
	logger.Step("Computing multiplier for complex algorithm query")
	mult = computeWarpCandidateMultiplier("Provide an algorithm with steps 1,2,3", 12, ComplexityComplex)
	logger.Metric("candidate_multiplier_complex", mult, "factor")

	testutil.AssertTrue(t, mult >= 1.2, "Expected multiplier boosted (>=1.2) for complex queries, got %v", mult)
	logger.Success("Complex query multiplier: %.3f (≥1.2)", mult)
	logger.SectionEnd("Test 2: Complex Query Multiplier Boost")
}
