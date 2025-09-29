// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/brave"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/extractor"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/fetcher"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/ranker"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/researcher"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/robots"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/searxng"
)

// Service coordinates the configured providers and fetch pipeline.
type Service struct {
	researcher webresearch.Researcher
}

// ErrNoProviders is returned when no providers can be constructed from the options.
var ErrNoProviders = errors.New("webresearch: no providers configured")

// New builds a web research pipeline using the provided options.
func New(opts webresearch.Options, ing webresearch.Ingestor) (*Service, error) {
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

	var providers []webresearch.SearchProvider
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
				continue
			}
			providers = append(providers, &searxng.Client{
				Endpoint: opts.SearxEndpoint,
				APIKey:   opts.SearxAPIKey,
				HTTP:     httpClient,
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
		Providers:           providers,
		Fetcher:             fetch,
		Extractor:           extract,
		Ranker:              rank,
		MaxFetchPerProvider: fetchLimit,
		MaxSnippets:         opts.MaxSnippetsPerRequest,
		AllowRobotsBypass:   opts.AllowRobotsBypass,
		SearchDefaults: webresearch.SearchOpts{
			Lang:      opts.DefaultLang,
			Country:   opts.DefaultCountry,
			Freshness: opts.FreshnessDefault,
		},
		Ingestor: ing,
	}

	return &Service{researcher: def}, nil
}

// Research executes the pipeline and returns a context pack.
func (s *Service) Research(ctx context.Context, query string, topK int) (webresearch.ContextPack, error) {
	if s == nil || s.researcher == nil {
		return webresearch.ContextPack{}, fmt.Errorf("webresearch: service not initialised")
	}
	return s.researcher.Research(ctx, query, topK)
}
