// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package searxng

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// ClientConfig holds configuration for SearxNG client
type ClientConfig struct {
	BaseURL         string        // SearxNG instance URL
	APIKey          string        // Optional API key
	Timeout         time.Duration // Request timeout
	RetryAttempts   int           // Number of retry attempts
	RetryDelay      time.Duration // Delay between retries
	RateLimit       time.Duration // Minimum delay between requests
	MaxResults      int           // Maximum results per query
	DefaultLanguage string        // Default search language
	DefaultCountry  string        // Default country code
	UserAgent       string        // User agent string
}

// DefaultClientConfig returns sensible defaults for SearxNG client
func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		BaseURL:         "https://searx.work",
		Timeout:         10 * time.Second,
		RetryAttempts:   3,
		RetryDelay:      time.Second,
		RateLimit:       100 * time.Millisecond,
		MaxResults:      20,
		DefaultLanguage: "en",
		DefaultCountry:  "US",
		UserAgent:       "FluxibriWebResearch/1.0 (+https://fluxibri.ai)",
	}
}

// Client implements a robust SearxNG API client with rate limiting and retries
type Client struct {
	config      ClientConfig
	httpClient  *http.Client
	lastRequest time.Time
}

// NewClient creates a new SearxNG client
func NewClient(config ClientConfig) *Client {
	return &Client{
		config: config,
		httpClient: &http.Client{
			Timeout: config.Timeout,
		},
	}
}

// SearchResult represents a single search result
type SearchResult struct {
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	Content     string  `json:"content"`
	Category    string  `json:"category"`
	Engine      string  `json:"engine"`
	Score       float64 `json:"score"`
	PublishedAt string  `json:"publishedDate"`
}

// SearchResponse represents the API response from SearxNG
type SearchResponse struct {
	Query           string         `json:"query"`
	Results         []SearchResult `json:"results"`
	Suggestions     []string       `json:"suggestions"`
	Answers         []string       `json:"answers"`
	Infoboxes       []interface{}  `json:"infoboxes"`
	NumberOfResults int            `json:"number_of_results"`
}

// Search performs a search query with retry logic and rate limiting
func (c *Client) Search(ctx context.Context, query string, options SearchOptions) (*SearchResponse, error) {
	// Apply rate limiting
	if time.Since(c.lastRequest) < c.config.RateLimit {
		time.Sleep(c.config.RateLimit - time.Since(c.lastRequest))
	}

	var lastErr error
	for attempt := 0; attempt < c.config.RetryAttempts; attempt++ {
		// Check if context is cancelled
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		resp, err := c.doSearch(ctx, query, options)
		if err == nil {
			c.lastRequest = time.Now()
			return resp, nil
		}

		lastErr = err
		logging.Logger.Sugar().Warnw("SearxNG search attempt failed",
			"attempt", attempt+1,
			"max_attempts", c.config.RetryAttempts,
			"error", err,
		)

		// Wait before retry (except on last attempt)
		if attempt < c.config.RetryAttempts-1 {
			time.Sleep(c.config.RetryDelay)
		}
	}

	return nil, fmt.Errorf("search failed after %d attempts: %w", c.config.RetryAttempts, lastErr)
}

// doSearch performs a single search request
func (c *Client) doSearch(ctx context.Context, query string, options SearchOptions) (*SearchResponse, error) {
	// Build search URL
	searchURL := c.buildSearchURL(query, options)

	// Create request
	req, err := http.NewRequestWithContext(ctx, "GET", searchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("User-Agent", c.config.UserAgent)
	if c.config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.config.APIKey)
	}

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Check status code
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("search failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var searchResp SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Validate response
	if searchResp.Query == "" {
		return nil, fmt.Errorf("invalid response: missing query")
	}

	logging.Logger.Sugar().Debugw("SearxNG search completed",
		"query", query,
		"results", len(searchResp.Results),
		"suggestions", len(searchResp.Suggestions),
		"answers", len(searchResp.Answers),
	)

	return &searchResp, nil
}

// SearchOptions configures search parameters
type SearchOptions struct {
	Language   string // Search language (e.g., "en", "de")
	Country    string // Country code (e.g., "US", "DE")
	Category   string // Search category (e.g., "general", "science")
	TimeRange  string // Time range (e.g., "month", "week", "day")
	Page       int    // Page number (1-based)
	Format     string // Response format ("json" or "html")
	SafeSearch int    // Safe search level (0-2)
}

// buildSearchURL constructs the search URL with parameters
func (c *Client) buildSearchURL(query string, options SearchOptions) string {
	baseURL := strings.TrimSuffix(c.config.BaseURL, "/")
	searchURL := fmt.Sprintf("%s/search", baseURL)

	// Build query parameters
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")

	// Apply options with defaults
	if options.Language != "" {
		params.Set("language", options.Language)
	} else if c.config.DefaultLanguage != "" {
		params.Set("language", c.config.DefaultLanguage)
	}

	if options.Country != "" {
		params.Set("country", options.Country)
	} else if c.config.DefaultCountry != "" {
		params.Set("country", c.config.DefaultCountry)
	}

	if options.Category != "" {
		params.Set("category", options.Category)
	}

	if options.TimeRange != "" {
		params.Set("time_range", options.TimeRange)
	}

	if options.Page > 0 {
		params.Set("pageno", strconv.Itoa(options.Page))
	}

	if options.SafeSearch >= 0 && options.SafeSearch <= 2 {
		params.Set("safesearch", strconv.Itoa(options.SafeSearch))
	} else {
		params.Set("safesearch", "1") // Default to moderate safe search
	}

	// Add any additional parameters
	if options.Format != "" {
		params.Set("format", options.Format)
	}

	// Encode the URL
	searchURL += "?" + params.Encode()

	logging.Logger.Sugar().Debugw("Built SearxNG search URL",
		"query", query,
		"url", searchURL,
	)

	return searchURL
}

// Health checks the health of the SearxNG instance
func (c *Client) Health(ctx context.Context) error {
	// Perform a simple search to test connectivity
	_, err := c.Search(ctx, "test", SearchOptions{
		Format: "json",
	})
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	return nil
}

// GetStats returns client statistics
func (c *Client) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"base_url":        c.config.BaseURL,
		"timeout":         c.config.Timeout.String(),
		"retry_attempts":  c.config.RetryAttempts,
		"rate_limit":      c.config.RateLimit.String(),
		"last_request":    c.lastRequest.Format(time.RFC3339),
		"time_since_last": time.Since(c.lastRequest).String(),
	}
}
