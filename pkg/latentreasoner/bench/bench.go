// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package bench

import (
    "context"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// ExecFunc represents a single evaluation path (latent or classic).
// It should return the final answer text, number of generated tokens (or 0 if
// not applicable), and the estimated energy in joules for the run.
// Implementations can estimate energy via Honey Badger or backend telemetry.
type ExecFunc func(ctx context.Context) (answer string, tokens int, energyJ float64, err error)

// Result captures a single comparison between latent and classic runs.
type Result struct {
    Latent struct {
        Answer      string
        Tokens      int
        EnergyJoule float64
        Latency     time.Duration
        Err         error
    }
    Classic struct {
        Answer      string
        Tokens      int
        EnergyJoule float64
        Latency     time.Duration
        Err         error
    }
}

// Compare executes the latent and classic implementations, measures latency,
// and emits Honey Badger Prometheus metrics. The caller is responsible for
// providing reasonable energy estimates.
func Compare(ctx context.Context, latent ExecFunc, classic ExecFunc) Result {
    var r Result

    // Latent path
    t0 := time.Now()
    la, ltok, lj, lerr := latent(ctx)
    r.Latent.Answer = la
    r.Latent.Tokens = ltok
    r.Latent.EnergyJoule = lj
    r.Latent.Latency = time.Since(t0)
    r.Latent.Err = lerr
    if lerr == nil {
        metrics.LatentBenchTokens.WithLabelValues("latent").Observe(float64(ltok))
        metrics.LatentBenchLatency.WithLabelValues("latent").Observe(r.Latent.Latency.Seconds())
        metrics.LatentBenchEnergy.WithLabelValues("latent").Observe(lj)
        if lj > 0 {
            metrics.LatentBenchTPJ.WithLabelValues("latent").Observe(float64(ltok) / lj)
        }
        metrics.LatentBenchResult.WithLabelValues("latent", "ok").Inc()
    } else {
        metrics.LatentBenchResult.WithLabelValues("latent", "error").Inc()
    }

    // Classic path
    t1 := time.Now()
    ca, ctok, cj, cerr := classic(ctx)
    r.Classic.Answer = ca
    r.Classic.Tokens = ctok
    r.Classic.EnergyJoule = cj
    r.Classic.Latency = time.Since(t1)
    r.Classic.Err = cerr
    if cerr == nil {
        metrics.LatentBenchTokens.WithLabelValues("classic").Observe(float64(ctok))
        metrics.LatentBenchLatency.WithLabelValues("classic").Observe(r.Classic.Latency.Seconds())
        metrics.LatentBenchEnergy.WithLabelValues("classic").Observe(cj)
        if cj > 0 {
            metrics.LatentBenchTPJ.WithLabelValues("classic").Observe(float64(ctok) / cj)
        }
        metrics.LatentBenchResult.WithLabelValues("classic", "ok").Inc()
    } else {
        metrics.LatentBenchResult.WithLabelValues("classic", "error").Inc()
    }

    return r
}

