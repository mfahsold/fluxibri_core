package orchestrator

import "testing"

func TestComputeWarpProbeScaleSimple(t *testing.T) {
	scale := computeWarpProbeScale("What is Fluxibri?", 5, ComplexitySimple)
	if scale < 0.84 || scale > 0.86 {
		t.Fatalf("expected ~0.85, got %v", scale)
	}
}

func TestComputeWarpProbeScaleComplexKeyword(t *testing.T) {
	scale := computeWarpProbeScale("Explain the deployment plan for GPU clusters", 12, ComplexityComplex)
	if scale < 1.37 || scale > 1.39 {
		t.Fatalf("expected ~1.38, got %v", scale)
	}
}

func TestComputeWarpCandidateMultiplierBounds(t *testing.T) {
	mult := computeWarpCandidateMultiplier("Summarize", 4, ComplexitySimple)
	if mult > 0.9 {
		t.Fatalf("expected multiplier <=0.9 for simple queries, got %v", mult)
	}
	mult = computeWarpCandidateMultiplier("Provide an algorithm with steps 1,2,3", 12, ComplexityComplex)
	if mult < 1.2 {
		t.Fatalf("expected multiplier boosted for complex queries, got %v", mult)
	}
}
