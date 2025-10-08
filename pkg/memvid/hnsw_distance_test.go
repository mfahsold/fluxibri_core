// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_hnsw

package memvid

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestHNSWDistanceMetric(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create HNSW Metrics")
	hL2 := newHNSWMetric(2, "L2")
	hCos := newHNSWMetric(2, "COSINE")
	logger.Metric("vector_dimension", 2, "dimensions")
	logger.SectionEnd("Create HNSW Metrics")

	logger.SectionStart("Add Test Vectors")
	hL2.Add(0, []float64{50, 0})
	hL2.Add(1, []float64{0, 1})
	hCos.Add(0, []float64{50, 0})
	hCos.Add(1, []float64{0, 1})
	logger.Metric("vectors_added", 2, "per_metric")
	logger.SectionEnd("Add Test Vectors")

	logger.SectionStart("Test L2 Distance Search")
	q := []float64{5, 0}
	l2Result := hL2.Search(q, 1)[0]
	testutil.AssertEqual(t, l2Result, 1, "L2 distance should return closest vector ID")
	logger.Metric("l2_search_result", l2Result, "vector_id")
	logger.SectionEnd("Test L2 Distance Search")

	logger.SectionStart("Test Cosine Distance Search")
	cosResult := hCos.Search(q, 1)[0]
	testutil.AssertEqual(t, cosResult, 0, "cosine distance should return closest vector ID")
	logger.Metric("cosine_search_result", cosResult, "vector_id")
	logger.Success("HNSW distance metrics working correctly")
	logger.SectionEnd("Test Cosine Distance Search")
}
