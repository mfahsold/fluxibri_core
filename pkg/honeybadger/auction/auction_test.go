// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package auction

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestPick(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Auction Bids")
	bids := []Bid{
		{ID: "a", EnergyJ: 3, Quality: 1},
		{ID: "b", EnergyJ: 1, Quality: 0.5},
		{ID: "c", EnergyJ: 2, Quality: 2},
	}
	logger.Metric("total_bids", len(bids), "count")
	logger.SectionEnd("Setup Auction Bids")

	logger.SectionStart("Execute Auction Pick")
	res := Pick(bids, 3)
	logger.Metric("selected_bids", len(res), "count")
	logger.SectionEnd("Execute Auction Pick")

	logger.SectionStart("Verify Auction Results")
	testutil.AssertEqual(t, len(res), 2, "expected 2 bids selected")
	testutil.AssertEqual(t, res[0].ID, "c", "expected highest quality bid first")
	logger.Success("Auction pick algorithm working correctly")
	logger.SectionEnd("Verify Auction Results")
}
