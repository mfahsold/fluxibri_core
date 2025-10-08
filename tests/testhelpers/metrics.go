// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package testhelpers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// UseTestMetrics replaces metrics.StartServer with httptest.NewServer and
// resets the global state when the test ends.
func UseTestMetrics(t *testing.T) {
	t.Helper()
	old := metrics.StartServer
	metrics.StartServer = func(_ string, h http.Handler) (*http.Server, string, func(context.Context) error, error) {
		ts := httptest.NewServer(h)
		return ts.Config, ts.Listener.Addr().String(), func(ctx context.Context) error { ts.Close(); return nil }, nil
	}
	t.Cleanup(func() {
		metrics.StartServer = old
		_ = metrics.Stop(context.Background())
	})
}

// WaitForMetricsAddr blocks until metrics.Addr() returns a non-empty string or
// the timeout expires.
func WaitForMetricsAddr(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if a := metrics.Addr(); a != "" {
			return a
		}
		select {
		case <-ctx.Done():
			testutil.AssertTrue(t, false, "timeout waiting for metrics addr")
		case <-ticker.C:
		}
	}
}
