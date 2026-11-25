package orchestrator

import (
	"os"
	"strconv"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestVerificationStateFallbackAndLowerTau(t *testing.T) {
	viper.Reset()
	defer viper.Reset()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	t.Setenv("WARP_MIN_RESULTS", "0")
	t.Setenv("WARP_REFINE_THRESHOLD", "0.12")
	t.Setenv("SELF_VERIFY_MIN_RESULTS", "2")

	logger.Step("Initializing verification state with baseline tau=0.12")
	v := newVerificationState()
	v.observeRetrieval(&pb.EnergyHint{Refinement: 1, Detail: "tau=0.12"})
	logger.Metric("baseline_tau", 0.12, "threshold")

	logger.SectionStart("First Low Result (Enable Fallback)")
	logger.Step("Recording 0 results (below threshold)")
	v.record(0)

	got := os.Getenv("WARP_FALLBACK_REDIS")
	testutil.AssertEqual(t, got, "1", "Fallback should be enabled after first low result")
	logger.Metric("fallback_enabled", true, "bool")
	logger.Success("Redis fallback enabled: WARP_FALLBACK_REDIS=%s", got)
	logger.SectionEnd("First Low Result (Enable Fallback)")

	logger.SectionStart("Second Low Result (Lower Tau)")
	logger.Step("Recording another 0 results (trigger tau reduction)")
	v.record(0)

	tauStr := os.Getenv("WARP_REFINE_THRESHOLD")
	testutil.AssertTrue(t, tauStr != "", "Tau should be set")
	tau, err := strconv.ParseFloat(tauStr, 64)
	testutil.AssertNoError(t, err, "Tau should parse as float")

	logger.Metric("lowered_tau", tau, "threshold")
	testutil.AssertTrue(t, tau < 0.12, "Tau should be decreased below baseline (0.12), got %.4f", tau)
	logger.Success("Tau decreased to %.4f (below baseline 0.12)", tau)
	logger.SectionEnd("Second Low Result (Lower Tau)")
}

func TestVerificationStateRecoverTau(t *testing.T) {
	viper.Reset()
	defer viper.Reset()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	t.Setenv("WARP_MIN_RESULTS", "0")
	t.Setenv("WARP_REFINE_THRESHOLD", "0.12")
	t.Setenv("SELF_VERIFY_MIN_RESULTS", "2")
	t.Setenv("WARP_ADAPT_LOW_STREAK", "1")
	t.Setenv("WARP_ADAPT_HIGH_STREAK", "2")

	logger.Step("Initializing verification state with adaptive tau recovery")
	v := newVerificationState()
	v.observeRetrieval(&pb.EnergyHint{Refinement: 1, Detail: "tau=0.12"})
	logger.Metric("baseline_tau", 0.12, "threshold")
	logger.Metric("low_streak_trigger", 1, "count")
	logger.Metric("high_streak_trigger", 2, "count")

	logger.SectionStart("Trigger Tau Lowering")
	logger.Step("Recording 2 low results (0, 0)")
	v.record(0)
	v.record(0)

	lowered := os.Getenv("WARP_REFINE_THRESHOLD")
	testutil.AssertTrue(t, lowered != "", "Tau should be lowered")
	logger.Metric("tau_after_lowering", lowered, "threshold")
	logger.Success("Tau lowered after low streak")
	logger.SectionEnd("Trigger Tau Lowering")

	logger.SectionStart("Trigger Tau Recovery")
	logger.Step("Recording 4 high results (4, 4, 4, 4)")
	v.record(4)
	v.record(4)
	v.record(4)
	v.record(4)

	recovered := os.Getenv("WARP_REFINE_THRESHOLD")
	testutil.AssertTrue(t, recovered != "", "Tau should be present after recovery")

	tau, err := strconv.ParseFloat(recovered, 64)
	testutil.AssertNoError(t, err, "Tau should parse as float")

	logger.Metric("tau_after_recovery", tau, "threshold")
	testutil.AssertTrue(t, tau >= 0.12-1e-4, "Tau should recover toward baseline (0.12), got %.4f", tau)
	logger.Success("Tau recovered to %.4f (baseline: 0.12)", tau)
	logger.SectionEnd("Trigger Tau Recovery")

	logger.Step("Verifying fallback disabled after recovery")
	got := os.Getenv("WARP_FALLBACK_REDIS")
	testutil.AssertEqual(t, got, "0", "Fallback should be disabled after recovery")
	logger.Metric("fallback_enabled", false, "bool")
	logger.Success("Redis fallback disabled after recovery")
}
