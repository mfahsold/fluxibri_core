package orchestrator

import (
	"testing"

	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
)

func TestBuildCascadeHintsHighConfidence(t *testing.T) {
	reply := &latentpb.LatentReply{Confidence: 0.9}
	hints := buildCascadeHints(reply, ComplexityMedium)
	if hints == nil {
		t.Fatal("expected hints for high confidence")
	}
	if hints.ConfidenceDelta >= 0 {
		t.Errorf("expected negative delta, got %v", hints.ConfidenceDelta)
	}
	if hints.ConfidenceFloor < 0.6 {
		t.Errorf("expected floor set for high confidence, got %v", hints.ConfidenceFloor)
	}
	if hints.InitialTier != "" {
		t.Errorf("expected no tier override, got %s", hints.InitialTier)
	}
}

func TestBuildCascadeHintsLowConfidence(t *testing.T) {
	reply := &latentpb.LatentReply{Confidence: 0.35}
	hints := buildCascadeHints(reply, ComplexityMedium)
	if hints == nil {
		t.Fatal("expected hints for low confidence")
	}
	if hints.ConfidenceDelta <= 0 {
		t.Errorf("expected positive delta, got %v", hints.ConfidenceDelta)
	}
	if hints.ConfidenceCeiling <= 0.9 {
		t.Errorf("expected ceiling near 0.98, got %v", hints.ConfidenceCeiling)
	}
	if hints.InitialTier != "small" {
		t.Errorf("expected small tier override, got %s", hints.InitialTier)
	}
}

func TestBuildCascadeHintsComplexEscalation(t *testing.T) {
	reply := &latentpb.LatentReply{Confidence: 0.2}
	hints := buildCascadeHints(reply, ComplexityComplex)
	if hints == nil {
		t.Fatal("expected hints for low confidence")
	}
	if hints.InitialTier != "big" {
		t.Errorf("expected big tier override, got %s", hints.InitialTier)
	}
}
