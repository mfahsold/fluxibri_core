// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memorystore

import (
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestStoreAddLookup(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Memory Store")
	ttl := 10 * time.Millisecond
	s := New(ttl)
	logger.Metric("store_ttl", ttl, "duration")
	logger.SectionEnd("Create Memory Store")

	logger.SectionStart("Add Documents to Store")
	docs := []*pb.Document{{DocId: "1", Content: "a"}, {DocId: "2", Content: "b"}}
	testutil.AssertNoError(t, s.Add("q", docs), "adding documents should succeed")
	logger.Metric("documents_added", len(docs), "count")
	logger.SectionEnd("Add Documents to Store")

	logger.SectionStart("Lookup Documents")
	res, err := s.Lookup("q", 1)
	testutil.AssertNoError(t, err, "lookup should succeed")
	testutil.AssertLen(t, res, 1, "should return exactly 1 document")
	testutil.AssertEqual(t, res[0].DocId, "1", "document ID should match")
	logger.SectionEnd("Lookup Documents")

	logger.SectionStart("Test Document Expiration")
	time.Sleep(15 * time.Millisecond)
	r, _ := s.Lookup("q", 2)
	testutil.AssertNil(t, r, "documents should expire after TTL")
	logger.Success("Memory store add/lookup/expiration working correctly")
	logger.SectionEnd("Test Document Expiration")
}
