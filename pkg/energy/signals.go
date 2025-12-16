// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"math"
	"time"
)

// Signals models live system utilisation data relevant to GPU offloading
// decisions. All utilisation values are normalised to the range [0, 1].
type Signals struct {
	Timestamp           time.Time
	GPUUtilisation      float64 // 0..1 (kernel activity)
	MemoryUtilisation   float64 // 0..1 (global memory bandwidth)
	GPUPowerWatts       float64 // Instantaneous draw in watts (optional)
	SystemLoadRatio     float64 // Normalised load average (1 == fully utilised)
	PendingGPURefines   int64   // Number of in-flight GPU refinement jobs
	AvailableGPURefines int64   // Observed maximum concurrent GPU refinements
}

// Normalised returns a copy of the signals with utilisation fields clamped to
// sane ranges and NaNs scrubbed to zero so gating heuristics remain stable.
func (s Signals) Normalised() Signals {
	out := s
	out.GPUUtilisation = clamp01(out.GPUUtilisation)
	out.MemoryUtilisation = clamp01(out.MemoryUtilisation)
	if math.IsNaN(out.GPUPowerWatts) || out.GPUPowerWatts < 0 {
		out.GPUPowerWatts = 0
	}
	if math.IsNaN(out.SystemLoadRatio) || out.SystemLoadRatio < 0 {
		out.SystemLoadRatio = 0
	}
	if out.PendingGPURefines < 0 {
		out.PendingGPURefines = 0
	}
	if out.AvailableGPURefines < 0 {
		out.AvailableGPURefines = 0
	}
	return out
}

// Fresh reports whether the signal is still considered valid for the provided
// TTL. Callers should treat stale samples as advisory only.
func (s Signals) Fresh(ttl time.Duration) bool {
	if s.Timestamp.IsZero() || ttl <= 0 {
		return false
	}
	return time.Since(s.Timestamp) <= ttl
}

// HasGPUData reports whether the GPU utilisation field contains a meaningful
// reading. Zero is ambiguous (idle or unknown) so the caller should inspect
// Fresh() in combination with this method.
func (s Signals) HasGPUData() bool {
	return s.GPUUtilisation > 0
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}
