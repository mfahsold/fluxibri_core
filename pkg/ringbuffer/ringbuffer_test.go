// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ringbuffer

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestRingBuffer(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Ring Buffer")
	r := New[int](3)
	logger.Metric("buffer_capacity", 3, "items")
	logger.SectionEnd("Create Ring Buffer")

	logger.SectionStart("Add Initial Items")
	r.Add(1)
	r.Add(2)
	items := r.Items()
	testutil.AssertLen(t, items, 2, "should have 2 items initially")
	testutil.AssertEqual(t, items[0], 1, "first item")
	testutil.AssertEqual(t, items[1], 2, "second item")
	logger.SectionEnd("Add Initial Items")

	logger.SectionStart("Add More Items (Test Wrapping)")
	r.Add(3)
	r.Add(4)
	finalItems := r.Items()
	expected := []int{2, 3, 4}
	testutil.AssertLen(t, finalItems, 3, "should have 3 items after wrapping")
	for i, v := range expected {
		testutil.AssertEqual(t, finalItems[i], v, "item at index %d", i)
	}
	logger.Metric("final_buffer_size", len(finalItems), "items")
	logger.Success("Ring buffer wrapping behavior correct")
	logger.SectionEnd("Add More Items (Test Wrapping)")
}
