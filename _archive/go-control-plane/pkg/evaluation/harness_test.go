package evaluation

import (
	"math"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEvaluateComputesMetrics(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	base := filepath.Dir(filepath.Dir(filepath.Dir(file))) // repository root
	fixture := filepath.Join(base, "tests", "fixtures", "evaluation", "sample_session.json")

	session, err := LoadSession(fixture)
	if err != nil {
		t.Fatalf("load session: %v", err)
	}

	metrics := Evaluate(session)
	assertClose(t, 1.0, metrics.FactCoverage, 0.001)
	assertClose(t, 2.0/3.0, metrics.CitationPrecision, 0.001)
	assertClose(t, 2.0/3.0, metrics.CitationRecall, 0.001)
	assertClose(t, 0.0, metrics.HallucinationRate, 0.001)
}

func TestEvaluateEmptySessionDefaults(t *testing.T) {
	metrics := Evaluate(Session{})
	if metrics.FactCoverage != 1 || metrics.CitationPrecision != 1 || metrics.CitationRecall != 1 {
		t.Fatalf("expected defaults to 1, got %+v", metrics)
	}
	if metrics.HallucinationRate != 0 {
		t.Fatalf("expected zero hallucination rate, got %f", metrics.HallucinationRate)
	}
}

func assertClose(t *testing.T, expect, got, eps float64) {
	t.Helper()
	if math.Abs(expect-got) > eps {
		t.Fatalf("expected %.3f got %.3f", expect, got)
	}
}
