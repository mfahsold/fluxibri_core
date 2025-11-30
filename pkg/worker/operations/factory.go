// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides factory functions for creating worker operations.
// This allows the worker framework to instantiate the appropriate operations
// based on tier configuration.
package operations

import (
	"fmt"
)

// OperationsFactory creates the appropriate WorkerOperations implementation for a tier.
// This follows the KISS principle by using simple tier-based selection.
func OperationsFactory(tier string) WorkerOperations {
	switch tier {
	case "micro":
		return NewMicroOperations()
	case "pico":
		// For now, pico uses micro operations (they're similar)
		// In the future, this could be changed to NewPicoOperations()
		return NewMicroOperations()
	case "small", "big":
		return NewStandardOperations()
	default:
		// Default to standard operations for unknown tiers
		return NewStandardOperations()
	}
}

// GetSupportedTiers returns a list of supported worker tiers.
func GetSupportedTiers() []string {
	return []string{"micro", "small", "big", "pico"}
}

// ValidateTier checks if a tier is supported.
func ValidateTier(tier string) error {
	supported := GetSupportedTiers()
	for _, t := range supported {
		if t == tier {
			return nil
		}
	}
	return fmt.Errorf("unsupported tier: %s (supported: %v)", tier, supported)
}

// GetTierDescription returns a human-readable description of a tier's purpose.
func GetTierDescription(tier string) string {
	descriptions := map[string]string{
		"micro": "Latent reasoning with Perceiver-lite (energy efficient)",
		"small": "Standard LLM inference (7B-13B models)",
		"big":   "Large model inference (13B+ models)",
		"pico":  "Ultra-lightweight latent operations (CPU only)",
	}

	if desc, ok := descriptions[tier]; ok {
		return desc
	}
	return "Unknown tier"
}
