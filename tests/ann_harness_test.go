package tests

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/mfahsold/fluxibri_core/tests/annharness"
)

func TestExternalANNBaselines(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("ANN Harness Setup")
	cfg := annharness.LoadConfigFromEnv()
	if !cfg.Enabled() {
		t.Skip("external ANN harness disabled; set ANN_* env vars to enable")
	}

	totalTimeout := cfg.Timeout
	if totalTimeout <= 0 {
		totalTimeout = 5 * time.Minute
	}
	totalTimeout = totalTimeout * time.Duration(len(cfg.Commands)+1)

	ctx, cancel := context.WithTimeout(context.Background(), totalTimeout)
	defer cancel()
	logger.SectionEnd("ANN Harness Setup")

	logger.SectionStart("Run ANN Harness")
	results, err := annharness.Run(ctx, cfg)
	testutil.AssertNoError(t, err, "run ANN harness")
	logger.SectionEnd("Run ANN Harness")

	logger.SectionStart("Process Results")
	for _, res := range results {
		status := "ok"
		if res.Err != nil {
			status = res.Err.Error()
		}
		t.Logf("%s: %s (%.2fs)\n%s", res.Name, status, res.Duration.Seconds(), res.Output)
	}
	logger.Success("ANN harness test completed successfully")
	logger.SectionEnd("Process Results")
}
