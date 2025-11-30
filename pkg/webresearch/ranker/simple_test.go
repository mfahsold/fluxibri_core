// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSimpleRanker(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Documents")
	docs := []webresearch.Document{
		{Title: "Alpha", Content: "fluxibri launch event"},
		{Title: "Beta", Content: "fluxibri research module"},
	}
	logger.Metric("documents_count", len(docs), "count")
	logger.SectionEnd("Setup Test Documents")

	logger.SectionStart("Execute BM25 Ranking")
	ranked := SimpleRanker{}.RankBM25("fluxibri research", docs)
	logger.Metric("ranked_results_count", len(ranked), "count")
	logger.SectionEnd("Execute BM25 Ranking")

	logger.SectionStart("Validate Ranking Results")
	testutil.AssertEqual(t, "Beta", ranked[0].Doc.Title, "first result title")
	testutil.AssertEqual(t, 1, ranked[0].Rank, "first result rank")
	testutil.AssertEqual(t, 2, ranked[1].Rank, "second result rank")
	logger.Success("BM25 ranking returned expected order")
	logger.SectionEnd("Validate Ranking Results")
}
