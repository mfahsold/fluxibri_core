package warpstore

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSearchHintsIsZero(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Zero Hints")
	var hints SearchHints
	testutil.AssertTrue(t, hints.IsZero(), "expected zero hints initially")
	logger.SectionEnd("Test Zero Hints")

	logger.SectionStart("Test Non-Zero with Probe Scale")
	hints.ProbeScale = 1.1
	testutil.AssertFalse(t, hints.IsZero(), "expected non-zero when probe scale set")
	logger.SectionEnd("Test Non-Zero with Probe Scale")

	logger.SectionStart("Test Non-Zero with Candidate Multiplier")
	hints = SearchHints{CandidateMultiplier: 1.2}
	testutil.AssertFalse(t, hints.IsZero(), "expected non-zero when candidate multiplier set")
	logger.Success("All SearchHints IsZero tests passed")
	logger.SectionEnd("Test Non-Zero with Candidate Multiplier")
}
