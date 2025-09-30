//go:build latentbench

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/latentreasoner/bench"
    "github.com/spf13/cobra"
)

type latentBenchOutput struct {
    DryRun  bool   `json:"dry_run"`
    Runs    int    `json:"runs"`
    Dataset string `json:"dataset"`
    Summary struct {
        LatentTokens  int     `json:"latent_tokens"`
        ClassicTokens int     `json:"classic_tokens"`
        LatentEnergyJ float64 `json:"latent_energy_j"`
        ClassicEnergy float64 `json:"classic_energy_j"`
    } `json:"summary"`
}

func newLatentBenchCmd() *cobra.Command {
    var (
        dryRun     bool
        runs       int
        jsonOut    bool
        dataset    string
        latentAddr string
        classic    string
    )
    cmd := &cobra.Command{
        Use:   "latent-bench",
        Short: "Compare latent vs classic reasoning paths and emit metrics",
        Args:  cobra.NoArgs,
        RunE: func(cmd *cobra.Command, _ []string) error {
            if !dryRun {
                return errors.New("live mode not yet wired; rerun with --dry-run (default) or generate gRPC stubs and worker first")
            }
            if runs <= 0 {
                runs = 1
            }
            _ = latentAddr
            _ = classic
            totalLatentTok := 0
            totalClassicTok := 0
            var totalLatentJ, totalClassicJ float64
            for i := 0; i < runs; i++ {
                res := bench.Compare(cmd.Context(), func(ctx context.Context) (string, int, float64, error) {
                    // synthetic: faster, fewer tokens, lower energy
                    time.Sleep(5 * time.Millisecond)
                    return "42", 64, 0.25, nil
                }, func(ctx context.Context) (string, int, float64, error) {
                    time.Sleep(5 * time.Millisecond)
                    return "42", 128, 0.6, nil
                })
                totalLatentTok += res.Latent.Tokens
                totalClassicTok += res.Classic.Tokens
                totalLatentJ += res.Latent.EnergyJoule
                totalClassicJ += res.Classic.EnergyJoule
            }
            out := latentBenchOutput{DryRun: true, Runs: runs, Dataset: dataset}
            out.Summary.LatentTokens = totalLatentTok
            out.Summary.ClassicTokens = totalClassicTok
            out.Summary.LatentEnergyJ = totalLatentJ
            out.Summary.ClassicEnergy = totalClassicJ
            if !jsonOut {
                fmt.Fprintf(cmd.OutOrStdout(), "latent vs classic (dry-run): tokens %d/%d energy %.3f/%.3f J runs=%d dataset=%s\n",
                    out.Summary.LatentTokens, out.Summary.ClassicTokens,
                    out.Summary.LatentEnergyJ, out.Summary.ClassicEnergy,
                    out.Runs, out.Dataset,
                )
                return nil
            }
            enc := json.NewEncoder(cmd.OutOrStdout())
            enc.SetIndent("", "  ")
            return enc.Encode(out)
        },
    }
    cmd.Flags().BoolVar(&dryRun, "dry-run", true, "run synthetic comparison without contacting services")
    cmd.Flags().IntVar(&runs, "runs", 1, "number of runs to aggregate")
    cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON output")
    cmd.Flags().StringVar(&dataset, "dataset", "smoke", "dataset tag for dashboards (smoke|gsm8k|arc|custom)")
    cmd.Flags().StringVar(&latentAddr, "latent-addr", "", "LatentReasoner gRPC address (host:port) for live mode")
    cmd.Flags().StringVar(&classic, "classic-addr", "", "Classic LLM gRPC address (host:port) for live mode")
    return cmd
}
