// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is an HTTP client for llm-d Gateway API
type Client struct {
	baseURL      string
	httpClient   *http.Client
	streamClient *http.Client
	apiKey       string
}

// ClientOption configures a Client
type ClientOption func(*Client)

// WithHTTPClient sets a custom HTTP client
func WithHTTPClient(client *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = client
		if c.streamClient == nil {
			c.streamClient = cloneHTTPClient(client, 0)
		}
	}
}

// WithStreamingHTTPClient sets the streaming HTTP client (used for SSE).
func WithStreamingHTTPClient(client *http.Client) ClientOption {
	return func(c *Client) {
		c.streamClient = client
	}
}

// WithAPIKey sets an API key for authentication
func WithAPIKey(apiKey string) ClientOption {
	return func(c *Client) {
		c.apiKey = apiKey
	}
}

// NewClient creates a new llm-d Gateway API client
//
// Example:
//
//	client := llmd.NewClient("http://gateway:8000")
//	client := llmd.NewClient("http://gateway:8000", llmd.WithAPIKey("sk-..."))
func NewClient(baseURL string, opts ...ClientOption) *Client {
	c := &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 90 * time.Second, // Default timeout for blocking requests
		},
	}

	for _, opt := range opts {
		opt(c)
	}

	if c.streamClient == nil {
		c.streamClient = cloneHTTPClient(c.httpClient, 0)
	}

	return c
}

func cloneHTTPClient(src *http.Client, timeout time.Duration) *http.Client {
	if src == nil {
		return &http.Client{Timeout: timeout}
	}

	clone := *src
	clone.Timeout = timeout
	return &clone
}

// Completions performs a blocking completion request
//
// Example:
//
//	resp, err := client.Completions(ctx, &llmd.CompletionRequest{
//	    Model:  "meta-llama/Llama-3.2-1B-Instruct",
//	    Prompt: "Hello world",
//	})
//	if err != nil {
//	    return err
//	}
//	fmt.Println(resp.Choices[0].Text)
//
// Returns:
//   - *CompletionResponse: The completion result
//   - error: HTTP error, validation error, or context error
func (c *Client) Completions(ctx context.Context, req *CompletionRequest) (*CompletionResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validate request: %w", err)
	}

	// Force stream=false for blocking mode
	reqCopy := *req
	reqCopy.Stream = false

	body, err := json.Marshal(&reqCopy)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(httpResp.Body)
		return nil, &HTTPError{
			StatusCode: httpResp.StatusCode,
			Status:     httpResp.Status,
			Body:       string(bodyBytes),
		}
	}

	var resp CompletionResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &resp, nil
}

// CompletionsStream performs a streaming completion request
//
// Example:
//
//	stream, err := client.CompletionsStream(ctx, &llmd.CompletionRequest{
//	    Model:  "meta-llama/Llama-3.2-1B-Instruct",
//	    Prompt: "Write a poem",
//	    Stream: true,
//	})
//	if err != nil {
//	    return err
//	}
//	defer stream.Close()
//
//	for {
//	    chunk, err := stream.Recv()
//	    if err == io.EOF {
//	        break
//	    }
//	    if err != nil {
//	        return err
//	    }
//	    fmt.Print(chunk.Choices[0].Text)
//	}
//
// Returns:
//   - *StreamReader[*CompletionStreamChunk]: SSE stream reader
//   - error: HTTP error, validation error, or context error
func (c *Client) CompletionsStream(ctx context.Context, req *CompletionRequest) (*StreamReader[*CompletionStreamChunk], error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validate request: %w", err)
	}

	// Force stream=true for streaming mode
	reqCopy := *req
	reqCopy.Stream = true

	body, err := json.Marshal(&reqCopy)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	httpResp, err := c.streamClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		return nil, &HTTPError{
			StatusCode: httpResp.StatusCode,
			Status:     httpResp.Status,
			Body:       string(bodyBytes),
		}
	}

	return NewStreamReader[*CompletionStreamChunk](httpResp.Body, 300), nil
}

// Models lists available models
//
// Example:
//
//	models, err := client.Models(ctx)
//	if err != nil {
//	    return err
//	}
//	for _, model := range models.Data {
//	    fmt.Println(model.ID)
//	}
//
// Returns:
//   - *ModelsResponse: List of available models
//   - error: HTTP error or context error
func (c *Client) Models(ctx context.Context) (*ModelsResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/models", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(httpResp.Body)
		return nil, &HTTPError{
			StatusCode: httpResp.StatusCode,
			Status:     httpResp.Status,
			Body:       string(bodyBytes),
		}
	}

	var resp ModelsResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &resp, nil
}

// Embeddings computes vector embeddings for the provided input using /v1/embeddings.
//
// Example:
//
//	resp, err := client.Embeddings(ctx, &llmd.EmbeddingRequest{
//	    Model: "sentence-transformers/all-MiniLM-L6-v2",
//	    Input: []string{"hello world"},
//	})
//
// Returns:
//   - *EmbeddingResponse: Embedding vectors and metadata
//   - error: HTTP error, validation error, or context error
func (c *Client) Embeddings(ctx context.Context, req *EmbeddingRequest) (*EmbeddingResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validate request: %w", err)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(httpResp.Body)
		return nil, &HTTPError{
			StatusCode: httpResp.StatusCode,
			Status:     httpResp.Status,
			Body:       string(bodyBytes),
		}
	}

	var resp EmbeddingResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &resp, nil
}
