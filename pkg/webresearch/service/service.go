// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package service provides web research pipeline coordination for Fluxibri Core.
//
// This package implements the web research orchestration layer that coordinates
// multiple search providers, content extraction, ranking, and archival. It provides
// a unified interface for web-based research with automatic provider failover,
// content quality filtering, and performance optimization.
//
// # Research Pipeline
//
// The web research service implements a comprehensive pipeline:
//  1. Provider Selection: Multi-provider search with automatic failover
//  2. Content Fetching: Robots.txt aware web scraping with rate limiting
//  3. Content Extraction: HTML to clean text conversion using Readability
//  4. Quality Filtering: Content moderation and PII detection
//  5. Result Ranking: Relevance scoring and duplicate removal
//  6. Archive Storage: Persistent storage with configurable TTL
//
// # Provider Support
//
// The service supports multiple search providers:
//   - Brave Search: Commercial search API with high-quality results
//   - SearxNG: Privacy-focused metasearch engine
//   - Local Search: Development endpoint for testing
//   - Extensible: Plugin architecture for additional providers
//
// # Key Features
//
//   - Multi-Provider Failover: Automatic fallback when providers fail
//   - Content Quality: Readability extraction and content filtering
//   - Rate Limiting: Respectful crawling with robots.txt compliance
//   - Caching: Response caching with configurable TTL
//   - Health Monitoring: Provider availability and performance tracking
//   - Archive Integration: Seamless integration with document storage
//
// # Configuration
//
// Provider priority and configuration via environment variables:
//   - WEB_RESEARCH_PROVIDER_PRIORITY: Comma-separated provider list
//   - BRAVE_API_KEY: API key for Brave Search
//   - SEARXNG_ENDPOINT: SearxNG instance URL
//   - WEB_RESEARCH_CACHE_TTL: Response cache duration
//   - WEB_RESEARCH_MAX_PARALLEL_FETCHES: Concurrent request limit
//
// # Usage
//
//	// Create web research service with archive
//	svc, err := service.New(options, archive)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Execute research query
//	pack, err := svc.Research(ctx, webresearch.QueryRequest{
//	    Query: "machine learning algorithms",
//	    TopK: 10,
//	    Tier: "balanced",
//	})
//
//	// Access results with metadata
//	for _, snippet := range pack.Snippets {
//	    fmt.Printf("Title: %s\n", snippet.Title)
//	    fmt.Printf("Content: %s\n", snippet.Text)
//	    fmt.Printf("URL: %s\n", snippet.SourceURL)
//	}
package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/brave"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/extractor"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/fetcher"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/guardrails"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/ranker"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/researcher"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/robots"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/searxng"
	"github.com/spf13/viper"
)

// Service coordinates the configured providers and fetch pipeline.
type Service struct {
	researcher  webresearch.Researcher
	archive     webresearch.Archive
	defaultTier string
}

// ErrNoProviders is returned when no providers can be constructed from the options.
var ErrNoProviders = errors.New("webresearch: no providers configured")

// New builds a web research pipeline using the provided options.
func New(opts webresearch.Options, archive webresearch.Archive) (*Service, error) {
	httpClient := &http.Client{Timeout: 10 * time.Second}
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	robotsChecker := &robots.Checker{Client: httpClient, TTL: ttl}
	fetch := &fetcher.HTTPFetcher{
		Client:            httpClient,
		Robots:            robotsChecker,
		UserAgent:         opts.UserAgent,
		AllowRobotsBypass: opts.AllowRobotsBypass,
	}
	extract := extractor.ReadabilityExtractor{}
	rank := ranker.SimpleRanker{}

	var rerank webresearch.Reranker
	switch strings.ToLower(strings.TrimSpace(opts.RerankProvider)) {
	case "", "overlap":
		rerank = ranker.BM25Reranker{Ranker: rank}
	case "llama-server", "llamaserver":
		endpoint := strings.TrimSpace(opts.RerankEndpoint)
		if endpoint == "" {
			endpoint = strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT"))
			if endpoint == "" {
				endpoint = strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT"))
			}
		}
		rerank = ranker.LlamaServerReranker{Endpoint: endpoint, Client: httpClient}
	default:
		rerank = ranker.BM25Reranker{Ranker: rank}
	}

	guard := guardrails.New(guardrails.Options{
		AllowDomains:     opts.DomainAllowlist,
		DenyDomains:      opts.DomainDenylist,
		EnablePIIFilter:  opts.EnablePIIFilter,
		EnableModeration: opts.EnableModeration,
	})
	// Guardrails are applied within the default researcher; keep a reference
	// to avoid unused warnings until the integration is fully wired here.
	_ = guard

	var providers []webresearch.SearchProvider

	logging.Logger.Sugar().Infow("🔧 [WEBRESEARCH_INIT] Initializing web research providers",
		"provider_priority", opts.ProviderPriority,
		"searx_endpoint", opts.SearxEndpoint,
		"brave_endpoint", opts.BraveEndpoint,
	)

	for _, name := range opts.ProviderPriority {
		key := strings.ToLower(strings.TrimSpace(name))
		switch key {
		case "brave":
			if strings.TrimSpace(opts.BraveAPIKey) == "" {
				continue
			}
			providers = append(providers, &brave.Client{
				APIKey:         opts.BraveAPIKey,
				BaseURL:        opts.BraveEndpoint,
				HTTPClient:     httpClient,
				DefaultCountry: opts.DefaultCountry,
				DefaultLang:    opts.DefaultLang,
				Freshness:      opts.FreshnessDefault,
			})
		case "searxng":
			if strings.TrimSpace(opts.SearxEndpoint) == "" {
				logging.Logger.Sugar().Warnw("⚠️ [WEBRESEARCH_INIT] SearxNG endpoint empty, skipping provider",
					"endpoint", opts.SearxEndpoint,
					"fallbacks_count", len(opts.SearxFallbacks),
				)
				continue
			}
			logging.Logger.Sugar().Infow("✅ [WEBRESEARCH_INIT] Initializing SearxNG provider",
				"endpoint", opts.SearxEndpoint,
				"fallbacks", opts.SearxFallbacks,
				"has_api_key", opts.SearxAPIKey != "",
			)
			providers = append(providers, &searxng.Client{
				Endpoint:  opts.SearxEndpoint,
				APIKey:    opts.SearxAPIKey,
				HTTP:      httpClient,
				Fallbacks: append([]string{}, opts.SearxFallbacks...),
			})
		default:
			// Unknown providers are ignored.
		}
	}
	if len(providers) == 0 {
		return nil, ErrNoProviders
	}

	fetchLimit := opts.MaxParallelFetches
	if fetchLimit <= 0 {
		fetchLimit = 12
	}

	def := &researcher.DefaultResearcher{
		Guard:               guard,
		Providers:           providers,
		Fetcher:             fetch,
		Extractor:           extract,
		Ranker:              rank,
		Reranker:            rerank,
		Archive:             archive,
		MaxFetchPerProvider: fetchLimit,
		MaxSnippets:         opts.MaxSnippetsPerRequest,
		AllowRobotsBypass:   opts.AllowRobotsBypass,
		SearchDefaults: webresearch.SearchOpts{
			Lang:      opts.DefaultLang,
			Country:   opts.DefaultCountry,
			Freshness: opts.FreshnessDefault,
		},
	}

	tier := strings.TrimSpace(opts.DefaultTier)
	if tier == "" {
		tier = "balanced"
	}
	return &Service{researcher: def, archive: archive, defaultTier: tier}, nil
}

// Research executes the pipeline and returns a context pack.
func (s *Service) Research(ctx context.Context, req webresearch.QueryRequest) (webresearch.ContextPack, error) {
	if s == nil || s.researcher == nil {
		return webresearch.ContextPack{}, fmt.Errorf("webresearch: service not initialised")
	}
	if strings.TrimSpace(req.Tier) == "" {
		req.Tier = s.defaultTier
	}
	return s.researcher.Research(ctx, req)
}

// Archive returns the underlying archive (may be nil).
func (s *Service) Archive() webresearch.Archive {
	if s == nil {
		return nil
	}
	return s.archive
}

// Health reports provider availability when the underlying researcher supports it.
func (s *Service) Health() []webresearch.ProviderStatus {
	if s == nil {
		return nil
	}
	if def, ok := s.researcher.(*researcher.DefaultResearcher); ok {
		return def.ProviderHealth()
	}
	return nil
}
