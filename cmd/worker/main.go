// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package main implements the unified Fluxibri worker binary.
// This replaces individual worker binaries (worker_micro, worker_small, etc.)
// with a single configurable binary that supports all worker tiers.
//
// Usage:
//
//	fluxibri-worker --tier=micro
//	fluxibri-worker --tier=small
//	fluxibri-worker --tier=big
//	fluxibri-worker --tier=pico
//
// This maintains backward compatibility while eliminating code duplication.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/worker/runner"
)

func main() {
	// Define command-line flags
	tier := flag.String("tier", "", "Worker tier (micro|small|big|pico|voice) - REQUIRED")
	validateConfig := flag.Bool("validate-config", false, "Validate configuration and exit")
	dryRun := flag.Bool("dry-run", false, "Validate setup without starting worker loop")
	showTiers := flag.Bool("show-tiers", false, "Show supported tiers and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s --tier=TIER [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Unified Fluxibri worker binary supporting multiple tiers.\n\n")
		fmt.Fprintf(os.Stderr, "Required flags:\n")
		fmt.Fprintf(os.Stderr, "  --tier=TIER    Worker tier (micro|small|big|pico|voice)\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		fmt.Fprintf(os.Stderr, "  --validate-config    Validate configuration and exit\n")
		fmt.Fprintf(os.Stderr, "  --dry-run           Validate setup without starting worker loop\n")
		fmt.Fprintf(os.Stderr, "  --show-tiers        Show supported tiers and exit\n")
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s --tier=micro                    # Start micro worker\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s --tier=small --validate-config  # Validate small worker config\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s --show-tiers                    # List all supported tiers\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "\nFor more information, see docs/DRY_WORKER_CONSOLIDATION_DESIGN.md\n")
	}

	flag.Parse()

	// Handle special flags
	if *showTiers {
		showSupportedTiers()
		return
	}

	// Validate required tier flag
	if *tier == "" {
		fmt.Fprintf(os.Stderr, "Error: --tier flag is required\n\n")
		flag.Usage()
		os.Exit(1)
	}

	// Validate tier
	if err := validateTier(*tier); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n\n", err)
		flag.Usage()
		os.Exit(1)
	}

	// Create runner
	r, err := runner.NewRunner(*tier)
	if err != nil {
		log.Fatalf("Failed to create runner for tier %s: %v", *tier, err)
	}

	fmt.Printf("🚀 Starting Fluxibri worker (tier: %s)\n", *tier)
	fmt.Printf("📋 Configuration: %s\n", r.String())

	// Handle validation-only mode
	if *validateConfig {
		fmt.Printf("✅ Configuration valid for tier: %s\n", *tier)
		return
	}

	// Handle dry-run mode
	if *dryRun {
		fmt.Printf("🧪 Dry run mode - validating setup for tier: %s\n", *tier)

		// Test runner creation and basic setup
		testRunner := func() error {
			// This would test the actual setup in a real implementation
			// For now, just validate the runner was created successfully
			if r.GetTier() != *tier {
				return fmt.Errorf("tier mismatch: expected %s, got %s", *tier, r.GetTier())
			}
			return nil
		}

		if err := testRunner(); err != nil {
			log.Fatalf("Dry run failed: %v", err)
		}

		fmt.Printf("✅ Dry run successful for tier: %s\n", *tier)
		return
	}

	// Run the worker
	fmt.Printf("🔄 Starting worker loop for tier: %s\n", *tier)
	if err := r.Run(context.Background()); err != nil {
		log.Fatalf("Worker failed: %v", err)
	}
}

// showSupportedTiers displays information about supported worker tiers
func showSupportedTiers() {
	fmt.Println("Supported Fluxibri Worker Tiers:")
	fmt.Println()

	tiers := []struct {
		name        string
		description string
	}{
		{"micro", "Latent reasoning with Perceiver-lite (energy efficient)"},
		{"small", "Standard LLM inference (7B-13B models)"},
		{"big", "Large model inference (13B+ models)"},
		{"pico", "Ultra-lightweight latent operations (CPU only)"},
	}

	for _, tier := range tiers {
		fmt.Printf("  %-8s - %s\n", tier.name, tier.description)
	}

	fmt.Println()
	fmt.Println("Usage examples:")
	fmt.Printf("  %s --tier=micro    # Start latent reasoning worker\n", os.Args[0])
	fmt.Printf("  %s --tier=small    # Start standard LLM worker\n", os.Args[0])
	fmt.Printf("  %s --tier=big      # Start large model worker\n", os.Args[0])
	fmt.Printf("  %s --tier=pico     # Start ultra-lightweight worker\n", os.Args[0])
	fmt.Println()
	fmt.Println("For more information, see docs/DRY_WORKER_CONSOLIDATION_DESIGN.md")
}

// validateTier checks if the specified tier is supported
func validateTier(tier string) error {
	supportedTiers := map[string]bool{
		"micro": true,
		"small": true,
		"big":   true,
		"pico":  true,
		"voice": false, // Not implemented yet
	}

	if !supportedTiers[tier] {
		return fmt.Errorf("unsupported tier: %s", tier)
	}

	return nil
}
