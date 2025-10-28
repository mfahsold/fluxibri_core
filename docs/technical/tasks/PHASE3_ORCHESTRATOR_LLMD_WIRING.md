# Phase 3: Orchestrator llm-d Wiring & Deployment

**Status**: READY TO START **Prerequisites**: Phase 2 Complete (llm-d
Helm templates, DRY refactoring, LocalAI removal) **Estimated Time**:
6-8 hours **Difficulty**: HIGH (distributed systems, Kubernetes, HTTP
client integration)

# # Overview

Phase 3 completes the llm-d integration by wiring the HTTP client into
the orchestrator's cascade system and deploying the full stack to a kind
(Kubernetes in Docker) cluster for end-to-end validation.

**Goals**: 1. Fix orchestrator environment variable generation in Helm
templates 2. Create llm-d HTTP client (`pkg/llmd/`) 3. Integrate client
into cascade routing logic 4. Deploy to kind cluster with Envoy
Gateway + llm-d 5. Validate end-to-end inference (User → API →
Orchestrator → llm-d → vLLM)

# # Task Breakdown

# ## Task 7: Fix Orchestrator Environment Variables (1-2 hours)

**Current Problem** (from Phase 2 verification):

`deploy/helm/fluxibri/values.yaml` has template logic for generating
`LLMD_*_ENDPOINT` variables:

``` yaml
# values.yaml (lines 340-343)
orchestrator:
  env:
    LLMD_MICRO_ENDPOINT: '{{ printf "http://envoy-gateway/llmd/micro" }}'
    LLMD_SMALL_ENDPOINT: '{{ printf "http://envoy-gateway/llmd/small" }}'
    LLMD_BIG_ENDPOINT: '{{ printf "http://envoy-gateway/llmd/big" }}'
```

**Issue**: Template directives in `values.yaml` are **not evaluated**.
They're treated as literal strings.

**Solution**: Move template logic to `templates/orchestrator.yaml`

# ### Subtask 7.1: Move Template Logic (30 min)

**Edit `deploy/helm/fluxibri/templates/orchestrator.yaml`**:

Find the `env:` section and add:

``` yaml
# templates/orchestrator.yaml
env:
  {{- range $key, $value := .Values.orchestrator.env }}
  - name: {{ $key }}
    value: {{ tpl $value $ | quote }}
  {{- end }}

# llm-d Gateway endpoints (conditionally added)
  {{- if .Values.llmd.enabled }}
  - name: LLMD_MICRO_ENDPOINT
    value: {{ printf "http://%s/llmd/micro" .Values.llmd.gateway.serviceName | quote }}
  - name: LLMD_SMALL_ENDPOINT
    value: {{ printf "http://%s/llmd/small" .Values.llmd.gateway.serviceName | quote }}
  - name: LLMD_BIG_ENDPOINT
    value: {{ printf "http://%s/llmd/big" .Values.llmd.gateway.serviceName | quote }}
  {{- end }}
```

**Edit `deploy/helm/fluxibri/values.yaml`**:

Remove the template strings (lines 340-343):

``` yaml
# values.yaml
orchestrator:
  env:
# LLMD_*_ENDPOINT variables are generated in templates/orchestrator.yaml
# when llmd.enabled=true
```

# ### Subtask 7.2: Validation (30 min)

**Test Helm template rendering**:

``` bash
# Dry-run with llm-d enabled
helm template fluxibri deploy/helm/fluxibri \
  --set llmd.enabled=true \
  --set llmd.gateway.serviceName=envoy-gateway \
  --dry-run > /tmp/helm-output.yaml

# Check generated environment variables
grep -A 10 "name: LLMD_.*_ENDPOINT" /tmp/helm-output.yaml

# Expected output:
# - name: LLMD_MICRO_ENDPOINT
# value: "http://envoy-gateway/llmd/micro"
# - name: LLMD_SMALL_ENDPOINT
# value: "http://envoy-gateway/llmd/small"
# - name: LLMD_BIG_ENDPOINT
# value: "http://envoy-gateway/llmd/big"
```

**Verify conditional logic** (llm-d disabled):

``` bash
helm template fluxibri deploy/helm/fluxibri \
  --set llmd.enabled=false \
  --dry-run | grep "LLMD_.*_ENDPOINT"

# Expected: No output (variables not generated when llm-d disabled)
```

**Commit**:

``` bash
git add deploy/helm/fluxibri/templates/orchestrator.yaml
git add deploy/helm/fluxibri/values.yaml
git commit -m "fix(helm): Move LLMD_*_ENDPOINT template logic to orchestrator.yaml

Problem:
- Template directives in values.yaml are not evaluated
- Orchestrator received literal strings: '{{ printf \"http://...\"}}'

Solution:
- Move printf logic to templates/orchestrator.yaml
- Use tpl function to evaluate templates
- Conditionally add variables only when llmd.enabled=true

Validation:
- helm template --dry-run shows correct URLs
- Variables absent when llmd.enabled=false

Related: Phase 3 Task 7 (orchestrator env var fix)"
```

------------------------------------------------------------------------

# ## Task 8: Create llm-d HTTP Client (2-3 hours)

**Goal**: Create `pkg/llmd/` package for HTTP communication with llm-d
Gateway API

# ### Subtask 8.1: Package Structure (15 min)

Create directory structure:

``` bash
mkdir -p pkg/llmd
touch pkg/llmd/client.go
touch pkg/llmd/client_test.go
touch pkg/llmd/types.go
```

# ### Subtask 8.2: Implement HTTP Client (1.5 hours)

**Create `pkg/llmd/types.go`**:

``` go
package llmd

import "time"

// Tier represents an InferencePool tier (micro, small, big)
type Tier string

const (
    TierMicro Tier = "micro"
    TierSmall Tier = "small"
    TierBig   Tier = "big"
)

// ChatRequest represents a request to llm-d Gateway API
type ChatRequest struct {
    Messages    []Message `json:"messages"`
    Model       string    `json:"model,omitempty"`
    Temperature float64   `json:"temperature,omitempty"`
    MaxTokens   int       `json:"max_tokens,omitempty"`
    Stream      bool      `json:"stream"`
}

// Message represents a single chat message
type Message struct {
    Role    string `json:"role"`    // "system", "user", "assistant"
    Content string `json:"content"`
}

// ChatResponse represents a non-streaming response
type ChatResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
    Usage   Usage    `json:"usage"`
}

// Choice represents a single completion choice
type Choice struct {
    Index        int     `json:"index"`
    Message      Message `json:"message"`
    FinishReason string  `json:"finish_reason"`
}

// Usage represents token usage statistics
type Usage struct {
    PromptTokens     int `json:"prompt_tokens"`
    CompletionTokens int `json:"completion_tokens"`
    TotalTokens      int `json:"total_tokens"`
}

// StreamChunk represents a streaming response chunk
type StreamChunk struct {
    ID      string        `json:"id"`
    Object  string        `json:"object"`
    Created int64         `json:"created"`
    Model   string        `json:"model"`
    Choices []StreamDelta `json:"choices"`
}

// StreamDelta represents a single token in streaming response
type StreamDelta struct {
    Index int `json:"index"`
    Delta struct {
        Content string `json:"content"`
    } `json:"delta"`
    FinishReason *string `json:"finish_reason"`
}

// ClientConfig holds llm-d client configuration
type ClientConfig struct {
    // Endpoints for each tier (e.g., "http://envoy-gateway/llmd/micro")
    MicroEndpoint string
    SmallEndpoint string
    BigEndpoint   string

    // HTTP client settings
    Timeout       time.Duration
    RetryAttempts int
    RetryDelay    time.Duration

    // TLS settings (if using HTTPS)
    InsecureSkipVerify bool
}
```

**Create `pkg/llmd/client.go`**:

``` go
package llmd

import (
    "bufio"
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "strings"
    "time"

    "github.com/rs/zerolog/log"
)

// Client handles HTTP communication with llm-d Gateway API
type Client struct {
    config     ClientConfig
    httpClient *http.Client
}

// NewClient creates a new llm-d HTTP client
func NewClient(cfg ClientConfig) (*Client, error) {
    if cfg.Timeout == 0 {
        cfg.Timeout = 60 * time.Second
    }
    if cfg.RetryAttempts == 0 {
        cfg.RetryAttempts = 3
    }
    if cfg.RetryDelay == 0 {
        cfg.RetryDelay = 1 * time.Second
    }

    // Validate endpoints
    if cfg.MicroEndpoint == "" || cfg.SmallEndpoint == "" || cfg.BigEndpoint == "" {
        return nil, fmt.Errorf("all tier endpoints must be configured")
    }

    client := &Client{
        config: cfg,
        httpClient: &http.Client{
            Timeout: cfg.Timeout,
        },
    }

    log.Info().
        Str("micro_endpoint", cfg.MicroEndpoint).
        Str("small_endpoint", cfg.SmallEndpoint).
        Str("big_endpoint", cfg.BigEndpoint).
        Msg("llm-d HTTP client initialized")

    return client, nil
}

// Chat sends a non-streaming chat request to the specified tier
func (c *Client) Chat(ctx context.Context, tier Tier, req ChatRequest) (*ChatResponse, error) {
    endpoint := c.getEndpoint(tier)
    if endpoint == "" {
        return nil, fmt.Errorf("invalid tier: %s", tier)
    }

    req.Stream = false // Ensure non-streaming

    body, err := json.Marshal(req)
    if err != nil {
        return nil, fmt.Errorf("marshal request: %w", err)
    }

    httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/v1/chat/completions", bytes.NewReader(body))
    if err != nil {
        return nil, fmt.Errorf("create request: %w", err)
    }
    httpReq.Header.Set("Content-Type", "application/json")

    log.Debug().
        Str("tier", string(tier)).
        Str("endpoint", endpoint).
        Int("message_count", len(req.Messages)).
        Msg("Sending chat request to llm-d")

    resp, err := c.httpClient.Do(httpReq)
    if err != nil {
        return nil, fmt.Errorf("http request failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        bodyBytes, _ := io.ReadAll(resp.Body)
        return nil, fmt.Errorf("llm-d returned status %d: %s", resp.StatusCode, string(bodyBytes))
    }

    var chatResp ChatResponse
    if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
        return nil, fmt.Errorf("decode response: %w", err)
    }

    log.Debug().
        Str("tier", string(tier)).
        Str("model", chatResp.Model).
        Int("completion_tokens", chatResp.Usage.CompletionTokens).
        Msg("Received chat response from llm-d")

    return &chatResp, nil
}

// ChatStream sends a streaming chat request to the specified tier
func (c *Client) ChatStream(ctx context.Context, tier Tier, req ChatRequest) (<-chan StreamChunk, <-chan error) {
    chunkCh := make(chan StreamChunk, 10)
    errCh := make(chan error, 1)

    go func() {
        defer close(chunkCh)
        defer close(errCh)

        endpoint := c.getEndpoint(tier)
        if endpoint == "" {
            errCh <- fmt.Errorf("invalid tier: %s", tier)
            return
        }

        req.Stream = true // Ensure streaming enabled

        body, err := json.Marshal(req)
        if err != nil {
            errCh <- fmt.Errorf("marshal request: %w", err)
            return
        }

        httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/v1/chat/completions", bytes.NewReader(body))
        if err != nil {
            errCh <- fmt.Errorf("create request: %w", err)
            return
        }
        httpReq.Header.Set("Content-Type", "application/json")
        httpReq.Header.Set("Accept", "text/event-stream")

        log.Debug().
            Str("tier", string(tier)).
            Str("endpoint", endpoint).
            Int("message_count", len(req.Messages)).
            Msg("Sending streaming chat request to llm-d")

        resp, err := c.httpClient.Do(httpReq)
        if err != nil {
            errCh <- fmt.Errorf("http request failed: %w", err)
            return
        }
        defer resp.Body.Close()

        if resp.StatusCode != http.StatusOK {
            bodyBytes, _ := io.ReadAll(resp.Body)
            errCh <- fmt.Errorf("llm-d returned status %d: %s", resp.StatusCode, string(bodyBytes))
            return
        }

        // Parse SSE (Server-Sent Events) stream
        scanner := bufio.NewScanner(resp.Body)
        for scanner.Scan() {
            line := scanner.Text()

            // SSE format: "data: {json}"
            if !strings.HasPrefix(line, "data: ") {
                continue
            }

            data := strings.TrimPrefix(line, "data: ")
            if data == "[DONE]" {
                log.Debug().Msg("llm-d stream completed")
                return
            }

            var chunk StreamChunk
            if err := json.Unmarshal([]byte(data), &chunk); err != nil {
                log.Warn().Err(err).Str("data", data).Msg("Failed to parse stream chunk")
                continue
            }

            select {
            case chunkCh <- chunk:
            case <-ctx.Done():
                errCh <- ctx.Err()
                return
            }
        }

        if err := scanner.Err(); err != nil {
            errCh <- fmt.Errorf("read stream: %w", err)
        }
    }()

    return chunkCh, errCh
}

// getEndpoint returns the HTTP endpoint for the specified tier
func (c *Client) getEndpoint(tier Tier) string {
    switch tier {
    case TierMicro:
        return c.config.MicroEndpoint
    case TierSmall:
        return c.config.SmallEndpoint
    case TierBig:
        return c.config.BigEndpoint
    default:
        return ""
    }
}

// Health checks if the llm-d Gateway is reachable
func (c *Client) Health(ctx context.Context) error {
    // Try micro endpoint (lowest tier, most likely to be available)
    endpoint := c.config.MicroEndpoint + "/health"

    req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
    if err != nil {
        return fmt.Errorf("create health request: %w", err)
    }

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return fmt.Errorf("health check failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("health check returned status %d", resp.StatusCode)
    }

    log.Debug().Str("endpoint", endpoint).Msg("llm-d health check passed")
    return nil
}
```

# ### Subtask 8.3: Write Tests (1 hour)

**Create `pkg/llmd/client_test.go`**:

``` go
package llmd

import (
    "context"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
    t.Run("ValidConfig", func(t *testing.T) {
        cfg := ClientConfig{
            MicroEndpoint: "http://localhost/micro",
            SmallEndpoint: "http://localhost/small",
            BigEndpoint:   "http://localhost/big",
        }

        client, err := NewClient(cfg)
        require.NoError(t, err)
        assert.NotNil(t, client)
    })

    t.Run("MissingEndpoints", func(t *testing.T) {
        cfg := ClientConfig{
            MicroEndpoint: "http://localhost/micro",
            // Missing small and big
        }

        _, err := NewClient(cfg)
        assert.Error(t, err)
        assert.Contains(t, err.Error(), "all tier endpoints must be configured")
    })
}

func TestChat(t *testing.T) {
    // Mock llm-d server
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        assert.Equal(t, "/v1/chat/completions", r.URL.Path)
        assert.Equal(t, "POST", r.Method)
        assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

        var req ChatRequest
        err := json.NewDecoder(r.Body).Decode(&req)
        require.NoError(t, err)

        assert.False(t, req.Stream, "Chat() should set stream=false")

        resp := ChatResponse{
            ID:      "test-id",
            Object:  "chat.completion",
            Created: time.Now().Unix(),
            Model:   "test-model",
            Choices: []Choice{
                {
                    Index: 0,
                    Message: Message{
                        Role:    "assistant",
                        Content: "Hello from llm-d!",
                    },
                    FinishReason: "stop",
                },
            },
            Usage: Usage{
                PromptTokens:     10,
                CompletionTokens: 5,
                TotalTokens:      15,
            },
        }

        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(resp)
    }))
    defer server.Close()

    client, err := NewClient(ClientConfig{
        MicroEndpoint: server.URL,
        SmallEndpoint: server.URL,
        BigEndpoint:   server.URL,
    })
    require.NoError(t, err)

    ctx := context.Background()
    req := ChatRequest{
        Messages: []Message{
            {Role: "user", Content: "Hello"},
        },
    }

    resp, err := client.Chat(ctx, TierMicro, req)
    require.NoError(t, err)
    assert.Equal(t, "test-id", resp.ID)
    assert.Len(t, resp.Choices, 1)
    assert.Equal(t, "Hello from llm-d!", resp.Choices[0].Message.Content)
}

func TestChatStream(t *testing.T) {
    // Mock SSE server
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        assert.Equal(t, "text/event-stream", r.Header.Get("Accept"))

        w.Header().Set("Content-Type", "text/event-stream")

        // Send 3 chunks
        chunks := []string{
            `{"id":"1","object":"chat.completion.chunk","created":1234567890,"model":"test","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}`,
            `{"id":"1","object":"chat.completion.chunk","created":1234567890,"model":"test","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":null}]}`,
            `{"id":"1","object":"chat.completion.chunk","created":1234567890,"model":"test","choices":[{"index":0,"delta":{"content":"!"},"finish_reason":"stop"}]}`,
        }

        for _, chunk := range chunks {
            w.Write([]byte("data: " + chunk + "\n\n"))
            w.(http.Flusher).Flush()
        }

        w.Write([]byte("data: [DONE]\n\n"))
    }))
    defer server.Close()

    client, err := NewClient(ClientConfig{
        MicroEndpoint: server.URL,
        SmallEndpoint: server.URL,
        BigEndpoint:   server.URL,
    })
    require.NoError(t, err)

    ctx := context.Background()
    req := ChatRequest{
        Messages: []Message{
            {Role: "user", Content: "Hello"},
        },
    }

    chunkCh, errCh := client.ChatStream(ctx, TierSmall, req)

    var receivedContent []string
    for chunk := range chunkCh {
        if len(chunk.Choices) > 0 {
            receivedContent = append(receivedContent, chunk.Choices[0].Delta.Content)
        }
    }

    select {
    case err := <-errCh:
        require.NoError(t, err)
    default:
    }

    assert.Equal(t, []string{"Hello", " world", "!"}, receivedContent)
}

func TestHealth(t *testing.T) {
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        assert.Equal(t, "/health", r.URL.Path)
        w.WriteHeader(http.StatusOK)
    }))
    defer server.Close()

    client, err := NewClient(ClientConfig{
        MicroEndpoint: server.URL,
        SmallEndpoint: server.URL,
        BigEndpoint:   server.URL,
    })
    require.NoError(t, err)

    ctx := context.Background()
    err = client.Health(ctx)
    assert.NoError(t, err)
}
```

**Run tests**:

``` bash
go test -v ./pkg/llmd/
# Expected: All tests pass
```

**Commit**:

``` bash
git add pkg/llmd/
git commit -m "feat(llmd): Add HTTP client for llm-d Gateway API

Implements HTTP client for communicating with llm-d InferencePools:

Features:
- Non-streaming chat (Chat method)
- Streaming chat with SSE parsing (ChatStream method)
- Health check endpoint
- Tier-based routing (micro, small, big)
- Context-aware cancellation
- Comprehensive error handling

Testing:
- Unit tests with httptest (mock server)
- SSE stream parsing validation
- Error case coverage

Files:
- pkg/llmd/types.go (data structures)
- pkg/llmd/client.go (HTTP client implementation)
- pkg/llmd/client_test.go (unit tests)

Related: Phase 3 Task 8 (llm-d HTTP client creation)"
```

------------------------------------------------------------------------

# ## Task 9: Integrate llm-d Client into Orchestrator (2-3 hours)

**Goal**: Wire llm-d client into cascade routing logic

# ### Subtask 9.1: Add llm-d Client to Orchestrator (1 hour)

**Edit `pkg/orchestrator/server.go`**:

Add llm-d client initialization:

``` go
import (
    // ... existing imports
    "github.com/yourusername/fluxibri/pkg/llmd"
)

type OrchestratorServer struct {
    // ... existing fields
    llmdClient *llmd.Client // Add this
}

func NewOrchestratorServer(cfg Config) (*OrchestratorServer, error) {
    // ... existing initialization

    // Initialize llm-d client (if endpoints configured)
    var llmdClient *llmd.Client
    microEndpoint := viper.GetString("LLMD_MICRO_ENDPOINT")
    smallEndpoint := viper.GetString("LLMD_SMALL_ENDPOINT")
    bigEndpoint := viper.GetString("LLMD_BIG_ENDPOINT")

    if microEndpoint != "" && smallEndpoint != "" && bigEndpoint != "" {
        clientCfg := llmd.ClientConfig{
            MicroEndpoint: microEndpoint,
            SmallEndpoint: smallEndpoint,
            BigEndpoint:   bigEndpoint,
            Timeout:       60 * time.Second,
            RetryAttempts: 3,
        }

        var err error
        llmdClient, err = llmd.NewClient(clientCfg)
        if err != nil {
            log.Warn().Err(err).Msg("Failed to initialize llm-d client (falling back to HTTP backends)")
        } else {
            log.Info().Msg("llm-d client initialized successfully")
        }
    } else {
        log.Info().Msg("llm-d endpoints not configured (using HTTP backends only)")
    }

    return &OrchestratorServer{
        // ... existing fields
        llmdClient: llmdClient,
    }, nil
}
```

# ### Subtask 9.2: Add Tier Selection Logic (1 hour)

**Edit `pkg/orchestrator/server.go`** (add helper function):

``` go
// classifyQueryComplexity analyzes messages and returns appropriate tier
func classifyQueryComplexity(messages []llmd.Message) llmd.Tier {
    // Simple heuristic: message length + conversation depth
    totalChars := 0
    for _, msg := range messages {
        totalChars += len(msg.Content)
    }

    messageCount := len(messages)

    // Classification rules (can be refined with ML later)
    if totalChars < 100 && messageCount <= 2 {
        return llmd.TierMicro // Simple queries
    } else if totalChars < 500 && messageCount <= 5 {
        return llmd.TierSmall // Medium queries
    } else {
        return llmd.TierBig // Complex queries or long conversations
    }
}
```

# ### Subtask 9.3: Wire into GenerateStream (1 hour)

**Edit `pkg/orchestrator/server.go`** in `GenerateStream` method:

``` go
func (s *OrchestratorServer) GenerateStream(req *pb.GenerateRequest, stream pb.Orchestrator_GenerateStreamServer) error {
    ctx := stream.Context()

    // ... existing job creation logic

    // Backend selection: llm-d vs HTTP backends
    if s.llmdClient != nil {
        // Use llm-d Gateway API (Kubernetes mode)
        return s.generateStreamLLMD(ctx, req, stream)
    } else {
        // Use HTTP backends (Dev mode)
        return s.generateStreamHTTP(ctx, req, stream)
    }
}

// generateStreamLLMD handles streaming via llm-d Gateway API
func (s *OrchestratorServer) generateStreamLLMD(ctx context.Context, req *pb.GenerateRequest, stream pb.Orchestrator_GenerateStreamServer) error {
    // Convert gRPC request to llm-d format
    messages := make([]llmd.Message, len(req.Messages))
    for i, msg := range req.Messages {
        messages[i] = llmd.Message{
            Role:    msg.Role,
            Content: msg.Content,
        }
    }

    // Classify query and select tier
    tier := classifyQueryComplexity(messages)
    log.Info().
        Str("tier", string(tier)).
        Int("message_count", len(messages)).
        Msg("Routing to llm-d tier")

    // Send streaming request
    chatReq := llmd.ChatRequest{
        Messages:    messages,
        Temperature: float64(req.Temperature),
        MaxTokens:   int(req.MaxTokens),
    }

    chunkCh, errCh := s.llmdClient.ChatStream(ctx, tier, chatReq)

    // Stream tokens back to client
    for {
        select {
        case chunk, ok := <-chunkCh:
            if !ok {
                // Stream completed
                return nil
            }

            // Extract token from chunk
            if len(chunk.Choices) > 0 {
                token := chunk.Choices[0].Delta.Content
                if token != "" {
                    err := stream.Send(&pb.GenerateResponse{
                        Token: token,
                    })
                    if err != nil {
                        return fmt.Errorf("send token: %w", err)
                    }
                }
            }

        case err := <-errCh:
            if err != nil {
                return fmt.Errorf("llm-d stream error: %w", err)
            }

        case <-ctx.Done():
            return ctx.Err()
        }
    }
}

// generateStreamHTTP handles streaming via HTTP backends (existing code)
func (s *OrchestratorServer) generateStreamHTTP(ctx context.Context, req *pb.GenerateRequest, stream pb.Orchestrator_GenerateStreamServer) error {
    // ... existing HTTP backend logic (Ollama/vLLM)
    // This is your current GenerateStream implementation
}
```

# ### Subtask 9.4: Integration Tests (30 min)

**Create `tests/orchestrator_llmd_test.go`**:

``` go
// +build integration

package tests

import (
    "context"
    "testing"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
    "github.com/yourusername/fluxibri/pkg/orchestrator"
    pb "github.com/yourusername/fluxibri/proto"
)

func TestOrchestratorLLMDIntegration(t *testing.T) {
    // This test requires llm-d endpoints to be configured
    // Skip if running in pure dev mode

    microEndpoint := os.Getenv("LLMD_MICRO_ENDPOINT")
    if microEndpoint == "" {
        t.Skip("Skipping llm-d integration test (LLMD_MICRO_ENDPOINT not set)")
    }

    cfg := orchestrator.Config{
        // ... load from viper
    }

    server, err := orchestrator.NewOrchestratorServer(cfg)
    require.NoError(t, err)

    ctx := context.Background()
    req := &pb.GenerateRequest{
        Messages: []*pb.Message{
            {Role: "user", Content: "Hello from integration test"},
        },
        Temperature: 0.7,
        MaxTokens:   50,
    }

    // Mock stream
    stream := &mockGenerateStream{ctx: ctx}
    err = server.GenerateStream(req, stream)
    require.NoError(t, err)

    assert.Greater(t, len(stream.responses), 0, "Should receive at least one token")
}
```

**Commit**:

``` bash
git add pkg/orchestrator/server.go
git add tests/orchestrator_llmd_test.go
git commit -m "feat(orchestrator): Integrate llm-d HTTP client into cascade system

Wiring:
- Added llmdClient field to OrchestratorServer
- Initialize client from LLMD_*_ENDPOINT env vars
- Fallback to HTTP backends if llm-d not configured

Tier Selection:
- classifyQueryComplexity() analyzes message length + depth
- Routes to micro/small/big based on heuristic
- Simple: <100 chars, <=2 msgs → micro (TinyLlama)
- Medium: <500 chars, <=5 msgs → small (Phi-3.5)
- Complex: else → big (Mistral-7B)

Streaming:
- generateStreamLLMD() for llm-d Gateway API
- generateStreamHTTP() for Ollama/vLLM (existing code)
- Automatic backend selection based on client availability

Testing:
- Integration test (requires LLMD_*_ENDPOINT env vars)
- Skips gracefully in pure dev mode

Related: Phase 3 Task 9 (orchestrator integration)"
```

------------------------------------------------------------------------

# ## Task 10: Deploy to kind Cluster (1 hour)

**Goal**: Deploy full stack to Kubernetes in Docker (kind) with Envoy
Gateway + llm-d

# ### Subtask 10.1: Create kind Cluster (15 min)

``` bash
# Create cluster with Gateway API support
cat <<EOF | kind create cluster --name fluxibri --config=-
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  kubeadmConfigPatches:
  - |
    kind: InitConfiguration
    nodeRegistration:
      kubeletExtraArgs:
        node-labels: "ingress-ready=true"
  extraPortMappings:
  - containerPort: 80
    hostPort: 80
    protocol: TCP
  - containerPort: 443
    hostPort: 443
    protocol: TCP
EOF

# Verify cluster
kubectl cluster-info --context kind-fluxibri
```

# ### Subtask 10.2: Install Gateway API + Envoy Gateway (15 min)

``` bash
# Install Gateway API CRDs
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.0.0/standard-install.yaml

# Verify CRDs
kubectl get crd | grep gateway.networking.k8s.io

# Install Envoy Gateway via Helm
helm install kgateway oci://ghcr.io/envoyproxy/gateway/helm/gateway-helm \
  --version v1.0.0 \
  --namespace envoy-gateway-system \
  --create-namespace

# Wait for Envoy Gateway to be ready
kubectl wait --for=condition=Available --timeout=300s \
  deployment/envoy-gateway -n envoy-gateway-system

# Verify Gateway class
kubectl get gatewayclass
```

# ### Subtask 10.3: Install llm-d Operator (15 min)

``` bash
# Install llm-d operator (adjust version as needed)
kubectl apply -f https://github.com/llm-d/llm-d/releases/latest/download/operator.yaml

# Wait for operator to be ready
kubectl wait --for=condition=Available --timeout=300s \
  deployment/llm-d-operator -n llm-d-system

# Verify CRDs
kubectl get crd inferencepools.llmd.io
```

# ### Subtask 10.4: Deploy Fluxibri with llm-d Enabled (15 min)

``` bash
# Install Fluxibri Helm chart
helm upgrade fluxibri deploy/helm/fluxibri \
  --install \
  --namespace fluxibri \
  --create-namespace \
  --set llmd.enabled=true \
  --set llmd.gateway.serviceName=envoy-gateway \
  --set llmd.inferencePools.micro.replicas=2 \
  --set llmd.inferencePools.small.replicas=2 \
  --set llmd.inferencePools.big.replicas=1 \
  --wait \
  --timeout=10m

# Verify deployment
kubectl get pods -n fluxibri
# Expected: api-server, orchestrator, retriever, redis pods running

# Verify InferencePools created
kubectl get inferencepools -n fluxibri
# Expected: micro-inference-pool, small-inference-pool, big-inference-pool

# Verify HTTPRoute
kubectl get httproute -n fluxibri
# Expected: fluxibri-api route with /llmd/* paths
```

------------------------------------------------------------------------

# ## Task 11: End-to-End Validation (1 hour)

**Goal**: Validate full inference path works in kind cluster

# ### Subtask 11.1: Port-Forward API Server (5 min)

``` bash
# Forward API server port to localhost
kubectl port-forward -n fluxibri svc/fluxibri-api-server 8100:8100 &
```

# ### Subtask 11.2: Test Inference (15 min)

``` bash
# Test simple query (should route to micro tier)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Hi"}
    ],
    "stream": false
  }'

# Expected: Response from TinyLlama via micro InferencePool

# Test complex query (should route to big tier)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Explain quantum computing in detail, including Shor algorithm, error correction, and current hardware limitations."}
    ],
    "stream": false
  }'

# Expected: Response from Mistral-7B via big InferencePool
```

# ### Subtask 11.3: Test Streaming (15 min)

``` bash
# Test streaming response
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Count to 10"}
    ],
    "stream": true
  }'

# Expected: SSE stream with tokens
```

# ### Subtask 11.4: Verify Logs (15 min)

``` bash
# Check orchestrator logs for tier selection
kubectl logs -n fluxibri deployment/fluxibri-orchestrator | grep "Routing to llm-d tier"

# Expected output:
# {"level":"info","tier":"micro","message_count":1,"msg":"Routing to llm-d tier"}
# {"level":"info","tier":"big","message_count":1,"msg":"Routing to llm-d tier"}

# Check InferencePool logs
kubectl logs -n fluxibri -l app=micro-inference-pool

# Verify vLLM backend is processing requests
```

# ### Subtask 11.5: Performance Validation (10 min)

``` bash
# Run 10 concurrent requests and measure latency
for i in {1..10}; do
  (curl -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{"messages":[{"role":"user","content":"Hello"}],"stream":false}' \
    -w "\nTime: %{time_total}s\n" &)
done

# Expected: P95 latency < 15s (as per event-based timeout design)
```

**Validation Checklist**:

-   [ ] kind cluster created and Gateway API installed
-   [ ] Envoy Gateway deployed and healthy
-   [ ] llm-d operator deployed and InferencePools created
-   [ ] Fluxibri Helm chart deployed (all pods running)
-   [ ] Simple query routes to micro tier (TinyLlama)
-   [ ] Complex query routes to big tier (Mistral-7B)
-   [ ] Streaming works correctly (SSE format)
-   [ ] Orchestrator logs show tier selection
-   [ ] InferencePool pods process requests
-   [ ] Latency within acceptable bounds (P95 \< 15s)

**Commit**:

``` bash
git add docs/technical/tasks/PHASE3_ORCHESTRATOR_LLMD_WIRING.md
git commit -m "docs: Add Phase 3 orchestrator llm-d wiring specification

Phase 3 task breakdown (6-8 hours):

Task 7: Fix orchestrator env vars (1-2h)
- Move template logic from values.yaml to orchestrator.yaml
- Conditional LLMD_*_ENDPOINT generation
- Validation with helm template --dry-run

Task 8: Create llm-d HTTP client (2-3h)
- pkg/llmd/ package (client, types, tests)
- Non-streaming + streaming support
- SSE parsing, error handling, health checks

Task 9: Integrate into orchestrator (2-3h)
- Add llmdClient to OrchestratorServer
- classifyQueryComplexity() tier selection
- generateStreamLLMD() for Gateway API routing
- Fallback to HTTP backends (Ollama/vLLM)

Task 10: Deploy to kind cluster (1h)
- Create kind cluster with Gateway API
- Install Envoy Gateway + llm-d operator
- Deploy Fluxibri with llmd.enabled=true
- Verify InferencePools created

Task 11: End-to-end validation (1h)
- Port-forward API server
- Test simple/complex queries (tier routing)
- Verify streaming works
- Check logs, measure latency

Related: Phase 2 completion (templates, DRY refactoring)"
```

------------------------------------------------------------------------

# # Success Criteria

Phase 3 is complete when:

1.  ✅ Orchestrator environment variables correctly generated in Helm
    templates
2.  ✅ `pkg/llmd/` HTTP client created with tests passing
3.  ✅ llm-d client integrated into orchestrator cascade system
4.  ✅ kind cluster deployed with Envoy Gateway + llm-d
5.  ✅ End-to-end inference works (User → API → Orchestrator → llm-d →
    vLLM)
6.  ✅ Tier selection logic routes queries correctly (micro/small/big)
7.  ✅ Streaming responses work (SSE format)
8.  ✅ P95 latency \< 15s (event-based timeout resilience)

# # Rollback Plan

If Phase 3 deployment fails:

1.  **Revert Helm templates**:

    ``` bash
    git revert <commit-hash>  # Revert orchestrator env var changes
    helm upgrade fluxibri deploy/helm/fluxibri --set llmd.enabled=false
    ```

2.  **Fallback to HTTP backends**:

    - Unset `LLMD_*_ENDPOINT` environment variables
    - Orchestrator automatically uses Ollama/vLLM (existing code path)

3.  **Delete kind cluster**:

    ``` bash
    kind delete cluster --name fluxibri
    ```

# # Related Documentation

-   [PHASE2_FINAL_VERIFICATION.md](PHASE2_FINAL_VERIFICATION.md) - Phase
    2 status
-   [SENIOR_TASK_DRY_REFACTORING.md](SENIOR_TASK_DRY_REFACTORING.md) -
    Helm templating patterns
-   [docs/technical/architecture/Kubernetes_Architecture.md](../architecture/Kubernetes_Architecture.md) -
    K8s deployment details

------------------------------------------------------------------------

**Phase**: 3 (Orchestrator llm-d Wiring) **Prerequisites**: Phase 2
Complete **Estimated Time**: 6-8 hours **Next Phase**: 4 (Whisper
Integration Research - LOW priority)
