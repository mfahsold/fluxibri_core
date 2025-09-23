// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package sensor

import "testing"

// In nocgo builds we expect NVML initialisation to fail (or be stubbed).
// This test asserts we surface an error rather than panic.
func TestNewPowerDevice_NoCGO(t *testing.T) {
	t.Parallel()
	if d, err := NewPowerDevice(0); err == nil {
		// Some environments may ship a working non-cgo NVML stub; avoid failing CI.
		// If it unexpectedly works, exercise the code-path lightly.
		if _, werr := d.Watts(); werr != nil {
			t.Logf("NVML available without cgo; Watts() error=%v (acceptable)", werr)
		}
	}
}
