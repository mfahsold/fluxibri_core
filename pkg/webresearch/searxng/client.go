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

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// HTTPClient captures the subset of http.Client used by the SearxNG client.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client implements webresearch.SearchProvider for SearxNG.
type Client struct {
	Endpoint  string
	APIKey    string
	HTTP      HTTPClient
	Fallbacks []string
	// AttemptTimeout bounds each outbound HTTP request when the caller context
	// does not already define a deadline. Defaults to 5s when unset.
	AttemptTimeout time.Duration
}

// Name returns a human readable provider identifier for diagnostics.
func (c *Client) Name() string { return "searxng" }

// Search queries the configured SearxNG instance and transparently falls back
// to secondary endpoints when the primary is unreachable.
func (c *Client) Search(ctx context.Context, query string, opts webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("searxng: query must not be empty")
	}
	endpoints := c.uniqueEndpoints()
	if len(endpoints) == 0 {
		return nil, errors.New("searxng: no endpoints configured")
	}

	attemptTimeout := c.AttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = 5 * time.Second
	}

	var lastErr error
	for idx, endpoint := range endpoints {
		res, err := c.searchEndpoint(ctx, endpoint, query, opts, attemptTimeout)
		if err != nil {
			lastErr = err
			logFields := []any{"provider", "searxng", "endpoint", endpoint, "attempt", idx + 1}
			if err != nil {
				logFields = append(logFields, "error", err.Error())
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				logging.Logger.Sugar().Infow("webresearch searx attempt cancelled", logFields...)
			} else {
				logging.Logger.Sugar().Warnw("webresearch searx attempt failed", logFields...)
			}
			continue
		}
		if idx > 0 {
			logging.Logger.Sugar().Infow("webresearch searx failover succeeded", "provider", "searxng", "endpoint", endpoint, "attempt", idx+1)
		}
		// Cache the successful endpoint so subsequent queries reuse it first.
		c.Endpoint = endpoint
		return res, nil
	}

	if lastErr == nil {
		return nil, errors.New("searxng: all endpoints failed")
	}
	logging.Logger.Sugar().Errorw("webresearch searx exhausted endpoints", "provider", "searxng", "error", lastErr.Error(), "attempts", len(endpoints))
	return nil, fmt.Errorf("searxng: all endpoints failed: %w", lastErr)
}

func (c *Client) uniqueEndpoints() []string {
	list := make([]string, 0, 1+len(c.Fallbacks))
	if s := strings.TrimSpace(c.Endpoint); s != "" {
		list = append(list, s)
	}
	for _, fb := range c.Fallbacks {
		if s := strings.TrimSpace(fb); s != "" {
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(list))
	uniq := make([]string, 0, len(list))
	for _, ep := range list {
		key := strings.ToLower(ep)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		uniq = append(uniq, ep)
	}
	return uniq
}

func (c *Client) searchEndpoint(ctx context.Context, endpoint, query string, opts webresearch.SearchOpts, attemptTimeout time.Duration) ([]webresearch.SearchResult, error) {
	parsed, err := urlpkg.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("searxng: parse endpoint: %w", err)
	}
	values := parsed.Query()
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
	parsed.RawQuery = values.Encode()

	reqCtx, cancel := augmentContext(ctx, attemptTimeout)
	if cancel != nil {
		defer cancel()
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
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

func augmentContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return ctx, nil
	}
	if deadline, ok := ctx.Deadline(); ok {
		attemptDeadline := time.Now().Add(timeout)
		if attemptDeadline.After(deadline) {
			return context.WithDeadline(ctx, deadline)
		}
		return context.WithDeadline(ctx, attemptDeadline)
	}
	return context.WithTimeout(ctx, timeout)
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
