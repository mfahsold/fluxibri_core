// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

// Profile centralises the heuristics that tune Warp-Core behaviour for each
// coarse energy/performance tier. By funnelling all mode-specific decisions
// through this structure we avoid scattering string comparisons across the
// codebase and ensure features such as hybrid refinement or GPU offload make
// consistent choices.
type Profile struct {
	Mode Mode

	// AllowGPU indicates whether the profile permits GPU offload when the
	// hardware is available. Eco-grade profiles keep this false to avoid power
	// spikes, while balanced/performance profiles leave it enabled.
	AllowGPU bool

	// HybridIntermediateMultiplier controls how many candidates proceed from the
	// PQ screening stage to the expensive YCbCr refinement. Higher values favour
	// recall at the cost of more GPU decodes.
	HybridIntermediateMultiplier float64

	// PQOnlyThreshold specifies the candidate count above which the eco profile
	// will short-circuit to PQ-only refinement. A zero value disables the switch.
	PQOnlyThreshold int

	// ThreeStageM1/M2 define the candidate inflation factors between the PQ → AVQ
	// and AVQ → YCbCr stages respectively.
	ThreeStageM1 float64
	ThreeStageM2 float64
}

// NewProfile returns the canonical profile for the requested mode. Unknown
// inputs fall back to the balanced defaults.
func NewProfile(mode Mode) Profile {
	switch mode {
	case Performance:
		return Profile{
			Mode:                         Performance,
			AllowGPU:                     true,
			HybridIntermediateMultiplier: 3.5,
			PQOnlyThreshold:              0,
			ThreeStageM1:                 5.0,
			ThreeStageM2:                 1.5,
		}
	case Eco:
		return Profile{
			Mode:                         Eco,
			AllowGPU:                     false,
			HybridIntermediateMultiplier: 2.0,
			PQOnlyThreshold:              1000,
			ThreeStageM1:                 2.5,
			ThreeStageM2:                 3.0,
		}
	default:
		return Profile{
			Mode:                         Balanced,
			AllowGPU:                     true,
			HybridIntermediateMultiplier: 3.0,
			PQOnlyThreshold:              0,
			ThreeStageM1:                 3.5,
			ThreeStageM2:                 2.0,
		}
	}
}

// ParseProfile mirrors Parse() but returns an entire Profile structure.
func ParseProfile(value string) Profile {
	return NewProfile(Parse(value))
}

// AdjustCandidateMultiplier nudges the caller-provided base multiplier to
// reflect the profile's performance expectations. The adjustment mirrors the
// previous heuristic (±20% with a floor of one candidate).
func (p Profile) AdjustCandidateMultiplier(base int) int {
	if base <= 1 {
		return 1
	}
	step := base / 5
	if step == 0 {
		step = 1
	}
	switch p.Mode {
	case Performance:
		base += step
	case Eco:
		base -= step
	}
	if base < 1 {
		return 1
	}
	return base
}

// ShouldUseGPU reports whether GPU acceleration is allowed for this profile and
// the hardware is available.
func (p Profile) ShouldUseGPU(available bool) bool {
	return available && p.AllowGPU
}

// HybridMultiplier returns the number of candidates that should proceed from
// the PQ stage. Callers may provide a fallback for backwards compatibility.
func (p Profile) HybridMultiplier(fallback float64) float64 {
	if p.HybridIntermediateMultiplier > 0 {
		return p.HybridIntermediateMultiplier
	}
	return fallback
}

// ThreeStageMultipliers returns the cascade inflation factors for the
// three-stage refiner, falling back to caller-supplied defaults when unset.
func (p Profile) ThreeStageMultipliers(defaultM1, defaultM2 float64) (float64, float64) {
	m1 := p.ThreeStageM1
	if m1 == 0 {
		m1 = defaultM1
	}
	m2 := p.ThreeStageM2
	if m2 == 0 {
		m2 = defaultM2
	}
	return m1, m2
}

// ShouldUsePQOnly indicates whether the profile recommends skipping expensive
// decoding and relying on PQ-only refinement for the provided candidate count.
func (p Profile) ShouldUsePQOnly(candidateCount int) bool {
	return p.Mode == Eco && p.PQOnlyThreshold > 0 && candidateCount >= p.PQOnlyThreshold
}

// MaxThreads returns the maximum number of worker threads recommended for the
// profile given the available CPU cores. Callers should pass the host CPU count
// (e.g. runtime.NumCPU()).
func (p Profile) MaxThreads(total int) int {
	if total <= 0 {
		total = 1
	}
	switch p.Mode {
	case Performance:
		return total
	case Eco:
		cap := total / 2
		if cap < 1 {
			cap = 1
		}
		return cap
	default:
		cap := (total * 3) / 4
		if cap < 1 {
			cap = 1
		}
		return cap
	}
}

// CapThreads enforces the energy-mode thread budget unless the caller provided
// an explicit override. The total parameter should reflect the host CPU count
// (e.g. runtime.NumCPU()).
func (p Profile) CapThreads(threads, total int, explicit bool) int {
	if threads < 1 {
		threads = total
	}
	if threads < 1 {
		threads = 1
	}
	if explicit {
		return threads
	}
	max := p.MaxThreads(total)
	if threads > max {
		threads = max
	}
	if threads < 1 {
		threads = 1
	}
	return threads
}

// String exposes the canonical label for telemetry consumers without forcing
// them to interrogate Mode directly.
func (p Profile) String() string {
	return p.Mode.String()
}
