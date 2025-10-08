// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type archiveMock struct {
	docs []webresearch.Document
	err  error
}

func (a archiveMock) Store(context.Context, string, webresearch.ContextPack) error { return nil }

func (a archiveMock) Search(context.Context, string, int) ([]webresearch.Document, error) {
	return a.docs, a.err
}

func TestMultiArchiveSearchFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup multi-archive with fallback")
	primary := archiveMock{}
	secondary := archiveMock{docs: []webresearch.Document{{Title: "fallback"}}}
	multi := NewMultiArchive(primary, secondary)
	testutil.AssertNotNil(t, multi, "multi-archive created")
	logger.Success("Multi-archive setup complete")
	logger.SectionEnd("Setup multi-archive with fallback")

	logger.SectionStart("Test search fallback behavior")
	docs, err := multi.Search(context.Background(), "query", 5)
	testutil.AssertNoError(t, err, "search operation")
	testutil.AssertEqual(t, 1, len(docs), "document count")
	testutil.AssertEqual(t, "fallback", docs[0].Title, "fallback document title")
	logger.Metric("documents_returned", len(docs), "count")
	logger.Success("Fallback search behavior validated")
	logger.SectionEnd("Test search fallback behavior")
}
