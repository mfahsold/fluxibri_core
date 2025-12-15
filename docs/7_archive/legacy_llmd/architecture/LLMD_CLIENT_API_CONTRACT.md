---
title: "llm-d Client API Contract (Legacy)"
summary: Original client contract for the retired llm-d gateway; kept for archaeology while KubeAI powers production.
updated: 2025-11-11
---

> **Legacy Notice (2025-11-11):** Fluxibri now routes production
> inference through the **KubeAI gateway** (see
> `docs/4_explanation/architecture/ARCHITECTURE_CURRENT.md`). This document
> is preserved only for reference. For a complete list of legacy llm-d
> materials, consult `docs/7_archive/legacy_llmd/README.md`.

# llm-d Client API Contract

**Package**: `pkg/llmd/`

**Purpose**: HTTP client for llm-d Gateway API with SSE streaming
support

**Design Principles**: - Type-safe interface (no `interface{}` in public
API) - Context-aware (cancellation, timeouts) - Generic streaming
(reusable `StreamReader[T]`) - Error propagation (wrap errors with
context)

------------------------------------------------------------------------

# # 1. Public API Surface

# ## Client Struct

``` go
package llmd

import (
    "context"
    "net/http"
    "time"
)

// Client is an HTTP client for llm-d Gateway API
type Client struct {
    baseURL    string
    httpClient *http.Client
    apiKey     string // Optional, for future auth
}

// NewClient creates a new llm-d client
//
// Example:
//   client := llmd.NewClient("http://llm-d-gateway.llm-d-system.svc:80")
func NewClient(baseURL string, opts ...ClientOption) *Client

// ClientOption configures the client
type ClientOption func(*Client)

// WithHTTPClient sets a custom HTTP client
//
// Example:
//   client := llmd.NewClient(url, llmd.WithHTTPClient(&http.Client{
//       Timeout: 60 * time.Second,
//   }))
func WithHTTPClient(httpClient *http.Client) ClientOption

// WithAPIKey sets an API key for authentication
//
// Example:
//   client := llmd.NewClient(url, llmd.WithAPIKey("sk-..."))
func WithAPIKey(apiKey string) ClientOption
```

# ## Blocking Completion

``` go
// Completions sends a completion request and waits for the full response
//
// This is a blocking call. For streaming, use CompletionsStream.
//
// Example:
//   resp, err := client.Completions(ctx, &llmd.CompletionRequest{
//       Model:       "meta-llama/Llama-3.2-1B-Instruct",
//       Prompt:      "Hello world",
//       MaxTokens:   100,
//       Temperature: 0.7,
//   })
//   if err != nil {
//       return fmt.Errorf("completion: %w", err)
//   }
//   fmt.Println(resp.Choices[0].Text)
//
// Errors:
//   - context.DeadlineExceeded: Request timeout
//   - context.Canceled: Request canceled
//   - ErrHTTPError: HTTP error response (check StatusCode)
func (c *Client) Completions(
    ctx context.Context,
    req *CompletionRequest,
) (*CompletionResponse, error)
```

# ## Streaming Completion

``` go
// CompletionsStream sends a completion request and returns a stream reader
//
// The caller must call stream.Close() when done to release resources.
//
// Example:
//   stream, err := client.CompletionsStream(ctx, &llmd.CompletionRequest{
//       Model:       "meta-llama/Llama-3.2-1B-Instruct",
//       Prompt:      "Write a poem",
//       MaxTokens:   200,
//       Temperature: 0.8,
//       Stream:      true, // Must be true
//   })
//   if err != nil {
//       return fmt.Errorf("stream init: %w", err)
//   }
//   defer stream.Close()
//
//   for {
//       chunk, err := stream.Recv()
//       if err == io.EOF {
//           break
//       }
//       if err != nil {
//           return fmt.Errorf("stream recv: %w", err)
//       }
//       fmt.Print(chunk.Choices[0].Text)
//   }
//
// Errors:
//   - context.DeadlineExceeded: Stream timeout
//   - io.EOF: Stream finished normally
//   - ErrTooManyEmptyStreamMessages: Malformed stream (>300 empty lines)
func (c *Client) CompletionsStream(
    ctx context.Context,
    req *CompletionRequest,
) (*StreamReader[*CompletionStreamChunk], error)
```

# ## Model Listing

``` go
// Models lists available models
//
// Example:
//   models, err := client.Models(ctx)
//   if err != nil {
//       return fmt.Errorf("models: %w", err)
//   }
//   for _, model := range models.Data {
//       fmt.Println(model.ID)
//   }
func (c *Client) Models(ctx context.Context) (*ModelsResponse, error)
```

------------------------------------------------------------------------

# # 2. Request Types

# ## CompletionRequest

``` go
// CompletionRequest is a request for text completion
type CompletionRequest struct {
    // Model is the model ID (e.g., "meta-llama/Llama-3.2-1B-Instruct")
    Model string `json:"model"`

    // Prompt is the input text
    Prompt string `json:"prompt"`

    // MaxTokens is the maximum number of tokens to generate
    // Default: 100
    MaxTokens int `json:"max_tokens,omitempty"`

    // Temperature controls randomness (0.0 = deterministic, 2.0 = creative)
    // Default: 1.0
    Temperature float64 `json:"temperature,omitempty"`

    // TopP controls nucleus sampling (0.0-1.0)
    // Default: 1.0
    TopP float64 `json:"top_p,omitempty"`

    // Stop sequences (up to 4)
    Stop []string `json:"stop,omitempty"`

    // Stream enables server-sent events
    // Default: false
    Stream bool `json:"stream,omitempty"`

    // User identifier for abuse monitoring
    User string `json:"user,omitempty"`
}

// Validate checks if the request is valid
//
// Errors:
//   - ErrEmptyModel: Model is required
//   - ErrEmptyPrompt: Prompt is required
//   - ErrInvalidTemperature: Temperature must be 0.0-2.0
//   - ErrInvalidTopP: TopP must be 0.0-1.0
func (r *CompletionRequest) Validate() error
```

------------------------------------------------------------------------

# # 3. Response Types

# ## CompletionResponse (Blocking)

``` go
// CompletionResponse is a response from /v1/completions
type CompletionResponse struct {
    // ID is a unique identifier for this completion
    ID string `json:"id"`

    // Object is always "text_completion"
    Object string `json:"object"`

    // Created is the Unix timestamp
    Created int64 `json:"created"`

    // Model is the model that generated the response
    Model string `json:"model"`

    // Choices contains the generated text
    Choices []CompletionChoice `json:"choices"`

    // Usage contains token counts
    Usage *CompletionUsage `json:"usage,omitempty"`
}

// CompletionChoice is a single completion choice
type CompletionChoice struct {
    // Text is the generated text
    Text string `json:"text"`

    // Index is the choice index (0-based)
    Index int `json:"index"`

    // FinishReason is why generation stopped
    // Values: "stop", "length", "content_filter", "null"
    FinishReason string `json:"finish_reason"`

    // LogProbs contains token probabilities (if requested)
    LogProbs *CompletionLogProbs `json:"logprobs,omitempty"`
}

// CompletionUsage contains token counts
type CompletionUsage struct {
    PromptTokens     int `json:"prompt_tokens"`
    CompletionTokens int `json:"completion_tokens"`
    TotalTokens      int `json:"total_tokens"`
}

// CompletionLogProbs contains token probabilities
type CompletionLogProbs struct {
    Tokens        []string             `json:"tokens"`
    TokenLogProbs []float64            `json:"token_logprobs"`
    TopLogProbs   []map[string]float64 `json:"top_logprobs"`
    TextOffset    []int                `json:"text_offset"`
}
```

# ## CompletionStreamChunk (Streaming)

``` go
// CompletionStreamChunk is a single SSE chunk from streaming completion
type CompletionStreamChunk struct {
    // ID is a unique identifier for this completion
    ID string `json:"id"`

    // Object is always "text_completion"
    Object string `json:"object"`

    // Created is the Unix timestamp
    Created int64 `json:"created"`

    // Model is the model that generated the response
    Model string `json:"model"`

    // Choices contains the delta text
    Choices []CompletionStreamChoice `json:"choices"`
}

// CompletionStreamChoice is a single streaming choice
type CompletionStreamChoice struct {
    // Text is the delta text (new tokens since last chunk)
    Text string `json:"text"`

    // Index is the choice index (0-based)
    Index int `json:"index"`

    // FinishReason is why generation stopped (only in last chunk)
    // Values: "stop", "length", "content_filter", null
    FinishReason *string `json:"finish_reason"`
}
```

# ## ModelsResponse

``` go
// ModelsResponse is a response from /v1/models
type ModelsResponse struct {
    // Object is always "list"
    Object string `json:"object"`

    // Data contains the model list
    Data []Model `json:"data"`
}

// Model represents a single model
type Model struct {
    // ID is the model identifier
    ID string `json:"id"`

    // Object is always "model"
    Object string `json:"object"`

    // Created is the Unix timestamp
    Created int64 `json:"created"`

    // OwnedBy is the organization that owns the model
    OwnedBy string `json:"owned_by"`
}
```

------------------------------------------------------------------------

# # 4. Stream Reader

# ## StreamReader Type

``` go
// StreamReader reads SSE chunks from a streaming response
//
// Generic type parameter T must be a pointer to a streamable type
// (e.g., *CompletionStreamChunk)
type StreamReader[T streamable] struct {
    reader             *bufio.Reader
    response           *http.Response
    emptyMessagesLimit uint
    isFinished         bool
}

// streamable constrains the generic type parameter
//
// Only pointer types are allowed to avoid copying large structs
type streamable interface {
    *CompletionStreamChunk
}

// Recv reads the next chunk from the stream
//
// Returns io.EOF when the stream is finished normally.
//
// Example:
//   for {
//       chunk, err := stream.Recv()
//       if err == io.EOF {
//           break
//       }
//       if err != nil {
//           return err
//       }
//       // Process chunk
//   }
//
// Errors:
//   - io.EOF: Stream finished (normal)
//   - context.DeadlineExceeded: Stream timeout
//   - ErrTooManyEmptyStreamMessages: >300 empty lines (malformed stream)
//   - JSON unmarshal errors: Malformed chunk
func (s *StreamReader[T]) Recv() (T, error)

// Close releases resources
//
// Always call Close() when done to avoid resource leaks.
//
// Example:
//   stream, err := client.CompletionsStream(ctx, req)
//   if err != nil {
//       return err
//   }
//   defer stream.Close()
func (s *StreamReader[T]) Close() error
```

------------------------------------------------------------------------

# # 5. Error Types

# ## Error Constants

``` go
var (
    // ErrEmptyModel is returned when Model is empty
    ErrEmptyModel = errors.New("llmd: model is required")

    // ErrEmptyPrompt is returned when Prompt is empty
    ErrEmptyPrompt = errors.New("llmd: prompt is required")

    // ErrInvalidTemperature is returned when Temperature is out of range
    ErrInvalidTemperature = errors.New("llmd: temperature must be 0.0-2.0")

    // ErrInvalidTopP is returned when TopP is out of range
    ErrInvalidTopP = errors.New("llmd: top_p must be 0.0-1.0")

    // ErrTooManyEmptyStreamMessages is returned when stream has >300 empty lines
    ErrTooManyEmptyStreamMessages = errors.New("llmd: stream had too many empty messages")

    // ErrStreamAlreadyClosed is returned when Recv() is called on closed stream
    ErrStreamAlreadyClosed = errors.New("llmd: stream already closed")
)
```

# ## HTTPError

``` go
// HTTPError represents an HTTP error response
type HTTPError struct {
    StatusCode int
    Body       string
}

func (e *HTTPError) Error() string {
    return fmt.Sprintf("llmd: HTTP %d: %s", e.StatusCode, e.Body)
}

// IsHTTPError checks if an error is an HTTPError
//
// Example:
//   if llmd.IsHTTPError(err, 401) {
//       return fmt.Errorf("authentication failed: %w", err)
//   }
func IsHTTPError(err error, statusCode int) bool
```

------------------------------------------------------------------------

# # 6. Usage Examples

# ## Example 1: Blocking Completion

``` go
package main

import (
    "context"
    "fmt"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func main() {
    // Create client
    client := llmd.NewClient("http://llm-d-gateway.llm-d-system.svc:80")

    // Create request
    req := &llmd.CompletionRequest{
        Model:       "meta-llama/Llama-3.2-1B-Instruct",
        Prompt:      "Explain quantum computing in one sentence.",
        MaxTokens:   100,
        Temperature: 0.7,
    }

    // Validate request
    if err := req.Validate(); err != nil {
        panic(err)
    }

    // Send request with timeout
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    resp, err := client.Completions(ctx, req)
    if err != nil {
        panic(err)
    }

    // Print response
    fmt.Println(resp.Choices[0].Text)
}
```

# ## Example 2: Streaming Completion

``` go
package main

import (
    "context"
    "fmt"
    "io"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func main() {
    // Create client
    client := llmd.NewClient("http://llm-d-gateway.llm-d-system.svc:80")

    // Create request
    req := &llmd.CompletionRequest{
        Model:       "meta-llama/Llama-3.2-1B-Instruct",
        Prompt:      "Write a haiku about programming.",
        MaxTokens:   50,
        Temperature: 0.8,
        Stream:      true, // Enable streaming
    }

    // Send request with timeout
    ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
    defer cancel()

    stream, err := client.CompletionsStream(ctx, req)
    if err != nil {
        panic(err)
    }
    defer stream.Close()

    // Read stream
    for {
        chunk, err := stream.Recv()
        if err == io.EOF {
            fmt.Println("\n[Stream finished]")
            break
        }
        if err != nil {
            panic(err)
        }

        // Print delta text
        if len(chunk.Choices) > 0 {
            fmt.Print(chunk.Choices[0].Text)
        }
    }
}
```

# ## Example 3: Error Handling

``` go
package main

import (
    "context"
    "errors"
    "fmt"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func completeWithRetry(client *llmd.Client, req *llmd.CompletionRequest) error {
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    resp, err := client.Completions(ctx, req)
    if err != nil {
        // Check for timeout
        if errors.Is(err, context.DeadlineExceeded) {
            return fmt.Errorf("request timed out after 30s: %w", err)
        }

        // Check for HTTP errors
        if llmd.IsHTTPError(err, 401) {
            return fmt.Errorf("authentication failed: %w", err)
        }
        if llmd.IsHTTPError(err, 500) {
            return fmt.Errorf("server error (retryable): %w", err)
        }

        // Unknown error
        return fmt.Errorf("completion failed: %w", err)
    }

    fmt.Println(resp.Choices[0].Text)
    return nil
}
```

# ## Example 4: Tier Routing (Orchestrator Integration)

``` go
package orchestrator

import (
    "context"
    "fmt"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

type TierType int

const (
    TierMicro TierType = iota
    TierSmall
    TierBig
)

func (o *Orchestrator) modelForTier(tier TierType) string {
    switch tier {
    case TierMicro:
        return "meta-llama/Llama-3.2-1B-Instruct"
    case TierSmall:
        return "meta-llama/Llama-3.1-8B-Instruct"
    case TierBig:
        return "meta-llama/Llama-3.1-70B-Instruct"
    default:
        return "meta-llama/Llama-3.1-8B-Instruct" // Fallback
    }
}

func (o *Orchestrator) GenerateWithTier(ctx context.Context, prompt string, tier TierType) (string, error) {
    req := &llmd.CompletionRequest{
        Model:       o.modelForTier(tier),
        Prompt:      prompt,
        MaxTokens:   500,
        Temperature: 0.7,
    }

    resp, err := o.llmdClient.Completions(ctx, req)
    if err != nil {
        return "", fmt.Errorf("generate tier=%v: %w", tier, err)
    }

    return resp.Choices[0].Text, nil
}
```

------------------------------------------------------------------------

# # 7. Testing Strategy

# ## Unit Tests (pkg/llmd/)

**File**: `pkg/llmd/client_test.go`

``` go
package llmd_test

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func TestCompletions_Success(t *testing.T) {
    // Mock server
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(200)
        w.Write([]byte(`{
            "id": "cmpl-123",
            "object": "text_completion",
            "created": 1698765432,
            "model": "meta-llama/Llama-3.2-1B-Instruct",
            "choices": [{
                "text": "Hello world",
                "index": 0,
                "finish_reason": "stop"
            }]
        }`))
    }))
    defer server.Close()

    // Create client
    client := llmd.NewClient(server.URL)

    // Send request
    resp, err := client.Completions(context.Background(), &llmd.CompletionRequest{
        Model:  "meta-llama/Llama-3.2-1B-Instruct",
        Prompt: "Hi",
    })

    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }

    if resp.Choices[0].Text != "Hello world" {
        t.Errorf("got %q, want %q", resp.Choices[0].Text, "Hello world")
    }
}
```

**File**: `pkg/llmd/stream_test.go`

``` go
package llmd_test

import (
    "context"
    "io"
    "net/http"
    "net/http/httptest"
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func TestCompletionsStream_Success(t *testing.T) {
    // Mock SSE server
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/event-stream")
        w.WriteHeader(200)

        // Write SSE chunks
        w.Write([]byte(`data: {"id":"cmpl-1","object":"text_completion","created":1698765432,"model":"meta-llama/Llama-3.2-1B-Instruct","choices":[{"text":"Hello","index":0,"finish_reason":null}]}` + "\n\n"))
        w.Write([]byte(`data: {"id":"cmpl-1","object":"text_completion","created":1698765432,"model":"meta-llama/Llama-3.2-1B-Instruct","choices":[{"text":" world","index":0,"finish_reason":"stop"}]}` + "\n\n"))
        w.Write([]byte(`data: [DONE]` + "\n\n"))
    }))
    defer server.Close()

    // Create client
    client := llmd.NewClient(server.URL)

    // Send streaming request
    stream, err := client.CompletionsStream(context.Background(), &llmd.CompletionRequest{
        Model:  "meta-llama/Llama-3.2-1B-Instruct",
        Prompt: "Hi",
        Stream: true,
    })
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    defer stream.Close()

    // Read chunks
    var chunks []string
    for {
        chunk, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            t.Fatalf("unexpected error: %v", err)
        }
        chunks = append(chunks, chunk.Choices[0].Text)
    }

    // Verify
    if len(chunks) != 2 {
        t.Errorf("got %d chunks, want 2", len(chunks))
    }
    if chunks[0] != "Hello" {
        t.Errorf("chunk 0: got %q, want %q", chunks[0], "Hello")
    }
    if chunks[1] != " world" {
        t.Errorf("chunk 1: got %q, want %q", chunks[1], " world")
    }
}
```

# ## Integration Tests (tests/llmd_integration_test.go)

``` go
package tests

import (
    "context"
    "testing"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
    "github.com/spf13/viper"
)

func TestLLMD_RealGateway(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping integration test")
    }

    // Get Gateway URL from config
    gatewayURL := viper.GetString("LLMD_GATEWAY_URL")
    if gatewayURL == "" {
        t.Skip("LLMD_GATEWAY_URL not set")
    }

    // Create client
    client := llmd.NewClient(gatewayURL)

    // Test models endpoint
    models, err := client.Models(context.Background())
    if err != nil {
        t.Fatalf("models: %v", err)
    }
    if len(models.Data) == 0 {
        t.Errorf("no models returned")
    }

    // Test completion
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    resp, err := client.Completions(ctx, &llmd.CompletionRequest{
        Model:       models.Data[0].ID,
        Prompt:      "Say hello",
        MaxTokens:   10,
        Temperature: 0.7,
    })
    if err != nil {
        t.Fatalf("completion: %v", err)
    }
    if len(resp.Choices) == 0 {
        t.Errorf("no choices returned")
    }
}
```

------------------------------------------------------------------------

# # 8. Implementation Checklist

# ## Phase 1: Core Types (30 min)

-   [ ] Create `pkg/llmd/types.go`
    - [ ] `CompletionRequest` struct
    - [ ] `CompletionResponse` struct
    - [ ] `CompletionStreamChunk` struct
    - [ ] `ModelsResponse` struct
    - [ ] Error constants
    - [ ] Validation methods

# ## Phase 2: HTTP Client (45 min)

-   [ ] Create `pkg/llmd/client.go`
    - [ ] `Client` struct
    - [ ] `NewClient()` constructor
    - [ ] `ClientOption` pattern
    - [ ] `Completions()` method
    - [ ] `Models()` method
    - [ ] Error handling helpers

# ## Phase 3: SSE Streaming (1 hour)

-   [ ] Create `pkg/llmd/stream.go`
    - [ ] `StreamReader[T]` generic struct
    - [ ] `Recv()` method (bufio.Reader pattern)
    - [ ] `Close()` method
    - [ ] Empty line tracking (limit 300)
    - [ ] `[DONE]` marker detection
    - [ ] `CompletionsStream()` method in client.go

# ## Phase 4: Unit Tests (45 min)

-   [ ] Create `pkg/llmd/client_test.go`
    - [ ] Test `Completions()` success
    - [ ] Test `Completions()` HTTP errors
    - [ ] Test `Completions()` timeout
    - [ ] Test `Models()` success
-   [ ] Create `pkg/llmd/stream_test.go`
    - [ ] Test `CompletionsStream()` success
    - [ ] Test `CompletionsStream()` \[DONE\] marker
    - [ ] Test `CompletionsStream()` empty lines
    - [ ] Test `CompletionsStream()` malformed JSON

# ## Phase 5: Integration Tests (30 min)

-   [ ] Create `tests/llmd_integration_test.go`
    - [ ] Test real Gateway API connection
    - [ ] Test model listing
    - [ ] Test streaming completion
    - [ ] Test timeout handling

------------------------------------------------------------------------

# # 9. Configuration

# ## Environment Variables

``` bash
# Gateway URL (required for llm-d mode)
LLMD_GATEWAY_URL="http://llm-d-gateway.llm-d-system.svc:80"

# Timeout for HTTP requests (default: 30s)
LLMD_TIMEOUT="30s"

# Empty line limit for SSE streams (default: 300)
LLMD_EMPTY_LINE_LIMIT=300

# API key for authentication (optional, future)
LLMD_API_KEY=""

# Model endpoints for tier routing
LLMD_MICRO_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"
LLMD_SMALL_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"
LLMD_BIG_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"
```

# ## Viper Integration

``` go
// pkg/config/config.go
func LoadAll() error {
    // ... existing config ...

    // llm-d client config
    viper.SetDefault("LLMD_TIMEOUT", "30s")
    viper.SetDefault("LLMD_EMPTY_LINE_LIMIT", 300)

    viper.BindEnv("LLMD_GATEWAY_URL")
    viper.BindEnv("LLMD_TIMEOUT")
    viper.BindEnv("LLMD_EMPTY_LINE_LIMIT")
    viper.BindEnv("LLMD_API_KEY")

    return nil
}
```

------------------------------------------------------------------------

# # 10. Migration Path

# ## From HTTP Backends to llm-d

**Old Code** (Ollama/vLLM direct):

``` go
resp, err := http.Post(ollamaURL+"/api/generate", "application/json", body)
```

**New Code** (llm-d client):

``` go
resp, err := llmdClient.Completions(ctx, &llmd.CompletionRequest{
    Model:  "meta-llama/Llama-3.2-1B-Instruct",
    Prompt: prompt,
})
```

**Dual-Mode Support**:

``` go
if viper.GetBool("LLMD_ENABLED") {
    return o.generateWithLLMD(ctx, req)
} else {
    return o.generateWithHTTPBackend(ctx, req)
}
```

------------------------------------------------------------------------

# # Status

**Deliverable 2**: API Contract Complete ✅

**Next**: Deliverable 3 - Orchestrator Integration Design
