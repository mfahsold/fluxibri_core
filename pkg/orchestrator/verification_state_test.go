package orchestrator

import (
	"os"
	"strconv"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

func TestVerificationStateFallbackAndLowerTau(t *testing.T) {
	t.Setenv("WARP_MIN_RESULTS", "0")
	t.Setenv("WARP_REFINE_THRESHOLD", "0.12")
	t.Setenv("SELF_VERIFY_MIN_RESULTS", "2")
	v := newVerificationState()
	v.observeRetrieval(&pb.EnergyHint{Refinement: 1, Detail: "tau=0.12"})

	v.record(0)
	if got := os.Getenv("WARP_FALLBACK_REDIS"); got != "1" {
		t.Fatalf("expected fallback enabled, got %s", got)
	}

	v.record(0)
	tauStr := os.Getenv("WARP_REFINE_THRESHOLD")
	if tauStr == "" {
		t.Fatalf("expected tau override set")
	}
	tau, err := strconv.ParseFloat(tauStr, 64)
	if err != nil {
		t.Fatalf("parse tau: %v", err)
	}
	if tau >= 0.12 {
		t.Fatalf("expected tau decreased below baseline, got %.4f", tau)
	}
}

func TestVerificationStateRecoverTau(t *testing.T) {
	t.Setenv("WARP_MIN_RESULTS", "0")
	t.Setenv("WARP_REFINE_THRESHOLD", "0.12")
	t.Setenv("SELF_VERIFY_MIN_RESULTS", "2")
	t.Setenv("WARP_ADAPT_LOW_STREAK", "1")
	t.Setenv("WARP_ADAPT_HIGH_STREAK", "2")

	v := newVerificationState()
	v.observeRetrieval(&pb.EnergyHint{Refinement: 1, Detail: "tau=0.12"})

	v.record(0)
	v.record(0)

	lowered := os.Getenv("WARP_REFINE_THRESHOLD")
	if lowered == "" {
		t.Fatalf("expected tau lowered")
	}

	v.record(4)
	v.record(4)
	v.record(4)
	v.record(4)

	recovered := os.Getenv("WARP_REFINE_THRESHOLD")
	if recovered == "" {
		t.Fatalf("expected tau present after recovery")
	}
	tau, err := strconv.ParseFloat(recovered, 64)
	if err != nil {
		t.Fatalf("parse tau: %v", err)
	}
	if tau < 0.12-1e-4 {
		t.Fatalf("expected tau to recover toward baseline, got %.4f", tau)
	}
	if got := os.Getenv("WARP_FALLBACK_REDIS"); got != "0" {
		t.Fatalf("expected fallback disabled, got %s", got)
	}
}
