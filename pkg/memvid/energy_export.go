// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

// NewEnergySampler exposes the internal energy sampler selection for CLI/bench tools.
// Pass source = "auto|rapl|nvml|levelzero". Returns (sampler, sourceTag, wrapMicroJoules).
func NewEnergySampler(source string) (energySampler, string, uint64, error) {
    // buildEnergySampler already handles "auto" and switching.
    // Temporarily override env if a non-empty explicit source is provided.
    if source != "" {
        // We reuse internal selector which reads env; but we avoid mutating env here.
        // For now, directly call the specific builder.
        switch source {
        case "rapl":
            return buildRaplSampler()
        case "nvml":
            return buildNVMLSampler()
        case "levelzero", "level_zero", "l0":
            return buildLevelZeroSampler()
        }
    }
    return buildEnergySampler()
}

