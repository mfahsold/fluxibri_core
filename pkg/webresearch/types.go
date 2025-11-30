// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package webresearch defines the interfaces and basic types for the
// internet-research pipeline. The actual implementation will live in
// subpackages so callers can compose specific providers and fetchers.
package webresearch

import (
	"context"
	"net/http"
	"time"
)

// SearchProvider retrieves ranked links for a query considering locale and
// freshness constraints. Implementations may wrap Brave, SearxNG, or other
// search APIs.
type SearchProvider interface {
	Search(ctx context.Context, query string, opts SearchOpts) ([]SearchResult, error)
}

// SearchOpts configures a search query against the upstream provider.
type SearchOpts struct {
	Lang      string // language hint like "en" or "de"
	Country   string // two-letter country code, e.g. "US"
	Freshness string // vendor-specific freshness windows such as "past_week"
	Count     int    // number of results requested per page
	Offset    int    // result offset for pagination
	Vertical  string // optional provider vertical, e.g. "news"
}

// SearchResult captures metadata about a single search hit before fetching the
// underlying document.
type SearchResult struct {
	URL         string
	Title       string
	Snippet     string
	Source      string
	PublishedAt *time.Time
	Score       float32
}

// HTTPMeta keeps the essential metadata from the fetch step so we can expose it
// via logs, metrics, or context packs.
type HTTPMeta struct {
	StatusCode int
	Header     http.Header
	Duration   time.Duration
}

// Fetcher retrieves a URL and returns the raw HTML alongside the resolved URL
// and HTTP metadata. Implementations are expected to enforce retry/backoff and
// content-type filtering.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (rawHTML []byte, finalURL string, meta HTTPMeta, err error)
}

// RobotsChecker determines whether a user-agent is allowed to crawl a specific
// URL and exposes crawl-delay information for polite fetching.
type RobotsChecker interface {
	Allowed(ctx context.Context, url, userAgent string) (bool, error)
	CrawlDelay(ctx context.Context, url, userAgent string) (time.Duration, error)
}

// Extractor reduces raw HTML into a normalized document representation that the
// ranking pipeline can consume.
type Extractor interface {
	Extract(ctx context.Context, rawHTML []byte, baseURL string) (Document, error)
}

// Document is the normalized representation emitted by the Extractor. It
// retains enough metadata for ranking, citations, and downstream rendering.
type Document struct {
	URL         string
	Canonical   string
	Title       string
	Authors     []string
	PublishedAt *time.Time
	Excerpt     string
	Content     string
	Lang        string
	SiteName    string
	TopImage    string
	Meta        map[string]string
}

// ScoredDocument pairs a Document with a score from lexical or neural ranking
// stages.
type ScoredDocument struct {
	Doc   Document
	Score float32
	Rank  int
}

// Ranker applies fast lexical scoring (e.g., BM25) to produce an initial sort
// order for candidate documents.
type Ranker interface {
	RankBM25(query string, docs []Document) []ScoredDocument
}

// Reranker refines the shortlist using a neural cross-encoder.
type Reranker interface {
	Rerank(ctx context.Context, query string, docs []Document, topN int) ([]ScoredDocument, error)
}

// Snippet represents a focused chunk of text that will be surfaced to the LLM.
type Snippet struct {
	Text       string
	SourceURL  string
	Title      string
	Score      float32
	StartIndex int // sentence index within the original document
}

// Citation captures the attribution metadata for a snippet or document.
type Citation struct {
	URL         string
	Title       string
	Authors     []string
	PublishedAt *time.Time
	SiteName    string
}

// ContextPack is the material handed over to Fluxibri agents. It combines the
// focused snippets with citations and audit metadata.
type ContextPack struct {
	Query       string
	GeneratedAt time.Time
	Snippets    []Snippet
	Citations   []Citation
	Provider    string
	Notes       map[string]string
}

// Researcher orchestrates the full web research pipeline and returns a context
// pack suitable for downstream tools or the LLM.
type Researcher interface {
	Research(ctx context.Context, req QueryRequest) (ContextPack, error)
}

// Archive persists harvested context and exposes a lightweight retrieval API so
// future turns can reuse the material without recontacting upstream providers.
type Archive interface {
	Store(ctx context.Context, query string, pack ContextPack) error
	Search(ctx context.Context, query string, limit int) ([]Document, error)
}

// QueryRequest configures a single web research run.
type QueryRequest struct {
	Query string
	TopK  int
	Tier  string
}

// Options combines the knobs required to run the researcher. The Config layer
// will translate environment variables into this structure.
type Options struct {
	UserAgent             string
	ProviderPriority      []string
	MaxParallelFetches    int
	CacheTTL              time.Duration
	FreshnessDefault      string
	DefaultLang           string
	DefaultCountry        string
	AllowRobotsBypass     bool
	MaxSnippetsPerRequest int
	BraveAPIKey           string
	BraveEndpoint         string
	SearxEndpoint         string
	SearxAPIKey           string
	SearxFallbacks        []string
	DefaultTier           string
	ArchiveTTL            time.Duration
	ArchiveMaxDocs        int
	ArchiveBackends       []string
	ArchiveWarpPath       string
	RerankProvider        string
	RerankEndpoint        string
	DomainAllowlist       []string
	DomainDenylist        []string
	EnablePIIFilter       bool
	EnableModeration      bool
}

// Guardrail filters URLs and extracted content before they are surfaced
// downstream. Returning false signals the caller should drop the item and use
// the reason string for logging or metrics.
type Guardrail interface {
	AllowURL(url string) (bool, string)
	AllowContent(doc Document) (bool, string)
}

// ErrDisallowedByRobots signals that crawling a URL would violate robots.txt
// rules for the active user-agent.
type ErrDisallowedByRobots struct {
	URL       string
	UserAgent string
}

func (e ErrDisallowedByRobots) Error() string {
	return "webresearch: robots disallow " + e.URL + " for user-agent " + e.UserAgent
}

// ProviderStatus summarises the health of an upstream provider so callers can
// degrade gracefully when quotas are exhausted or failures spike.
type ProviderStatus struct {
	Name           string
	Available      bool
	CooldownUntil  time.Time
	ConsecutiveErr int
	LastError      string
}
