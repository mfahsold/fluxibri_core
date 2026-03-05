// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// DEPRECATED: RediSearch integration removed 2026-03-05 (unmaintained library)

func TestRetrieveLive(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Start Redis Server")
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	logger.SectionEnd("Start Redis Server")

	logger.SectionStart("Setup RediSearch Index")
	index := "test_idx"
	client := redisearch.NewClient(addr, index)
	_ = client.Drop()
	schema := redisearch.NewSchema(redisearch.DefaultOptions).
		AddField(redisearch.NewTextField("text")).
		AddField(redisearch.NewTextField("title"))
	testutil.AssertNoError(t, client.CreateIndex(schema), "create index")
	logger.SectionEnd("Setup RediSearch Index")

	logger.SectionStart("Index Test Document")
	doc := redisearch.NewDocument("d1", 1.0).
		Set("text", "hello world").
		Set("title", "greeting")
	testutil.AssertNoError(t, client.IndexOptions(redisearch.DefaultIndexingOptions, doc), "index doc")
	logger.SectionEnd("Index Test Document")

func TestRetrieveLive(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Note: RediSearch Integration Test Removed")
	logger.Warning("RediSearch backend removed 2026-03-05 (deprecated, unmaintained)")
	logger.Info("Use LanceDB, Warp-Core, or Memvid backends instead")
	t.Skip("RediSearch integration test removed - use alternative backends")
}
}
