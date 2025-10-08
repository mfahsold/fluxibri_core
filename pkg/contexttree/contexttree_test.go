// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func flattenLeaves(hc *HierarchicalContext) []int {
	var ordered []int
	for _, leaf := range hc.Leaves {
		if leaf == nil {
			continue
		}
		ordered = append(ordered, leaf.Tokens...)
	}
	return ordered
}

func TestBuildAndRetrieve(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Build Context Tree")
	tokens := make([]int, 10)
	y := make([]float32, len(tokens))
	for i := range tokens {
		tokens[i] = i
		y[i] = float32(i)
	}
	hc := BuildTree(tokens, y)
	testutil.AssertNotNil(t, hc.Root, "tree root should not be nil")
	testutil.AssertTrue(t, len(hc.Leaves) > 0, "tree should have leaves")
	testutil.AssertNotNil(t, hc.Root.Summary, "root should have summary")
	testutil.AssertTrue(t, len(hc.Root.Children) > 0, "root should have children")
	logger.Metric("total_tokens", len(tokens), "count")
	logger.Metric("tree_leaves", len(hc.Leaves), "count")
	logger.Metric("root_children", len(hc.Root.Children), "count")
	logger.Success("Context tree built successfully")
	logger.SectionEnd("Build Context Tree")

	logger.SectionStart("Test Retrieve Operation")
	out := hc.Retrieve(6)
	testutil.AssertTrue(t, len(out) > 0, "retrieve should return tokens")
	testutil.AssertEqual(t, out[0], 4, "first retrieved token")
	logger.Metric("retrieved_tokens", len(out), "count")
	logger.Success("Retrieve operation works correctly")
	logger.SectionEnd("Test Retrieve Operation")

	logger.SectionStart("Test NearestTokens")
	nearest := hc.NearestTokens(5.5, 3)
	testutil.AssertEqual(t, len(nearest), 3, "should return 3 nearest tokens")
	testutil.AssertEqual(t, nearest[0], 4, "first nearest token")
	logger.Metric("nearest_count", len(nearest), "count")
	logger.Success("NearestTokens returns correct results")
	logger.SectionEnd("Test NearestTokens")

	logger.SectionStart("Test Candidates Refinement")
	cands := hc.Candidates(5.5, 2, 0.25)
	testutil.AssertEqual(t, len(cands), 2, "should return 2 candidates")
	testutil.AssertFalse(t, cands[0].ShouldRefine, "first candidate should not require refinement")
	testutil.AssertTrue(t, cands[1].ShouldRefine, "second candidate should require refinement")
	logger.Metric("candidates_count", len(cands), "count")
	logger.SectionEnd("Test Candidates Refinement")

	logger.SectionStart("Validate Candidate Paths")
	testutil.AssertTrue(t, len(cands[0].Path) > 0, "candidate should have path")
	testutil.AssertEqual(t, cands[0].Path[0], 0, "path should start with root")
	testutil.AssertEqual(t, cands[0].Path[len(cands[0].Path)-1], cands[0].LeafID, "path should end with leaf ID")
	testutil.AssertFalse(t, cands[0].SummaryCached, "summary cached flag should be false without cache")
	logger.Metric("path_length", len(cands[0].Path), "count")
	logger.Success("Candidate paths validated")
	logger.SectionEnd("Validate Candidate Paths")
}

func TestBuildTreeOrdersTokensByY(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Build Tree with Y Ordering")
	tokens := []int{3, 1, 2, 0}
	y := []float32{0: 0, 1: 10, 2: -5, 3: 3}

	hc := BuildTree(tokens, y)
	order := flattenLeaves(hc)

	expected := []int{2, 0, 3, 1} // sorted by Y (-5,0,3,10)
	testutil.AssertEqual(t, expected, order, "leaf order should match expected")
	logger.Metric("tokens_count", len(order), "count")
	logger.Success("Tree built with correct Y ordering")
	logger.SectionEnd("Build Tree with Y Ordering")
}

func TestInsertTokenMaintainsOrderingAndUpdatesSummary(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Build Initial Tree")
	tokens := []int{0, 2, 4, 6}
	y := []float32{0: 0, 2: 2, 4: 4, 6: 6}

	hc := BuildTree(tokens, y)
	logger.Metric("initial_tokens", len(tokens), "count")
	logger.SectionEnd("Build Initial Tree")

	logger.SectionStart("Insert Token and Verify Ordering")
	hc.InsertToken(3, 3)

	order := flattenLeaves(hc)
	expected := []int{0, 2, 3, 4, 6}
	testutil.AssertEqual(t, expected, order, "token ordering after insert")
	logger.Metric("final_tokens", len(order), "count")
	logger.Success("Token inserted with correct ordering")
	logger.SectionEnd("Insert Token and Verify Ordering")

	logger.SectionStart("Verify Token Retrieval")
	retrieved := hc.Retrieve(3)
	found := false
	for _, tok := range retrieved {
		if tok == 3 {
			found = true
			break
		}
	}
	testutil.AssertTrue(t, found, "inserted token should be retrievable")
	logger.Metric("retrieved_tokens", len(retrieved), "count")
	logger.Success("Inserted token is retrievable")
	logger.SectionEnd("Verify Token Retrieval")

	logger.SectionStart("Verify Summary Update")
	testutil.AssertTrue(t, hc.Root != nil && len(hc.Root.Summary) > 0, "root summary should exist after insert")
	got := hc.Root.Summary[0]
	testutil.AssertTrue(t, got >= 2.9 && got <= 3.1, "root summary should be updated to approx 3.0")
	logger.Metric("root_summary_value", got, "float")
	logger.Success("Root summary updated correctly")
	logger.SectionEnd("Verify Summary Update")
}

type stubSummaryCache struct {
	summaries map[int][]float32
	reads     map[int]int
}

func newStubSummaryCache() *stubSummaryCache {
	return &stubSummaryCache{summaries: make(map[int][]float32), reads: make(map[int]int)}
}

func (s *stubSummaryCache) GetSummary(nodeID int) ([]float32, bool) {
	if s == nil {
		return nil, false
	}
	s.reads[nodeID]++
	if sum, ok := s.summaries[nodeID]; ok {
		dup := make([]float32, len(sum))
		copy(dup, sum)
		return dup, true
	}
	return nil, false
}

func (s *stubSummaryCache) SetSummary(nodeID int, summary []float32) error {
	if s == nil {
		return nil
	}
	dup := make([]float32, len(summary))
	copy(dup, summary)
	s.summaries[nodeID] = dup
	return nil
}

func (s *stubSummaryCache) GetLeafTokens(int) ([]int, bool) { return nil, false }
func (s *stubSummaryCache) SetLeafTokens(int, []int) error  { return nil }

func TestCandidatesMarksCacheHits(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Build Tree with Cache")
	tokens := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	y := make([]float32, len(tokens))
	for i := range tokens {
		y[i] = float32(i)
	}
	hc := BuildTree(tokens, y)
	testutil.AssertTrue(t, len(hc.Root.Children) > 0, "tree should have children")
	logger.Metric("tree_children", len(hc.Root.Children), "count")
	logger.SectionEnd("Build Tree with Cache")

	logger.SectionStart("Setup Summary Cache")
	cache := newStubSummaryCache()
	child := hc.Root.Children[0]
	err := cache.SetSummary(child.ID, []float32{child.Summary[0]})
	testutil.AssertNoError(t, err, "set summary in cache")
	child.Summary = nil
	hc.WithCache(cache)
	logger.Metric("cached_node_id", child.ID, "id")
	logger.Success("Cache populated with child summary")
	logger.SectionEnd("Setup Summary Cache")

	logger.SectionStart("Query Candidates with Cache")
	cands := hc.Candidates(float32(child.Leaf.Tokens[0]), 1, 0)
	testutil.AssertEqual(t, len(cands), 1, "should return 1 candidate")
	testutil.AssertTrue(t, cands[0].SummaryCached, "summary cached flag should be true")
	testutil.AssertTrue(t, cache.reads[child.ID] > 0, "cache should be consulted")
	logger.Metric("cache_reads", cache.reads[child.ID], "count")
	logger.Success("Cache hit correctly detected")
	logger.SectionEnd("Query Candidates with Cache")
}
