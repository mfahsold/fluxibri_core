//go:build !latentbench

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "fmt"
    "github.com/spf13/cobra"
)

// newLatentBenchCmd provides a hidden placeholder when the 'latentbench' build
// tag is not enabled.
func newLatentBenchCmd() *cobra.Command {
    return &cobra.Command{
        Use:    "latent-bench",
        Short:  "(disabled) build with -tags=latentbench to enable",
        Hidden: true,
        RunE: func(cmd *cobra.Command, _ []string) error {
            return fmt.Errorf("latent-bench disabled: rebuild with -tags=latentbench")
        },
    }
}
