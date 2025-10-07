// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package extractor

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestReadabilityExtractor(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test HTML")
	html := []byte(`<!doctype html><html><head><title>Example</title><meta property="article:published_time" content="2025-02-04T05:06:07Z"></head><body><article><p>Hello world</p></article></body></html>`)
	url := "https://example.com/article"
	logger.Metric("html_size", len(html), "bytes")
	logger.SectionEnd("Setup Test HTML")

	logger.SectionStart("Extract Content with Readability")
	doc, err := ReadabilityExtractor{}.Extract(context.Background(), html, url)
	testutil.AssertNoError(t, err, "readability extraction should succeed")
	logger.SectionEnd("Extract Content with Readability")

	logger.SectionStart("Verify Extracted Document")
	testutil.AssertEqual(t, doc.Title, "Example", "document title")
	testutil.AssertEqual(t, doc.URL, url, "document URL")
	testutil.AssertNotNil(t, doc.PublishedAt, "published time should be set")
	expectedTime := time.Date(2025, 2, 4, 5, 6, 7, 0, time.UTC)
	testutil.AssertTrue(t, doc.PublishedAt.Equal(expectedTime), "published time should match expected")
	testutil.AssertTrue(t, len(doc.Content) > 0, "content should not be empty")
	testutil.AssertContains(t, doc.Content, "Hello world", "content should contain expected text")
	logger.Success("Readability extraction working correctly")
	logger.SectionEnd("Verify Extracted Document")
}
