// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latent

import (
	"math"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSimpleTextEmbeddingLengthAndNorm(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Generate Text Embedding")
	dim := 16
	vec := SimpleTextEmbedding("hello world", dim)
	actualLen := len(vec)
	testutil.AssertEqual(t, actualLen, dim, "vector should have expected dimension")
	logger.Metric("embedding_dimension", dim, "elements")
	logger.SectionEnd("Generate Text Embedding")

	logger.SectionStart("Calculate Vector Norm")
	var norm float64
	for _, v := range vec {
		norm += float64(v * v)
	}
	norm = math.Sqrt(norm)
	testutil.AssertTrue(t, norm != 0, "vector norm should be non-zero")
	testutil.AssertTrue(t, math.Abs(norm-1) <= 1e-5, "vector should be normalized (norm ≈ 1)")
	logger.Metric("vector_norm", norm, "unit")
	logger.Success("Text embedding generation and normalization working correctly")
	logger.SectionEnd("Calculate Vector Norm")
}

func TestSimpleTextEmbeddingHandlesZeroDim(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Zero Dimension Handling")
	vec := SimpleTextEmbedding("text", 0)
	testutil.AssertNil(t, vec, "should return nil slice for zero dimension")
	logger.Success("Zero dimension handling working correctly")
	logger.SectionEnd("Test Zero Dimension Handling")
}
