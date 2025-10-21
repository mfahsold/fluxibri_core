package main

import (
	"fmt"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestParseWarpDocID(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Parse Warp Doc ID Test Cases")
	cases := []struct {
		docID  string
		wantID int
		ok     bool
	}{
		{"warp_0", 0, true},
		{"warp_123", 123, true},
		{" warp_42 ", 42, true},
		{"warp_-1", 0, false},
		{"notwarp", 0, false},
		{"", 0, false},
	}
	logger.Metric("test_cases_count", len(cases), "count")

	for i, tc := range cases {
		logger.SectionStart(fmt.Sprintf("Test Case %d", i+1))
		got, err := parseWarpDocID(tc.docID)
		if tc.ok {
			testutil.AssertNoError(t, err, "parseWarpDocID should succeed")
			testutil.AssertEqual(t, tc.wantID, got, "parsed ID should match expected")
			logger.Success("Successfully parsed warp doc ID")
		} else {
			testutil.AssertError(t, err, "parseWarpDocID should fail")
			logger.Success("Correctly rejected invalid warp doc ID input")
		}
		logger.SectionEnd(fmt.Sprintf("Test Case %d", i+1))
	}

	logger.Success("All warp doc ID parsing test cases passed")
	logger.SectionEnd("Parse Warp Doc ID Test Cases")
}
