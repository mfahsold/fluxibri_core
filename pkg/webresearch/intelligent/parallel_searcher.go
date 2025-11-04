// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package intelligent

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// ParallelSearcher performs intelligent parallel search across multiple providers
type ParallelSearcher struct {
	classifier *QueryClassifier
	providers  map[string]webresearch.SearchProvider
	timeout    time.Duration
}

// NewParallelSearcher creates a new parallel searcher
func NewParallelSearcher(providers map[string]webresearch.SearchProvider) *ParallelSearcher {
	return &ParallelSearcher{
		classifier: NewQueryClassifier(),
		providers:  providers,
		timeout:    30 * time.Second,
	}
}

// SearchResult represents an enhanced search result with scoring
type EnhancedResult struct {
	webresearch.SearchResult
	Score      float64
	Sources    []string // List of engines that returned this result
	Relevance  float64  // Calculated relevance score
	Freshness  float64  // Score based on publication date
}

// Search performs an intelligent parallel search
func (ps *ParallelSearcher) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	startTime := time.Now()

	// Classify the query
	queryType := ps.classifier.Classify(query)
	categories := ps.classifier.GetCategories(queryType)
	engineWeights := ps.classifier.GetEngineWeights(queryType)

	logging.Logger.Sugar().Infow("🧠 [INTELLIGENT_SEARCH] Query classified",
		"query", query,
		"type", queryType.String(),
		"categories", categories,
		"engine_weights", engineWeights,
	)

	// Override result count based on query type if not set
	if opts.Count == 0 {
		opts.Count = uint(ps.classifier.GetOptimalResultCount(queryType))
	}

	// Add category to search options
	if len(categories) > 0 {
		// Use the first category as primary
		opts.Category = categories[0]
	}

	// Create context with timeout
	searchCtx, cancel := context.WithTimeout(ctx, ps.timeout)
	defer cancel()

	// Perform parallel searches across all providers
	type providerResult struct {
		provider string
		results  []webresearch.SearchResult
		err      error
		duration time.Duration
	}

	resultsChan := make(chan providerResult, len(ps.providers))
	var wg sync.WaitGroup

	// Launch parallel searches
	for providerName, provider := range ps.providers {
		wg.Add(1)
		go func(name string, prov webresearch.SearchProvider) {
			defer wg.Done()

			provStart := time.Now()
			results, err := prov.Search(searchCtx, query, opts)
			duration := time.Since(provStart)

			resultsChan <- providerResult{
				provider: name,
				results:  results,
				err:      err,
				duration: duration,
			}

			if err != nil {
				logging.Logger.Sugar().Warnw("⚠️ [INTELLIGENT_SEARCH] Provider search failed",
					"provider", name,
					"error", err,
					"duration", duration.String(),
				)
			} else {
				logging.Logger.Sugar().Infow("✅ [INTELLIGENT_SEARCH] Provider search succeeded",
					"provider", name,
					"results", len(results),
					"duration", duration.String(),
				)
			}
		}(providerName, provider)
	}

	// Close channel when all searches complete
	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	// Collect results from all providers
	var allResults []EnhancedResult
	providerResults := make(map[string][]webresearch.SearchResult)

	for pr := range resultsChan {
		if pr.err == nil && len(pr.results) > 0 {
			providerResults[pr.provider] = pr.results
			for _, result := range pr.results {
				allResults = append(allResults, EnhancedResult{
					SearchResult: result,
					Sources:      []string{pr.provider},
					Score:        0, // Will be calculated
				})
			}
		}
	}

	if len(allResults) == 0 {
		logging.Logger.Sugar().Warnw("⚠️ [INTELLIGENT_SEARCH] No results from any provider",
			"query", query,
			"providers_tried", len(ps.providers),
		)
		return nil, fmt.Errorf("no results from any provider")
	}

	// Deduplicate and merge results
	mergedResults := ps.deduplicateAndMerge(allResults)

	// Score and rank results
	rankedResults := ps.scoreAndRank(mergedResults, engineWeights, queryType)

	// Convert back to standard results
	finalResults := make([]webresearch.SearchResult, 0, len(rankedResults))
	for _, er := range rankedResults {
		finalResults = append(finalResults, er.SearchResult)
	}

	// Limit to requested count
	if opts.Count > 0 && len(finalResults) > int(opts.Count) {
		finalResults = finalResults[:opts.Count]
	}

	duration := time.Since(startTime)
	logging.Logger.Sugar().Infow("🎯 [INTELLIGENT_SEARCH] Search completed",
		"query", query,
		"type", queryType.String(),
		"total_results", len(finalResults),
		"providers_used", len(providerResults),
		"duration", duration.String(),
	)

	return finalResults, nil
}

// deduplicateAndMerge removes duplicate results and merges information
func (ps *ParallelSearcher) deduplicateAndMerge(results []EnhancedResult) []EnhancedResult {
	// Group by normalized URL
	urlMap := make(map[string]*EnhancedResult)

	for _, result := range results {
		normalizedURL := ps.normalizeURL(result.URL)

		if existing, found := urlMap[normalizedURL]; found {
			// Merge sources
			existing.Sources = append(existing.Sources, result.Sources...)

			// Keep the longer snippet
			if len(result.Snippet) > len(existing.Snippet) {
				existing.Snippet = result.Snippet
			}

			// Keep the better title
			if len(result.Title) > len(existing.Title) {
				existing.Title = result.Title
			}
		} else {
			// Make a copy to avoid modifying the original
			merged := result
			urlMap[normalizedURL] = &merged
		}
	}

	// Convert map back to slice
	merged := make([]EnhancedResult, 0, len(urlMap))
	for _, result := range urlMap {
		merged = append(merged, *result)
	}

	logging.Logger.Sugar().Infow("🔗 [INTELLIGENT_SEARCH] Deduplication completed",
		"original_count", len(results),
		"deduplicated_count", len(merged),
		"duplicates_removed", len(results)-len(merged),
	)

	return merged
}

// normalizeURL normalizes a URL for deduplication
func (ps *ParallelSearcher) normalizeURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(rawURL)
	}

	// Remove common tracking parameters
	query := parsed.Query()
	trackingParams := []string{"utm_source", "utm_medium", "utm_campaign", "utm_content", "utm_term", "ref", "source"}
	for _, param := range trackingParams {
		query.Del(param)
	}
	parsed.RawQuery = query.Encode()

	// Remove fragment
	parsed.Fragment = ""

	// Normalize scheme
	if parsed.Scheme == "" {
		parsed.Scheme = "https"
	}

	return strings.ToLower(parsed.String())
}

// scoreAndRank scores and ranks results based on multiple factors
func (ps *ParallelSearcher) scoreAndRank(results []EnhancedResult, engineWeights map[string]float64, queryType QueryType) []EnhancedResult {
	now := time.Now()

	for i := range results {
		result := &results[i]

		// Base score from number of sources
		sourceScore := float64(len(result.Sources)) * 0.3

		// Engine weight score
		engineScore := 0.0
		for _, source := range result.Sources {
			if weight, found := engineWeights[source]; found {
				engineScore += weight
			} else {
				engineScore += 0.5 // Default weight for unknown engines
			}
		}
		engineScore /= float64(len(result.Sources)) // Average

		// Content quality score
		contentScore := ps.calculateContentQuality(result)

		// Freshness score (for news queries)
		freshnessScore := 0.0
		if queryType == QueryTypeNews && result.PublishedAt != nil {
			daysSince := now.Sub(*result.PublishedAt).Hours() / 24
			if daysSince < 1 {
				freshnessScore = 1.0
			} else if daysSince < 7 {
				freshnessScore = 0.8
			} else if daysSince < 30 {
				freshnessScore = 0.5
			} else {
				freshnessScore = 0.2
			}
		}

		// Calculate final score with weights
		result.Score = (sourceScore * 0.2) +
			(engineScore * 0.4) +
			(contentScore * 0.3) +
			(freshnessScore * 0.1)

		result.Relevance = contentScore
		result.Freshness = freshnessScore
	}

	// Sort by score (descending)
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	logging.Logger.Sugar().Infow("📊 [INTELLIGENT_SEARCH] Results ranked",
		"total_results", len(results),
		"top_score", results[0].Score,
		"top_sources", results[0].Sources,
	)

	return results
}

// calculateContentQuality estimates the quality of a search result
func (ps *ParallelSearcher) calculateContentQuality(result *EnhancedResult) float64 {
	score := 0.0

	// Title quality
	if len(result.Title) > 10 && len(result.Title) < 200 {
		score += 0.3
	}

	// Snippet quality
	snippetLen := len(result.Snippet)
	if snippetLen > 50 && snippetLen < 500 {
		score += 0.3
	} else if snippetLen > 0 {
		score += 0.1
	}

	// URL quality (prefer clean URLs)
	if !strings.Contains(result.URL, "?") {
		score += 0.1
	}

	// Prefer certain domains for technical content
	if strings.Contains(result.URL, "stackoverflow.com") ||
		strings.Contains(result.URL, "github.com") ||
		strings.Contains(result.URL, "docs.") ||
		strings.Contains(result.URL, "documentation") {
		score += 0.2
	}

	// Has source information
	if result.Source != "" {
		score += 0.1
	}

	return score
}

// SetTimeout sets the timeout for search operations
func (ps *ParallelSearcher) SetTimeout(timeout time.Duration) {
	ps.timeout = timeout
}
