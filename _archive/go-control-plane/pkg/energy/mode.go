// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import "strings"

// Mode captures the coarse energy/performance profiles used by Warp-Core.
type Mode uint8

const (
	// Unknown represents an invalid or unset profile. Callers should treat this
	// as Balanced to preserve historical behaviour.
	Unknown Mode = iota
	Eco
	Balanced
	Performance
)

// String returns the canonical lower-case name suitable for metrics/logging.
func (m Mode) String() string {
	switch m {
	case Eco:
		return "eco"
	case Balanced:
		return "balanced"
	case Performance:
		return "performance"
	default:
		return "unknown"
	}
}

// Parse converts user input to a Mode enum.
func Parse(value string) Mode {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "eco", "battery", "low", "powersave":
		return Eco
	case "performance", "perf", "turbo":
		return Performance
	case "", "balanced", "default":
		return Balanced
	default:
		return Unknown
	}
}

// MustParse returns the parsed mode or the provided fallback when parsing
// fails. Helpful for config/CLI layers where a default is desired.
func MustParse(value string, fallback Mode) Mode {
	if mode := Parse(value); mode != Unknown {
		return mode
	}
	return fallback
}
