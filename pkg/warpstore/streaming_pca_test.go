// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestShouldSuggestRebuild(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Initialize Streaming PCA")
	spca := NewStreamingPCA(4, 3)
	logger.Metric("pca_dimensions", 4, "count")
	logger.Metric("pca_components", 3, "count")
	logger.SectionEnd("Initialize Streaming PCA")

	logger.SectionStart("Test No Rebuild Suggestion")
	// When variance never dropped, no rebuild suggestion.
	result := spca.ShouldSuggestRebuild(10 * time.Minute)
	testutil.AssertFalse(t, result, "should not suggest rebuild when variance never dropped")
	logger.Success("Correctly returned false for no variance drop")
	logger.SectionEnd("Test No Rebuild Suggestion")

	logger.SectionStart("Test Rebuild Suggestion After Variance Drop")
	// Simulate sustained variance drop.
	spca.mu.Lock()
	spca.yVarianceBelowSince = time.Now().Add(-15 * time.Minute)
	spca.mu.Unlock()

	result = spca.ShouldSuggestRebuild(10 * time.Minute)
	testutil.AssertTrue(t, result, "should suggest rebuild after sustained variance drop")
	logger.Metric("variance_drop_duration", 15, "minutes")
	logger.Metric("rebuild_threshold", 10, "minutes")
	logger.Success("Correctly suggested rebuild after variance drop")
	logger.SectionEnd("Test Rebuild Suggestion After Variance Drop")

	logger.SectionStart("Test Short Duration Threshold")
	// Short durations should not trigger.
	result = spca.ShouldSuggestRebuild(30 * time.Minute)
	testutil.AssertFalse(t, result, "should not trigger rebuild for short durations")
	logger.Metric("short_threshold", 30, "minutes")
	logger.Success("Correctly rejected rebuild for short duration")
	logger.SectionEnd("Test Short Duration Threshold")

	logger.SectionStart("Test Reset Behavior")
	// Reset and verify suggestion clears.
	spca.mu.Lock()
	spca.yVarianceBelowSince = time.Time{}
	spca.mu.Unlock()

	result = spca.ShouldSuggestRebuild(10 * time.Minute)
	testutil.AssertFalse(t, result, "should not suggest rebuild after reset")
	logger.Success("Correctly cleared rebuild suggestion after reset")
	logger.SectionEnd("Test Reset Behavior")
}
