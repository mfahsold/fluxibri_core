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

	// Enhanced logging: Log configuration state
	logging.Logger.Sugar().Infow("🔍 [SEARXNG_SEARCH] Starting SearxNG search",
		"query", query,
		"primary_endpoint", c.Endpoint,
		"fallback_count", len(c.Fallbacks),
		"total_endpoints", len(endpoints),
		"endpoints", endpoints,
		"api_key_set", c.APIKey != "",
		"count", opts.Count,
	)

	if len(endpoints) == 0 {
		logging.Logger.Sugar().Errorw("❌ [SEARXNG_SEARCH] No endpoints configured",
			"primary_endpoint", c.Endpoint,
			"fallbacks", c.Fallbacks,
		)
		return nil, errors.New("searxng: no endpoints configured")
	}

	attemptTimeout := c.AttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = 5 * time.Second
	}

	var lastErr error
	for idx, endpoint := range endpoints {
		logging.Logger.Sugar().Infow("🌐 [SEARXNG_ATTEMPT] Trying endpoint",
			"endpoint", endpoint,
			"attempt", idx+1,
			"total_attempts", len(endpoints),
			"query_preview", query[:min(50, len(query))],
		)

		res, err := c.searchEndpoint(ctx, endpoint, query, opts, attemptTimeout)
		if err != nil {
			lastErr = err
			logFields := []any{"provider", "searxng", "endpoint", endpoint, "attempt", idx + 1}
			if err != nil {
				logFields = append(logFields, "error", err.Error())
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				logging.Logger.Sugar().Infow("⏱️ [SEARXNG_ATTEMPT] Attempt cancelled/timeout", logFields...)
			} else {
				logging.Logger.Sugar().Warnw("⚠️ [SEARXNG_ATTEMPT] Attempt failed", logFields...)
			}
			continue
		}

		// Success!
		logging.Logger.Sugar().Infow("✅ [SEARXNG_SUCCESS] Search succeeded",
			"endpoint", endpoint,
			"attempt", idx+1,
			"results_count", len(res),
			"failover", idx > 0,
		)

		if idx > 0 {
			logging.Logger.Sugar().Infow("🔄 [SEARXNG_FAILOVER] Failover succeeded", "provider", "searxng", "endpoint", endpoint, "attempt", idx+1)
		}
		// Cache the successful endpoint so subsequent queries reuse it first.
		c.Endpoint = endpoint
		return res, nil
	}

	if lastErr == nil {
		return nil, errors.New("searxng: all endpoints failed")
	}
	logging.Logger.Sugar().Errorw("❌ [SEARXNG_EXHAUSTED] All endpoints failed",
		"provider", "searxng",
		"error", lastErr.Error(),
		"attempts", len(endpoints),
		"endpoints", endpoints,
	)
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
	logging.Logger.Sugar().Infow("🔗 [SEARXNG_HTTP] Building request",
		"endpoint", endpoint,
		"query_length", len(query),
		"timeout", attemptTimeout.String(),
	)

	parsed, err := urlpkg.Parse(endpoint)
	if err != nil {
		logging.Logger.Sugar().Errorw("❌ [SEARXNG_HTTP] Failed to parse endpoint",
			"endpoint", endpoint,
			"error", err.Error(),
		)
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

	finalURL := parsed.String()
	logging.Logger.Sugar().Infow("📤 [SEARXNG_HTTP] Sending HTTP request",
		"url", finalURL,
		"method", "GET",
		"has_api_key", c.APIKey != "",
		"timeout", attemptTimeout.String(),
	)

	reqCtx, cancel := augmentContext(ctx, attemptTimeout)
	if cancel != nil {
		defer cancel()
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, finalURL, nil)
	if err != nil {
		logging.Logger.Sugar().Errorw("❌ [SEARXNG_HTTP] Failed to build HTTP request",
			"url", finalURL,
			"error", err.Error(),
		)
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

	logging.Logger.Sugar().Infow("⏳ [SEARXNG_HTTP] Executing HTTP request...",
		"url", finalURL,
	)

	resp, err := client.Do(req)
	if err != nil {
		logging.Logger.Sugar().Errorw("❌ [SEARXNG_HTTP] HTTP request failed",
			"url", finalURL,
			"error", err.Error(),
			"error_type", fmt.Sprintf("%T", err),
		)
		return nil, fmt.Errorf("searxng: request failed: %w", err)
	}
	defer resp.Body.Close()

	logging.Logger.Sugar().Infow("📥 [SEARXNG_HTTP] Received HTTP response",
		"url", finalURL,
		"status_code", resp.StatusCode,
		"status", resp.Status,
		"content_type", resp.Header.Get("Content-Type"),
		"content_length", resp.Header.Get("Content-Length"),
	)

	recordSearxQuota(resp.Header)
	if resp.StatusCode >= http.StatusBadRequest {
		logging.Logger.Sugar().Warnw("⚠️ [SEARXNG_HTTP] Bad HTTP status",
			"url", finalURL,
			"status_code", resp.StatusCode,
			"status", resp.Status,
		)
		return nil, fmt.Errorf("searxng: unexpected status %d", resp.StatusCode)
	}

	var payload response
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		logging.Logger.Sugar().Errorw("❌ [SEARXNG_HTTP] Failed to decode JSON response",
			"url", finalURL,
			"error", err.Error(),
		)
		return nil, fmt.Errorf("searxng: decode response: %w", err)
	}

	results := payload.toResults()
	logging.Logger.Sugar().Infow("✅ [SEARXNG_HTTP] Successfully parsed response",
		"url", finalURL,
		"results_count", len(results),
	)

	return results, nil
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
