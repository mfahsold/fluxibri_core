// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// recordService records how often Generate and Embed were called.
type recordService struct{ gen, emb int }

func (r *recordService) Generate(_ context.Context, _ string, _ GenerateOptions, cb func(string) bool) error {
	r.gen++
	cb("x")
	return nil
}
func (r *recordService) Embed(string) ([]float64, error) { r.emb++; return []float64{1}, nil }
func (r *recordService) Close() error                    { return nil }
func (r *recordService) GetLastMetrics() *TokenMetrics   { return nil }

func TestShardServiceGenerate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Shard Service with Two Shards")
	a := &recordService{}
	b := &recordService{}
	s := NewShardService([]Service{a, b}).(*ShardService)
	logger.Metric("total_shards", 2, "count")
	logger.SectionEnd("Create Shard Service with Two Shards")

	logger.SectionStart("Generate Text Across Shards")
	err := s.Generate(context.Background(), "hi", GenerateOptions{}, func(string) bool { return true })
	testutil.AssertNoError(t, err, "generate should succeed")
	logger.SectionEnd("Generate Text Across Shards")

	logger.SectionStart("Verify Calls Distributed to Both Shards")
	testutil.AssertEqual(t, a.gen+b.gen, 1, "exactly one shard should be called once")
	logger.Success("Shard service correctly distributes generate calls to one random shard")
	logger.SectionEnd("Verify Calls Distributed to Both Shards")
}

func TestShardServiceEmbed(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Shard Service with Two Shards")
	a := &recordService{}
	b := &recordService{}
	s := NewShardService([]Service{a, b}).(*ShardService)
	logger.Metric("total_shards", 2, "count")
	logger.SectionEnd("Create Shard Service with Two Shards")

	logger.SectionStart("Embed Text Using First Shard")
	_, err := s.Embed("hi")
	testutil.AssertNoError(t, err, "embed should succeed")
	logger.SectionEnd("Embed Text Using First Shard")

	logger.SectionStart("Verify Only First Shard Called")
	testutil.AssertEqual(t, a.emb, 1, "first shard should be called once")
	testutil.AssertEqual(t, b.emb, 0, "second shard should not be called")
	logger.Success("Shard service correctly uses first shard for embedding")
	logger.SectionEnd("Verify Only First Shard Called")
}
