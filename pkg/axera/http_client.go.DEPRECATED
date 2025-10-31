package axera

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// StreamingClient handles HTTP streaming from real inference server
// Implements exponential backoff, adaptive timeouts, and error recovery
type StreamingClient struct {
	baseURL       string
	httpClient    *http.Client
	defaultTimeout time.Duration
	retryConfig   RetryConfig
}

// RetryConfig controls retry behavior for transient errors
type RetryConfig struct {
	MaxRetries      int           // Maximum retry attempts
	InitialBackoff  time.Duration // Initial backoff duration
	MaxBackoff      time.Duration // Maximum backoff duration
	BackoffMultiplier float64      // Exponential multiplier
}

// StreamResponse represents a single chunk from the server
type StreamResponse struct {
	Logits   []float32              `json:"logits"`
	Metadata map[string]interface{} `json:"metadata"`
	Error    string                 `json:"error"`
}

// InferenceRequest for streaming to HTTP server
type HTTPInferenceRequest struct {
	Tokens    []int32 `json:"tokens"`
	SequenceID int32  `json:"seq_id"`
	StartPos  int32   `json:"start_pos"`
	VocabSize int32   `json:"vocab_size"`
}

// NewStreamingClient creates a client for real inference server
func NewStreamingClient(baseURL string, defaultTimeout time.Duration) *StreamingClient {
	return &StreamingClient{
		baseURL:       baseURL,
		defaultTimeout: defaultTimeout,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		retryConfig: RetryConfig{
			MaxRetries:         3,
			InitialBackoff:     100 * time.Millisecond,
			MaxBackoff:         5 * time.Second,
			BackoffMultiplier: 2.0,
		},
	}
}

// StreamInference sends a batch of tokens and returns logits via channel
// Implements streaming with retry logic and timeout adaptation
func (sc *StreamingClient) StreamInference(ctx context.Context, batch *NPUBatch, serverURL string) ([]float32, error) {
	if batch == nil || len(batch.Tokens) == 0 {
		return nil, fmt.Errorf("streaming_client: invalid batch: %w", NewAxeraError("empty tokens"))
	}

	// Calculate adaptive timeout based on batch size
	// Estimate: ~50-100ms per token + 500ms overhead
	tokenTimeEstimate := time.Duration(len(batch.Tokens)) * 100 * time.Millisecond
	adaptiveTimeout := 500*time.Millisecond + tokenTimeEstimate
	if adaptiveTimeout > sc.defaultTimeout {
		adaptiveTimeout = sc.defaultTimeout
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, adaptiveTimeout)
	defer cancel()

	// Prepare request
	reqPayload := HTTPInferenceRequest{
		Tokens:     batch.Tokens,
		SequenceID: batch.SequenceID,
		StartPos:   batch.StartPos,
		VocabSize:  32000, // Mistral-7B
	}

	jsonData, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("streaming_client: marshal request: %w", err)
	}

	// Retry loop with exponential backoff
	var lastErr error
	for attempt := 0; attempt <= sc.retryConfig.MaxRetries; attempt++ {
		// Apply backoff before retry (not before first attempt)
		if attempt > 0 {
			backoff := sc.calculateBackoff(attempt)
			select {
			case <-time.After(backoff):
				// Continue to retry
			case <-ctx.Done():
				return nil, fmt.Errorf("streaming_client: context cancelled: %w", ctx.Err())
			}
		}

		// Send request
		resp, err := sc.sendRequest(ctx, serverURL, jsonData)
		if err != nil {
			lastErr = err
			// Check if error is transient (retryable)
			if !isTransientError(err) {
				return nil, err
			}
			continue
		}

		// Parse response
		logits, parseErr := sc.parseResponse(resp)
		resp.Body.Close()

		if parseErr != nil {
			lastErr = parseErr
			if !isTransientError(parseErr) {
				return nil, parseErr
			}
			continue
		}

		// Success
		return logits, nil
	}

	// All retries exhausted
	return nil, fmt.Errorf("streaming_client: max retries exceeded: %w", lastErr)
}

// sendRequest sends HTTP POST and handles response codes
func (sc *StreamingClient) sendRequest(ctx context.Context, serverURL string, jsonData []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", serverURL+"/api/infer", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("streaming_client: create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := sc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("streaming_client: request failed: %w", err)
	}

	// Check status code
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		// Classify error for retry logic
		if resp.StatusCode >= 500 || resp.StatusCode == 408 || resp.StatusCode == 429 {
			return nil, fmt.Errorf("streaming_client: transient error (%d): %s", resp.StatusCode, string(body))
		}

		return nil, fmt.Errorf("streaming_client: server error (%d): %s", resp.StatusCode, string(body))
	}

	return resp, nil
}

// parseResponse parses JSON response and extracts logits
func (sc *StreamingClient) parseResponse(resp *http.Response) ([]float32, error) {
	defer resp.Body.Close()

	// Read all body first
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("streaming_client: read response body: %w", err)
	}

	if len(body) == 0 {
		return nil, fmt.Errorf("streaming_client: empty response body: %w", NewAxeraError("no output"))
	}

	// Parse JSON
	var streamResp StreamResponse
	if err := json.Unmarshal(body, &streamResp); err != nil {
		return nil, fmt.Errorf("streaming_client: unmarshal response: %w", err)
	}

	// Check for error in response
	if streamResp.Error != "" {
		// Determine if error is transient
		if strings.Contains(streamResp.Error, "timeout") || strings.Contains(streamResp.Error, "unavailable") {
			return nil, fmt.Errorf("streaming_client: transient error from server: %s", streamResp.Error)
		}
		return nil, fmt.Errorf("streaming_client: server error: %s", streamResp.Error)
	}

	// Validate logits
	if len(streamResp.Logits) == 0 {
		return nil, fmt.Errorf("streaming_client: empty logits in response: %w", NewAxeraError("no output"))
	}

	// Basic sanity check: logits should be reasonable floats
	for i, logit := range streamResp.Logits {
		if math.IsNaN(float64(logit)) || math.IsInf(float64(logit), 0) {
			return nil, fmt.Errorf("streaming_client: invalid logit at index %d: %f", i, logit)
		}
	}

	return streamResp.Logits, nil
}

// calculateBackoff calculates exponential backoff duration
func (sc *StreamingClient) calculateBackoff(attempt int) time.Duration {
	backoff := time.Duration(float64(sc.retryConfig.InitialBackoff) * math.Pow(sc.retryConfig.BackoffMultiplier, float64(attempt-1)))
	if backoff > sc.retryConfig.MaxBackoff {
		backoff = sc.retryConfig.MaxBackoff
	}
	return backoff
}

// isTransientError determines if an error is retryable
func isTransientError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())

	// Transient error patterns
	transientPatterns := []string{
		"timeout",
		"connection refused",
		"connection reset",
		"temporary failure",
		"unavailable",
		"service unavailable",
		"502",
		"503",
		"504",
		"transient",
		"try again",
	}

	for _, pattern := range transientPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}

// HealthCheck verifies the server is responding
func (sc *StreamingClient) HealthCheck(ctx context.Context, serverURL string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", serverURL+"/health", nil)
	if err != nil {
		return fmt.Errorf("streaming_client: health check request: %w", err)
	}

	resp, err := sc.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("streaming_client: health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("streaming_client: health check failed (%d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// InferenceMode determines which inference path to use
type InferenceMode string

const (
	InferenceModeMock InferenceMode = "MOCK"
	InferenceModeReal InferenceMode = "REAL"
	InferenceModeAuto InferenceMode = "AUTO" // Default: try real, fallback to mock
)

// ParseInferenceMode parses environment variable
func ParseInferenceMode(modeStr string) InferenceMode {
	switch strings.ToUpper(strings.TrimSpace(modeStr)) {
	case "MOCK":
		return InferenceModeMock
	case "REAL":
		return InferenceModeReal
	default:
		return InferenceModeAuto
	}
}
