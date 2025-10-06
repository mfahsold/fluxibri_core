package tests

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/tests/annharness"
)

func TestExternalANNBaselines(t *testing.T) {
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

	results, err := annharness.Run(ctx, cfg)
	if err != nil {
		t.Fatalf("ann harness failed: %v", err)
	}

	for _, res := range results {
		status := "ok"
		if res.Err != nil {
			status = res.Err.Error()
		}
		t.Logf("%s: %s (%.2fs)\n%s", res.Name, status, res.Duration.Seconds(), res.Output)
	}
}
