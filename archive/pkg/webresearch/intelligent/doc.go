// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

/*
Package intelligent provides intelligent web search capabilities with automatic
query classification, parallel search execution, and result optimization.

# Overview

The intelligent package enhances standard web search functionality by:
  - Automatically classifying queries (technical, academic, news, etc.)
  - Selecting optimal search engines based on query type
  - Executing parallel searches across multiple providers
  - Deduplicating and merging results from multiple sources
  - Ranking results based on relevance and quality

# Architecture

The package consists of three main components:

1. QueryClassifier: Analyzes search queries to determine their type and intent
2. ParallelSearcher: Orchestrates parallel search across multiple providers
3. SearchAdapter: Provides a simple interface for integration

# Usage

Basic usage:

	import "github.com/mfahsold/fluxibri_core/pkg/webresearch/intelligent"

	// Create adapter with SearxNG endpoint
	adapter := intelligent.NewSearchAdapter(
		"http://searxng:8080/search",
		"", // optional API key
		[]string{}, // optional fallback endpoints
	)

	// Perform intelligent search
	results, err := adapter.Search(ctx, "kubernetes networking", webresearch.SearchOpts{})

# Query Classification

The QueryClassifier automatically detects query types:

  - General: Regular web searches
  - Technical: Error messages, configuration issues, technical documentation
  - Code: Programming examples, algorithms, implementations
  - Package: Software packages, dependencies, libraries
  - Academic: Research papers, scholarly articles, citations
  - News: Recent events, announcements, updates
  - Local: Maps, locations, directions

# Engine Optimization

Based on the query type, the system automatically:
  - Selects the most relevant search engines
  - Applies engine-specific weights for ranking
  - Adjusts the number of results to fetch
  - Configures search categories

For example:
  - Code queries prioritize GitHub and Stack Overflow
  - Academic queries use Google Scholar, arXiv, and PubMed
  - Technical queries balance general and specialized IT sources

# Parallel Search

The ParallelSearcher executes multiple searches concurrently:
  - Launches searches to all providers simultaneously
  - Respects individual provider timeouts
  - Aggregates results as they arrive
  - Continues if some providers fail

# Result Processing

Results are enhanced with:
  - Deduplication: Removes duplicate URLs across providers
  - Source tracking: Records which engines found each result
  - Quality scoring: Evaluates content based on multiple factors
  - Relevance ranking: Combines engine weights, source count, and content quality

# Integration with Open WebUI

For optimal Open WebUI integration, configure:

	environment:
	  ENABLE_RAG_WEB_SEARCH: "true"
	  RAG_WEB_SEARCH_ENGINE: "searxng"
	  RAG_WEB_SEARCH_RESULT_COUNT: "10"
	  RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
	  SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>&format=json"

# Performance

The system is optimized for speed and quality:
  - Parallel execution reduces overall latency
  - Intelligent caching minimizes redundant requests
  - Timeout management prevents slow providers from blocking
  - Result deduplication reduces processing overhead

Typical search times:
  - Simple queries: 1-3 seconds
  - Complex queries: 3-5 seconds
  - Academic queries: 5-8 seconds (slower engines)

# Error Handling

The system gracefully handles failures:
  - Individual provider failures don't block the entire search
  - Automatic fallback to working providers
  - Comprehensive error logging for debugging
  - Timeout protection at multiple levels

# Monitoring

All operations emit structured logs with:
  - Query classification results
  - Engine selection decisions
  - Search timing and performance
  - Result counts and quality metrics

Use these logs to:
  - Monitor search quality
  - Identify slow providers
  - Optimize engine selection
  - Debug search issues

# Best Practices

1. Context Window: Set OLLAMA_NUM_CTX to at least 8192 (16384 recommended)
2. Result Count: Use 10+ results for better quality after deduplication
3. Concurrent Requests: Enable parallel search for better performance
4. Chunk Size: Use 500-800 tokens for balanced context and precision
5. Hybrid Search: Enable for better retrieval quality

# Future Enhancements

Planned improvements:
  - Machine learning-based query classification
  - Dynamic engine weight adjustment based on performance
  - User feedback integration for relevance tuning
  - Advanced content extraction and summarization
  - Multi-language support with automatic translation
*/
package intelligent
