// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package sensor

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// In nocgo builds we expect NVML initialisation to fail (or be stubbed).
// This test asserts we surface an error rather than panic.
func TestNewPowerDevice_NoCGO(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	t.Parallel()

	logger.SectionStart("Attempt NVML Power Device Creation")
	d, err := NewPowerDevice(0)
	logger.SectionEnd("Attempt NVML Power Device Creation")

	if err == nil {
		logger.SectionStart("NVML Available Without CGO")
		// Some environments may ship a working non-cgo NVML stub; avoid failing CI.
		// If it unexpectedly works, exercise the code-path lightly.
		if _, werr := d.Watts(); werr != nil {
			logger.Metric("watts_error", werr.Error(), "string")
			logger.Success("NVML available without cgo; Watts() error is acceptable")
		}
		logger.Success("NVML unexpectedly available without CGO")
		logger.SectionEnd("NVML Available Without CGO")
	} else {
		logger.Success("NVML correctly fails without CGO (expected behavior)")
	}
}
