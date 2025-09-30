// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package bench

import (
    "context"
    "testing"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/metrics"
)

func TestCompareEmitsMetrics(t *testing.T) {
    // Start a metrics registry to ensure MustRegister has a target.
    if _, err := metrics.Start(":0", nil); err != nil {
        t.Fatalf("metrics start: %v", err)
    }
    ctx := context.Background()
    latent := func(ctx context.Context) (string, int, float64, error) {
        time.Sleep(5 * time.Millisecond)
        return "42", 64, 0.25, nil
    }
    classic := func(ctx context.Context) (string, int, float64, error) {
        time.Sleep(5 * time.Millisecond)
        return "42", 128, 0.6, nil
    }
    r := Compare(ctx, latent, classic)
    if r.Latent.Answer == "" || r.Classic.Answer == "" {
        t.Fatalf("answers should not be empty")
    }
    if r.Latent.Tokens <= 0 || r.Classic.Tokens <= 0 {
        t.Fatalf("token counts must be positive")
    }
    if r.Latent.Latency <= 0 || r.Classic.Latency <= 0 {
        t.Fatalf("latencies must be positive")
    }
}

