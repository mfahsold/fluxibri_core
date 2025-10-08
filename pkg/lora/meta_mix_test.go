// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestMetaMixSingle(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Single Adapter Mix")
	base := Adapter{1, 2, 3}
	ad := Adapter{1, 1, 1}
	weight := float32(0.5)
	logger.Metric("mix_weight", weight, "coefficient")
	logger.SectionEnd("Setup Single Adapter Mix")

	logger.SectionStart("Perform Meta Mix")
	got := MetaMix(base, []Adapter{ad}, []float32{weight})
	expect := Adapter{1.5, 2.5, 3.5}
	logger.SectionEnd("Perform Meta Mix")

	logger.SectionStart("Validate Mix Results")
	for i := range expect {
		testutil.AssertEqual(t, got[i], expect[i], "adapter element %d should match expected value", i)
	}
	logger.Success("Single adapter meta mixing working correctly")
	logger.SectionEnd("Validate Mix Results")
}

func TestMetaMixMulti(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Multi Adapter Mix")
	base := Adapter{0, 0, 0}
	ad1 := Adapter{1, 0, 0}
	ad2 := Adapter{0, 2, 0}
	weights := []float32{0.5, 0.5}
	logger.Metric("adapter_count", len(weights), "adapters")
	logger.SectionEnd("Setup Multi Adapter Mix")

	logger.SectionStart("Perform Multi Adapter Mix")
	got := MetaMix(base, []Adapter{ad1, ad2}, weights)
	expect := Adapter{0.5, 1.0, 0}
	logger.SectionEnd("Perform Multi Adapter Mix")

	logger.SectionStart("Validate Multi Mix Results")
	for i := range expect {
		testutil.AssertEqual(t, got[i], expect[i], "adapter element %d should match expected value", i)
	}
	logger.Success("Multi adapter meta mixing working correctly")
	logger.SectionEnd("Validate Multi Mix Results")
}
