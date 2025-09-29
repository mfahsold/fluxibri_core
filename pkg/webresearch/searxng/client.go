// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package searxng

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

// HTTPClient captures the subset of http.Client used by the SearxNG client.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client implements webresearch.SearchProvider for SearxNG.
type Client struct {
	Endpoint string
	APIKey   string
	HTTP     HTTPClient
}

// Name returns a human readable provider identifier for diagnostics.
func (c *Client) Name() string { return "searxng" }

// Search queries the configured SearxNG instance.
func (c *Client) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("searxng: query must not be empty")
	}
	if strings.TrimSpace(c.Endpoint) == "" {
		return nil, errors.New("searxng: missing endpoint")
	}
	endpoint, err := urlpkg.Parse(c.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("searxng: parse endpoint: %w", err)
	}
	values := endpoint.Query()
	values.Set("q", query)
	values.Set("format", "json")
	values.Set("safesearch", "1")
	if opts.Count > 0 {
		values.Set("limit", strconv.Itoa(int(opts.Count)))
	}
	if opts.Offset > 0 {
		values.Set("offset", strconv.Itoa(int(opts.Offset)))
	}
	if opts.Lang != "" {
		values.Set("language", opts.Lang)
	}
	if opts.Country != "" {
		values.Set("country", opts.Country)
	}
	endpoint.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("searxng: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.APIKey != "" {
		req.Header.Set("X-API-Key", c.APIKey)
	}

	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searxng: request failed: %w", err)
	}
	defer resp.Body.Close()
	recordSearxQuota(resp.Header)
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("searxng: unexpected status %d", resp.StatusCode)
	}

	var payload response
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("searxng: decode response: %w", err)
	}
	return payload.toResults(), nil
}

type response struct {
	Results []entry `json:"results"`
}

type entry struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Source    string `json:"engine"`
	Published string `json:"published"`
}

func (r response) toResults() []webresearch.SearchResult {
	results := make([]webresearch.SearchResult, 0, len(r.Results))
	for _, item := range r.Results {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		var published *time.Time
		if item.Published != "" {
			if ts, err := time.Parse(time.RFC3339, item.Published); err == nil {
				published = &ts
			}
		}
		results = append(results, webresearch.SearchResult{
			URL:         item.URL,
			Title:       item.Title,
			Snippet:     item.Content,
			Source:      item.Source,
			PublishedAt: published,
		})
	}
	return results
}

func recordSearxQuota(header http.Header) {
	if metrics.WebResearchProviderQuota == nil || header == nil {
		return
	}
	set := func(metric, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			metrics.WebResearchProviderQuota.WithLabelValues("searxng", metric).Set(v)
		}
	}
	set("rate_remaining", header.Get("X-RateLimit-Remaining"))
	set("rate_limit", header.Get("X-RateLimit-Limit"))
	if retry := header.Get("Retry-After"); strings.TrimSpace(retry) != "" {
		if v, err := strconv.ParseFloat(retry, 64); err == nil {
			metrics.WebResearchProviderQuota.WithLabelValues("searxng", "retry_after_seconds").Set(v)
		}
	}
}
