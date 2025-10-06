// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"os"
	"strings"
	"sync/atomic"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
)

var current atomic.Value

// FromEnv parses the ENERGY_MODE configuration (Viper hierarchy + env) into a Profile.
func FromEnv() Profile {
	raw := strings.TrimSpace(viper.GetString("ENERGY_MODE"))
	if raw == "" {
		raw = cfgpkg.GetEnvDirect("ENERGY_MODE")
	}
	return ParseProfile(raw)
}

// Current returns the last profile recorded via SetCurrent or, if none has been
// stored yet, falls back to parsing ENERGY_MODE from the environment.
func Current() Profile {
	if v := current.Load(); v != nil {
		if profile, ok := v.(Profile); ok && profile.Mode != Unknown {
			return profile
		}
	}
	profile := FromEnv()
	current.Store(profile)
	return profile
}

// SetCurrent records the provided profile and updates the ENERGY_MODE
// environment variable to the canonical string representation so subprocesses
// observe the same mode.
func SetCurrent(profile Profile) {
	if profile.Mode == Unknown {
		profile = ParseProfile("")
	}
	current.Store(profile)
	viper.Set("ENERGY_MODE", profile.String())
	_ = os.Setenv("ENERGY_MODE", profile.String())
}
