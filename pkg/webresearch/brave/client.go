// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package brave

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	urlpkg "net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// HTTPClient captures the subset of http.Client used by the Brave client.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client implements the webresearch.SearchProvider interface for the Brave Search API.
type Client struct {
	APIKey         string
	BaseURL        string
	HTTPClient     HTTPClient
	DefaultCountry string
	DefaultLang    string
	Freshness      string
}

// Name returns a human readable provider identifier for diagnostics.
func (c *Client) Name() string { return "brave" }

const (
	braveWebPath  = "/res/v1/web/search"
	braveNewsPath = "/res/v1/news/search"
)

// Search queries the Brave API for results matching the provided query.
func (c *Client) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("brave: query must not be empty")
	}
	if c.APIKey == "" {
		return nil, errors.New("brave: missing API key")
	}

	base := c.BaseURL
	if base == "" {
		base = "https://api.search.brave.com"
	}
	path := braveWebPath
	if strings.EqualFold(opts.Vertical, "news") {
		path = braveNewsPath
	}

	endpoint, err := urlpkg.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("brave: parse base url: %w", err)
	}
	endpoint.Path = strings.TrimSuffix(endpoint.Path, "/") + path

	values := endpoint.Query()
	values.Set("q", query)
	if opts.Count > 0 {
		values.Set("count", strconv.Itoa(int(opts.Count)))
	}
	if opts.Offset > 0 {
		values.Set("offset", strconv.Itoa(int(opts.Offset)))
	}
	lang := firstNonEmpty(strings.TrimSpace(opts.Lang), c.DefaultLang)
	if lang != "" {
		values.Set("search_lang", lang)
	}
	country := firstNonEmpty(strings.TrimSpace(opts.Country), c.DefaultCountry)
	if country != "" {
		values.Set("country", country)
	}
	freshness := firstNonEmpty(strings.TrimSpace(opts.Freshness), c.Freshness)
	if freshness != "" {
		values.Set("freshness", freshness)
	}
	endpoint.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("brave: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", c.APIKey)

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("brave: request failed: %w", err)
	}
	defer resp.Body.Close()
	recordBraveQuota(resp.Header)
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("brave: unexpected status %d", resp.StatusCode)
	}

	var payload response
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("brave: decode response: %w", err)
	}
	return payload.toResults(), nil
}

type response struct {
	Web  *resultSection `json:"web"`
	News *resultSection `json:"news"`
}

type resultSection struct {
	Results []entry `json:"results"`
}

type entry struct {
	URL         string         `json:"url"`
	Title       string         `json:"title"`
	Snippet     string         `json:"description"`
	Source      string         `json:"source"`
	PublishedAt string         `json:"published"`
	PageAge     *pageAge       `json:"page_age"`
	Language    string         `json:"language"`
	Meta        map[string]any `json:"meta"`
}

type pageAge struct {
	Published string `json:"published"`
	Modified  string `json:"modified"`
}

func (r response) toResults() []webresearch.SearchResult {
	var section *resultSection
	switch {
	case r.Web != nil:
		section = r.Web
	case r.News != nil:
		section = r.News
	default:
		return nil
	}
	results := make([]webresearch.SearchResult, 0, len(section.Results))
	for _, item := range section.Results {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		var published *time.Time
		if ts := firstNonEmpty(item.PageAge.getPublished(), item.PublishedAt); ts != "" {
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				published = &t
			}
		}
		results = append(results, webresearch.SearchResult{
			URL:         item.URL,
			Title:       item.Title,
			Snippet:     item.Snippet,
			Source:      item.Source,
			PublishedAt: published,
			Score:       0,
		})
	}
	return results
}

func (p *pageAge) getPublished() string {
	if p == nil {
		return ""
	}
	return p.Published
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func recordBraveQuota(header http.Header) {
	if metrics.WebResearchProviderQuota == nil || header == nil {
		return
	}
	set := func(metric, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			metrics.WebResearchProviderQuota.WithLabelValues("brave", metric).Set(v)
		}
	}
	set("subscription_remaining", header.Get("X-Subscription-Remaining"))
	set("subscription_limit", header.Get("X-Subscription-Limit"))
	set("rate_remaining", header.Get("Ratelimit-Remaining"))
	if retry := header.Get("Retry-After"); strings.TrimSpace(retry) != "" {
		if v, err := strconv.ParseFloat(retry, 64); err == nil {
			metrics.WebResearchProviderQuota.WithLabelValues("brave", "retry_after_seconds").Set(v)
		}
	}
}
