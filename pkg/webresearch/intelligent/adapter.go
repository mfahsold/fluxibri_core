// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package intelligent

import (
	"context"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/searxng"
)

// SearchAdapter wraps the intelligent search functionality for easy integration
type SearchAdapter struct {
	parallelSearcher *ParallelSearcher
	searxngClient    *searxng.Client
}

// NewSearchAdapter creates a new intelligent search adapter
func NewSearchAdapter(endpoint string, apiKey string, fallbacks []string) *SearchAdapter {
	// Create primary SearxNG client
	primaryClient := &searxng.Client{
		Endpoint:       endpoint,
		APIKey:         apiKey,
		HTTP:           &http.Client{Timeout: 10 * time.Second},
		Fallbacks:      fallbacks,
		AttemptTimeout: 5 * time.Second,
	}

	// Create provider map (can be extended with more providers)
	providers := map[string]webresearch.SearchProvider{
		"searxng": primaryClient,
	}

	// Create parallel searcher with intelligent routing
	parallelSearcher := NewParallelSearcher(providers)

	return &SearchAdapter{
		parallelSearcher: parallelSearcher,
		searxngClient:    primaryClient,
	}
}

// Search performs an intelligent search with automatic query classification and optimization
func (sa *SearchAdapter) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	startTime := time.Now()

	logging.Logger.Sugar().Infow("🚀 [SEARCH_ADAPTER] Starting intelligent search",
		"query", query,
		"opts", opts,
	)

	// Use parallel searcher for intelligent search
	results, err := sa.parallelSearcher.Search(ctx, query, opts)

	duration := time.Since(startTime)

	if err != nil {
		logging.Logger.Sugar().Errorw("❌ [SEARCH_ADAPTER] Search failed",
			"query", query,
			"error", err,
			"duration", duration.String(),
		)
		return nil, err
	}

	logging.Logger.Sugar().Infow("✅ [SEARCH_ADAPTER] Search completed successfully",
		"query", query,
		"results_count", len(results),
		"duration", duration.String(),
	)

	return results, nil
}

// Name returns the adapter name for diagnostics
func (sa *SearchAdapter) Name() string {
	return "intelligent_searxng"
}

// SetTimeout configures the search timeout
func (sa *SearchAdapter) SetTimeout(timeout time.Duration) {
	sa.parallelSearcher.SetTimeout(timeout)
}
