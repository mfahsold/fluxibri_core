// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package docsdata

import (
	"testing"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestEmbeddedAssetsPresent(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Validating embedded documentation assets")
	
	testutil.AssertTrue(t, len(DocsIndexJSON) > 0, "DocsIndexJSON should not be empty")
	logger.Metric("docs_index_bytes", len(DocsIndexJSON), "bytes")
	
	testutil.AssertTrue(t, len(SearchIndexJSON) > 0, "SearchIndexJSON should not be empty")
	logger.Metric("search_index_bytes", len(SearchIndexJSON), "bytes")
	
	testutil.AssertTrue(t, len(NavOrderYAML) > 0, "NavOrderYAML should not be empty")
	logger.Metric("nav_order_bytes", len(NavOrderYAML), "bytes")
	
	logger.Success("All embedded assets present and non-empty")
}
