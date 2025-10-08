// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/prometheus/client_golang/prometheus"
	promtestutil "github.com/prometheus/client_golang/prometheus/testutil"
)

// waitForMetric polls metric until it reaches want or timeout expires.
func waitForMetric(t *testing.T, metric prometheus.Counter, want float64, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if promtestutil.ToFloat64(metric) >= want {
			return
		}
		select {
		case <-ctx.Done():
			testutil.AssertTrue(t, false, "metric %v did not reach %v within timeout", metric.Desc(), want)
		case <-ticker.C:
		}
	}
}
