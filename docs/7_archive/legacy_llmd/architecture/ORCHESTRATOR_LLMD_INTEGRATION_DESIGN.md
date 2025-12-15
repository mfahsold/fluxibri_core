# Orchestrator llm-d Integration Design

> **Legacy Notice (2025-11-11):** llm-d integration is no longer part of the
> supported architecture. Fluxibri now uses the **KubeAI gateway** for
> production inference and **Petals** for experimental swarms. This document
> is preserved for historical reference only. For the active design, see
> `docs/2_how-to/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md` and the
> legacy catalog at `docs/7_archive/legacy_llmd/README.md`.

**Purpose**: Design document for integrating llm-d Gateway API into
Fluxibri orchestrator

**Key Goals**: 1. Dual-mode routing (HTTP backends vs llm-d Gateway) 2.
Query complexity classification (micro/small/big tiers) 3. Streaming
integration (bridge llm-d SSE to orchestrator events) 4. Error
propagation (map llm-d errors to cascade errors) 5. Backward
compatibility (HTTP backends still work)

------------------------------------------------------------------------

# # 1. Architecture Overview

# ## Current Architecture (HTTP Backends)

    User Query
        ↓
    API Server (port 8100)
        ↓
    Orchestrator (port 9000)
        ↓
    HTTP Backend Router
        ↓
    ┌──────────┬─────────┐
    │ Ollama   │ vLLM    │
    │ (11434)  │ (8000)  │
    └──────────┴─────────┘
        ↓
    Response (SSE stream)

**Characteristics**: - Direct HTTP calls to Ollama/vLLM - Fixed tier
selection (pico/micro/small/big workers) - No tier-based routing (all
queries go to same backend)

# ## Target Architecture (llm-d Gateway)

    User Query
        ↓
    API Server (port 8100)
        ↓
    Orchestrator (port 9000)
        ↓
    Mode Selector (LLMD_ENABLED flag)
        ↓
    ┌────────────────┬──────────────────────┐
    │ HTTP Backend   │ llm-d Gateway        │
    │ (legacy)       │ (production)         │
    └────────────────┴──────────────────────┘
                            ↓
                     Complexity Classifier
                            ↓
             ┌──────────┬──────────┬──────────┐
             │ Micro    │ Small    │ Big      │
             │ Tier     │ Tier     │ Tier     │
             │ (1B)     │ (8B)     │ (70B)    │
             └──────────┴──────────┴──────────┘
                            ↓
                     InferencePool
                            ↓
                     vLLM Pods
                            ↓
                     Response (SSE stream)

**Key Changes**: 1. **Mode Selector**: Choose HTTP backend vs llm-d
Gateway 2. **Complexity Classifier**: Heuristic to select tier
(micro/small/big) 3. **Tier Routing**: InferencePools route to
appropriate model size 4. **Unified Streaming**: Bridge llm-d SSE to
orchestrator event system

------------------------------------------------------------------------

# # 2. Dual-Mode Routing Design

# ## Mode Enum

``` go
// pkg/orchestrator/mode.go

package orchestrator

import "github.com/spf13/viper"

// InferenceMode determines which backend to use
type InferenceMode int

const (
    // ModeHTTPBackend uses direct HTTP calls to Ollama/vLLM
    ModeHTTPBackend InferenceMode = iota

    // ModeLLMD uses llm-d Gateway API with tier routing
    ModeLLMD
)

func (m InferenceMode) String() string {
    switch m {
    case ModeHTTPBackend:
        return "http-backend"
    case ModeLLMD:
        return "llm-d"
    default:
        return "unknown"
    }
}

// SelectMode determines which inference mode to use
//
// Priority:
// 1. LLMD_ENABLED=true → ModeLLMD
// 2. LLMD_ENABLED=false → ModeHTTPBackend
// 3. LLMD_GATEWAY_URL set → ModeLLMD (auto-enable)
// 4. Default → ModeHTTPBackend (backward compat)
func SelectMode() InferenceMode {
    if viper.GetBool("LLMD_ENABLED") {
        return ModeLLMD
    }

    // Auto-enable if Gateway URL is configured
    if viper.GetString("LLMD_GATEWAY_URL") != "" {
        return ModeLLMD
    }

    return ModeHTTPBackend
}
```

# ## Orchestrator Server Changes

``` go
// pkg/orchestrator/server.go

type OrchestratorServer struct {
    // ... existing fields ...

    // llm-d integration
    llmdClient *llmd.Client // nil when LLMD_ENABLED=false
    mode       InferenceMode
}

func NewOrchestratorServer(cfg *config.Config) (*OrchestratorServer, error) {
    // ... existing initialization ...

    s := &OrchestratorServer{
        // ... existing fields ...
        mode: SelectMode(),
    }

    // Initialize llm-d client if enabled
    if s.mode == ModeLLMD {
        gatewayURL := viper.GetString("LLMD_GATEWAY_URL")
        if gatewayURL == "" {
            return nil, fmt.Errorf("LLMD_ENABLED=true but LLMD_GATEWAY_URL not set")
        }

        s.llmdClient = llmd.NewClient(
            gatewayURL,
            llmd.WithHTTPClient(&http.Client{
                Timeout: viper.GetDuration("LLMD_TIMEOUT"),
            }),
        )

        log.Infof("Initialized llm-d client: %s", gatewayURL)
    }

    return s, nil
}
```

------------------------------------------------------------------------

# # 3. Query Complexity Classification

# ## TierType Enum

``` go
// pkg/orchestrator/tier.go

package orchestrator

// TierType represents the computational tier for a query
type TierType int

const (
    // TierMicro: Ultra-fast queries (1-2s latency)
    // Examples: Greetings, yes/no questions, simple lookups
    // Model: 1B parameters (TinyLlama, Llama-3.2-1B)
    TierMicro TierType = iota

    // TierSmall: Fast queries (2-5s latency)
    // Examples: Short answers, code snippets, summaries
    // Model: 7-8B parameters (Mistral-7B, Llama-3.1-8B)
    TierSmall

    // TierBig: Complex queries (5-15s latency)
    // Examples: Long-form content, debugging, refactoring
    // Model: 70B parameters (Llama-3.1-70B)
    TierBig
)

func (t TierType) String() string {
    switch t {
    case TierMicro:
        return "micro"
    case TierSmall:
        return "small"
    case TierBig:
        return "big"
    default:
        return "unknown"
    }
}

// ModelName returns the model for this tier
func (t TierType) ModelName() string {
    switch t {
    case TierMicro:
        return viper.GetString("LLMD_MICRO_MODEL")
    case TierSmall:
        return viper.GetString("LLMD_SMALL_MODEL")
    case TierBig:
        return viper.GetString("LLMD_BIG_MODEL")
    default:
        return viper.GetString("LLMD_SMALL_MODEL") // Fallback
    }
}
```

# ## Configuration

``` bash
# .env.example

# llm-d tier models
LLMD_MICRO_MODEL="meta-llama/Llama-3.2-1B-Instruct"
LLMD_SMALL_MODEL="meta-llama/Llama-3.1-8B-Instruct"
LLMD_BIG_MODEL="meta-llama/Llama-3.1-70B-Instruct"
```

# ## Complexity Classifier

``` go
// pkg/orchestrator/classifier.go

package orchestrator

import (
    "regexp"
    "strings"
)

var (
    // Code-related keywords (suggest big tier)
    codeKeywords = []string{
        "code", "debug", "refactor", "implement",
        "function", "class", "bug", "error",
        "optimize", "review", "test", "fix",
    }

    // Code block markers (suggest big tier)
    codeBlockRegex = regexp.MustCompile("```|`[^`]+`")

    // Question words (suggest micro tier)
    questionWords = []string{
        "what", "when", "where", "who", "why", "how",
        "is", "are", "can", "does", "do",
    }
)

// ClassifyQueryComplexity analyzes the prompt and returns the appropriate tier
//
// Heuristics:
// 1. Length: <50 chars → micro, <200 chars → small, ≥200 chars → big
// 2. Code markers: ``` or ` → big
// 3. Code keywords: "debug", "refactor" → big
// 4. Question words: "what", "why" → micro (if short)
// 5. Markdown formatting: # headers, * lists → small/big
//
// Fallback: small tier (balanced latency/quality)
func ClassifyQueryComplexity(prompt string) TierType {
    prompt = strings.TrimSpace(prompt)
    length := len(prompt)
    promptLower := strings.ToLower(prompt)

    // Heuristic 1: Very short prompts → micro
    if length < 50 {
        // Check if it's a simple question
        for _, word := range questionWords {
            if strings.HasPrefix(promptLower, word) {
                return TierMicro
            }
        }
        // Very short but not a question → micro (e.g., "hello", "thanks")
        return TierMicro
    }

    // Heuristic 2: Code blocks → big
    if codeBlockRegex.MatchString(prompt) {
        return TierBig
    }

    // Heuristic 3: Code keywords → big
    for _, keyword := range codeKeywords {
        if strings.Contains(promptLower, keyword) {
            return TierBig
        }
    }

    // Heuristic 4: Long prompts → big
    if length > 500 {
        return TierBig
    }

    // Heuristic 5: Medium prompts → small
    if length < 200 {
        return TierSmall
    }

    // Default: small tier (balanced)
    return TierSmall
}

// ClassifyQueryComplexityWithFallback adds tier fallback logic
//
// If the selected tier fails, fallback to larger tier:
// micro → small → big
//
// This prevents under-provisioning failures.
func ClassifyQueryComplexityWithFallback(prompt string, lastError error) TierType {
    baseTier := ClassifyQueryComplexity(prompt)

    // Check if last error suggests insufficient capacity
    if lastError != nil && isInsufficientCapacityError(lastError) {
        // Upgrade tier
        switch baseTier {
        case TierMicro:
            return TierSmall
        case TierSmall:
            return TierBig
        case TierBig:
            return TierBig // Already at max
        }
    }

    return baseTier
}

func isInsufficientCapacityError(err error) bool {
    // Check for HTTP 503 (Service Unavailable)
    var httpErr *llmd.HTTPError
    if errors.As(err, &httpErr) && httpErr.StatusCode == 503 {
        return true
    }
    // Check for timeout errors (may indicate overload)
    if errors.Is(err, context.DeadlineExceeded) {
        return true
    }
    return false
}
```

------------------------------------------------------------------------

# # 4. Streaming Integration

# ## Current Event System (HTTP Backends)

``` go
// pkg/orchestrator/server.go (existing)

type StreamEvent struct {
    Type    string `json:"type"`    // "token", "status", "error"
    Content string `json:"content"` // Token text or status message
    Error   string `json:"error"`   // Error message (if Type="error")
}

func (o *OrchestratorServer) GenerateStream(req *proto.GenerateRequest, stream proto.Orchestrator_GenerateStreamServer) error {
    // ... dispatch to HTTP backend ...

    // Emit token events
    for token := range tokenChan {
        stream.Send(&proto.GenerateResponse{
            Content: token,
            Done:    false,
        })
    }

    // Emit final status
    stream.Send(&proto.GenerateResponse{
        Content: "",
        Done:    true,
    })
}
```

# ## llm-d Streaming Bridge

``` go
// pkg/orchestrator/llmd_stream.go (new)

package orchestrator

import (
    "context"
    "fmt"
    "io"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
    "github.com/mfahsold/fluxibri_core/proto"
)

// generateStreamLLMD handles streaming via llm-d Gateway
func (o *OrchestratorServer) generateStreamLLMD(
    ctx context.Context,
    req *proto.GenerateRequest,
    stream proto.Orchestrator_GenerateStreamServer,
) error {
    // Classify query complexity
    tier := ClassifyQueryComplexity(req.Prompt)

    log.Debugf("Query classified as tier=%s (length=%d)", tier, len(req.Prompt))

    // Build llm-d request
    llmdReq := &llmd.CompletionRequest{
        Model:       tier.ModelName(),
        Prompt:      req.Prompt,
        MaxTokens:   int(req.MaxTokens),
        Temperature: float64(req.Temperature),
        Stream:      true,
    }

    // Validate request
    if err := llmdReq.Validate(); err != nil {
        return fmt.Errorf("invalid llmd request: %w", err)
    }

    // Create stream
    llmdStream, err := o.llmdClient.CompletionsStream(ctx, llmdReq)
    if err != nil {
        return fmt.Errorf("llmd stream init: %w", err)
    }
    defer llmdStream.Close()

    // Bridge llm-d chunks to orchestrator events
    var accumulatedText string
    for {
        chunk, err := llmdStream.Recv()
        if err == io.EOF {
            // Stream finished normally
            break
        }
        if err != nil {
            // Stream error
            return fmt.Errorf("llmd stream recv: %w", err)
        }

        // Extract delta text
        if len(chunk.Choices) == 0 {
            continue
        }
        deltaText := chunk.Choices[0].Text
        accumulatedText += deltaText

        // Emit token event
        if err := stream.Send(&proto.GenerateResponse{
            Content: deltaText,
            Done:    false,
        }); err != nil {
            return fmt.Errorf("send token: %w", err)
        }

        // Update progress tracker (for timeout monitoring)
        o.progressTracker.MarkTokenReceived()
    }

    // Emit final status
    if err := stream.Send(&proto.GenerateResponse{
        Content: "",
        Done:    true,
    }); err != nil {
        return fmt.Errorf("send done: %w", err)
    }

    log.Infof("llmd stream complete: tier=%s tokens=%d", tier, len(accumulatedText))
    return nil
}
```

# ## Dual-Mode GenerateStream

``` go
// pkg/orchestrator/server.go (modified)

func (o *OrchestratorServer) GenerateStream(
    req *proto.GenerateRequest,
    stream proto.Orchestrator_GenerateStreamServer,
) error {
    ctx := stream.Context()

    // Select inference mode
    mode := o.mode

    log.Debugf("GenerateStream: mode=%s prompt_len=%d", mode, len(req.Prompt))

    switch mode {
    case ModeLLMD:
        return o.generateStreamLLMD(ctx, req, stream)
    case ModeHTTPBackend:
        return o.generateStreamHTTP(ctx, req, stream)
    default:
        return fmt.Errorf("unknown inference mode: %v", mode)
    }
}
```

------------------------------------------------------------------------

# # 5. Error Propagation

# ## Error Mapping

``` go
// pkg/orchestrator/errors.go (new)

package orchestrator

import (
    "context"
    "errors"
    "fmt"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

var (
    // Orchestrator-level errors
    ErrInferenceTimeout   = errors.New("inference timeout")
    ErrInsufficientCapacity = errors.New("insufficient capacity")
    ErrModelUnavailable   = errors.New("model unavailable")
    ErrInvalidRequest     = errors.New("invalid request")
)

// MapLLMDError converts llm-d errors to orchestrator errors
//
// This enables cascade fallback logic to work with llm-d.
func MapLLMDError(err error) error {
    if err == nil {
        return nil
    }

    // Timeout errors
    if errors.Is(err, context.DeadlineExceeded) {
        return fmt.Errorf("%w: %v", ErrInferenceTimeout, err)
    }

    // HTTP errors
    var httpErr *llmd.HTTPError
    if errors.As(err, &httpErr) {
        switch httpErr.StatusCode {
        case 400:
            return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
        case 503:
            return fmt.Errorf("%w: %v", ErrInsufficientCapacity, err)
        case 500, 502, 504:
            return fmt.Errorf("%w: %v", ErrModelUnavailable, err)
        default:
            return err
        }
    }

    // Stream errors
    if errors.Is(err, llmd.ErrTooManyEmptyStreamMessages) {
        return fmt.Errorf("%w: malformed stream", ErrModelUnavailable)
    }

    // Unknown error (pass through)
    return err
}
```

# ## Cascade Integration

``` go
// pkg/orchestrator/cascade.go (modified)

func (o *OrchestratorServer) executeWithCascade(
    ctx context.Context,
    req *proto.GenerateRequest,
    stream proto.Orchestrator_GenerateStreamServer,
) error {
    var lastError error

    // Try primary tier
    tier := ClassifyQueryComplexity(req.Prompt)
    err := o.generateStreamLLMD(ctx, req, stream)
    if err == nil {
        return nil // Success
    }

    // Map error for cascade logic
    lastError = MapLLMDError(err)

    // Check if cascade is warranted
    if !errors.Is(lastError, ErrInsufficientCapacity) {
        return lastError // Non-recoverable error
    }

    // Fallback to next tier
    fallbackTier := ClassifyQueryComplexityWithFallback(req.Prompt, lastError)
    if fallbackTier == tier {
        return lastError // Already at max tier
    }

    log.Warnf("Tier %s failed, falling back to %s", tier, fallbackTier)

    // Retry with fallback tier
    // (Implementation: modify req to use fallbackTier model)
    return o.generateStreamLLMD(ctx, req, stream)
}
```

------------------------------------------------------------------------

# # 6. Progress Tracking Integration

# ## Problem

llm-d may not emit progress events like HTTP backends do.

**Risk**: Timeout logic in `progress_tracker.go` may not work correctly.

# ## Solution

Wrap llm-d `StreamReader` with progress tracking:

``` go
// pkg/orchestrator/progress_llmd.go (new)

package orchestrator

import (
    "io"

    "github.com/mfahsold/fluxibri_core/pkg/llmd"
)

// TrackedStreamReader wraps llm-d StreamReader with progress tracking
type TrackedStreamReader struct {
    reader  *llmd.StreamReader[*llmd.CompletionStreamChunk]
    tracker *ProgressTracker
}

func NewTrackedStreamReader(
    reader *llmd.StreamReader[*llmd.CompletionStreamChunk],
    tracker *ProgressTracker,
) *TrackedStreamReader {
    return &TrackedStreamReader{
        reader:  reader,
        tracker: tracker,
    }
}

func (t *TrackedStreamReader) Recv() (*llmd.CompletionStreamChunk, error) {
    chunk, err := t.reader.Recv()
    if err != nil {
        return nil, err
    }

    // Signal progress on each chunk
    t.tracker.MarkTokenReceived()

    return chunk, nil
}

func (t *TrackedStreamReader) Close() error {
    return t.reader.Close()
}
```

**Usage**:

``` go
// pkg/orchestrator/llmd_stream.go (modified)

func (o *OrchestratorServer) generateStreamLLMD(...) error {
    // Create stream
    llmdStream, err := o.llmdClient.CompletionsStream(ctx, llmdReq)
    if err != nil {
        return fmt.Errorf("llmd stream init: %w", err)
    }

    // Wrap with progress tracking
    trackedStream := NewTrackedStreamReader(llmdStream, o.progressTracker)
    defer trackedStream.Close()

    // Read stream
    for {
        chunk, err := trackedStream.Recv()
        // ... (progress is tracked automatically)
    }
}
```

------------------------------------------------------------------------

# # 7. Configuration Reference

# ## Environment Variables

``` bash
# llm-d mode toggle
LLMD_ENABLED=true

# Gateway URL (required when LLMD_ENABLED=true)
LLMD_GATEWAY_URL="http://llm-d-gateway.llm-d-system.svc:80"

# Timeout for llm-d requests
LLMD_TIMEOUT="30s"

# Empty line limit for SSE streams
LLMD_EMPTY_LINE_LIMIT=300

# Tier models
LLMD_MICRO_MODEL="meta-llama/Llama-3.2-1B-Instruct"
LLMD_SMALL_MODEL="meta-llama/Llama-3.1-8B-Instruct"
LLMD_BIG_MODEL="meta-llama/Llama-3.1-70B-Instruct"

# Tier endpoints (if using separate InferencePools)
LLMD_MICRO_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"
LLMD_SMALL_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"
LLMD_BIG_ENDPOINT="http://llm-d-gateway.llm-d-system.svc:80"

# Fallback to HTTP backend if llm-d fails
LLMD_FALLBACK_TO_HTTP=false
```

# ## Helm Values

``` yaml
# deploy/helm/fluxibri/values.yaml

llmd:
  enabled: true

# Gateway URL (template evaluated at runtime)
  gatewayURL: "http://{{ .Release.Name }}-gateway.{{ .Release.Namespace }}.svc:80"

# Timeout for llm-d requests
  timeout: 30s

# Tier configuration
  tiers:
    micro:
      model: "meta-llama/Llama-3.2-1B-Instruct"
      endpoint: "{{ .Values.llmd.gatewayURL }}"
    small:
      model: "meta-llama/Llama-3.1-8B-Instruct"
      endpoint: "{{ .Values.llmd.gatewayURL }}"
    big:
      model: "meta-llama/Llama-3.1-70B-Instruct"
      endpoint: "{{ .Values.llmd.gatewayURL }}"

# Fallback configuration
  fallback:
    enabled: false
    httpBackendURL: "http://ollama:11434"

# Orchestrator deployment
orchestrator:
  env:
# llm-d integration (conditional on llmd.enabled)
    {{- if .Values.llmd.enabled }}
    - name: LLMD_ENABLED
      value: "true"
    - name: LLMD_GATEWAY_URL
      value: {{ tpl .Values.llmd.gatewayURL . | quote }}
    - name: LLMD_TIMEOUT
      value: {{ .Values.llmd.timeout | quote }}
    - name: LLMD_MICRO_MODEL
      value: {{ .Values.llmd.tiers.micro.model | quote }}
    - name: LLMD_SMALL_MODEL
      value: {{ .Values.llmd.tiers.small.model | quote }}
    - name: LLMD_BIG_MODEL
      value: {{ .Values.llmd.tiers.big.model | quote }}
    {{- else }}
    - name: HTTP_BACKEND_ENABLED
      value: "true"
    - name: OLLAMA_ENDPOINT
      value: {{ .Values.ollama.endpoint | quote }}
    {{- end }}
```

------------------------------------------------------------------------

# # 8. Testing Strategy

# ## Unit Tests

**File**: `pkg/orchestrator/classifier_test.go`

``` go
package orchestrator_test

import (
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

func TestClassifyQueryComplexity(t *testing.T) {
    tests := []struct {
        name     string
        prompt   string
        expected orchestrator.TierType
    }{
        {
            name:     "short question",
            prompt:   "What is 2+2?",
            expected: orchestrator.TierMicro,
        },
        {
            name:     "code request",
            prompt:   "Write a function to reverse a string in Python",
            expected: orchestrator.TierBig,
        },
        {
            name:     "code block",
            prompt:   "Explain this code:\n```python\ndef hello():\n    print('hi')\n```",
            expected: orchestrator.TierBig,
        },
        {
            name:     "medium text",
            prompt:   "Explain quantum computing in a paragraph.",
            expected: orchestrator.TierSmall,
        },
        {
            name:     "long text",
            prompt:   strings.Repeat("a", 600),
            expected: orchestrator.TierBig,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := orchestrator.ClassifyQueryComplexity(tt.prompt)
            if result != tt.expected {
                t.Errorf("got %v, want %v", result, tt.expected)
            }
        })
    }
}
```

**File**: `pkg/orchestrator/llmd_stream_test.go`

``` go
package orchestrator_test

import (
    "context"
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
    "github.com/mfahsold/fluxibri_core/proto"
)

func TestGenerateStreamLLMD_Success(t *testing.T) {
    // Create mock llm-d client
    mockClient := &mockLLMDClient{
        chunks: []*llmd.CompletionStreamChunk{
            {Choices: []llmd.CompletionStreamChoice{{Text: "Hello"}}},
            {Choices: []llmd.CompletionStreamChoice{{Text: " world"}}},
        },
    }

    // Create orchestrator with mock client
    orch := &orchestrator.OrchestratorServer{
        llmdClient: mockClient,
        mode:       orchestrator.ModeLLMD,
    }

    // Create mock stream
    stream := &mockGenerateStream{}

    // Execute
    req := &proto.GenerateRequest{
        Prompt:    "Hi",
        MaxTokens: 10,
    }
    err := orch.GenerateStream(req, stream)

    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }

    // Verify tokens received
    if len(stream.responses) != 3 {
        t.Errorf("got %d responses, want 3", len(stream.responses))
    }
    if stream.responses[0].Content != "Hello" {
        t.Errorf("chunk 0: got %q, want %q", stream.responses[0].Content, "Hello")
    }
    if stream.responses[1].Content != " world" {
        t.Errorf("chunk 1: got %q, want %q", stream.responses[1].Content, " world")
    }
    if !stream.responses[2].Done {
        t.Errorf("final response not marked Done")
    }
}
```

# ## Integration Tests

**File**: `tests/orchestrator_llmd_integration_test.go`

``` go
package tests

import (
    "context"
    "testing"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
    "github.com/mfahsold/fluxibri_core/proto"
    "github.com/spf13/viper"
)

func TestOrchestrator_LLMDMode_RealGateway(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping integration test")
    }

    // Set up llm-d mode
    viper.Set("LLMD_ENABLED", true)
    viper.Set("LLMD_GATEWAY_URL", "http://localhost:8000")

    // Create orchestrator
    orch, err := orchestrator.NewOrchestratorServer(nil)
    if err != nil {
        t.Fatalf("new orchestrator: %v", err)
    }

    // Create request
    req := &proto.GenerateRequest{
        Prompt:    "Say hello",
        MaxTokens: 10,
    }

    // Execute with timeout
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    stream := &mockGenerateStream{ctx: ctx}
    err = orch.GenerateStream(req, stream)

    if err != nil {
        t.Fatalf("generate stream: %v", err)
    }

    // Verify response
    if len(stream.responses) == 0 {
        t.Errorf("no responses received")
    }
}
```

------------------------------------------------------------------------

# # 9. Migration Checklist

# ## Phase 1: Core Integration (2-3 hours)

-   [ ] Create `pkg/orchestrator/mode.go`
    - [ ] `InferenceMode` enum
    - [ ] `SelectMode()` function
-   [ ] Modify `pkg/orchestrator/server.go`
    - [ ] Add `llmdClient` field
    - [ ] Add `mode` field
    - [ ] Initialize llm-d client in `NewOrchestratorServer()`
-   [ ] Create `pkg/orchestrator/tier.go`
    - [ ] `TierType` enum
    - [ ] `ModelName()` method
    - [ ] Model configuration (Viper)
-   [ ] Create `pkg/orchestrator/classifier.go`
    - [ ] `ClassifyQueryComplexity()` function
    - [ ] Heuristics (length, keywords, code blocks)

# ## Phase 2: Streaming Bridge (1-2 hours)

-   [ ] Create `pkg/orchestrator/llmd_stream.go`
    - [ ] `generateStreamLLMD()` method
    - [ ] Bridge llm-d chunks to orchestrator events
    - [ ] Progress tracking integration
-   [ ] Modify `pkg/orchestrator/server.go`
    - [ ] Update `GenerateStream()` to dispatch by mode

# ## Phase 3: Error Handling (1 hour)

-   [ ] Create `pkg/orchestrator/errors.go`
    - [ ] Define orchestrator-level errors
    - [ ] `MapLLMDError()` function
-   [ ] Update cascade logic
    - [ ] Integrate `MapLLMDError()` in fallback chain

# ## Phase 4: Progress Tracking (30 min)

-   [ ] Create `pkg/orchestrator/progress_llmd.go`
    - [ ] `TrackedStreamReader` wrapper
    - [ ] `MarkTokenReceived()` on each chunk

# ## Phase 5: Configuration (30 min)

-   [ ] Update `pkg/config/config.go`
    - [ ] Add llm-d config keys
    - [ ] Set defaults
-   [ ] Update `.env.example`
    - [ ] Document llm-d variables
-   [ ] Update Helm templates
    - [ ] Add llm-d env vars to `orchestrator.yaml`
    - [ ] Use `tpl` function for dynamic values

# ## Phase 6: Testing (2 hours)

-   [ ] Unit tests
    - [ ] `classifier_test.go` (tier selection)
    - [ ] `llmd_stream_test.go` (streaming)
    - [ ] `errors_test.go` (error mapping)
-   [ ] Integration tests
    - [ ] `orchestrator_llmd_integration_test.go` (real Gateway)

------------------------------------------------------------------------

# # 10. Rollout Strategy

# ## Stage 1: Development (Local)

``` bash
# 1. Start llm-d Gateway (kind cluster)
kind create cluster --config kind-config.yaml
kubectl apply -f llmd-install.yaml

# 2. Port-forward Gateway
kubectl port-forward -n llm-d-system svc/llm-d-gateway 8000:80

# 3. Configure Fluxibri
cat >> .env.local <<EOF
LLMD_ENABLED=true
LLMD_GATEWAY_URL=http://localhost:8000
LLMD_MICRO_MODEL=meta-llama/Llama-3.2-1B-Instruct
LLMD_SMALL_MODEL=meta-llama/Llama-3.1-8B-Instruct
LLMD_BIG_MODEL=meta-llama/Llama-3.1-70B-Instruct
EOF

# 4. Rebuild Fluxibri
./scripts/quickstart.sh --force-build

# 5. Test
./fluxibri ask "What is 2+2?" # Expect: micro tier
./fluxibri ask "Write a function to reverse a string" # Expect: big tier
```

# ## Stage 2: Staging (Docker Compose)

``` yaml
# docker-compose.yml (modified)
services:
  orchestrator:
    environment:
      LLMD_ENABLED: "true"
      LLMD_GATEWAY_URL: "http://llm-d-gateway.llm-d-system.svc:80"
```

# ## Stage 3: Production (Kubernetes)

``` bash
# 1. Install llm-d operator
helm install llm-d oci://ghcr.io/substratusai/llm-d-infra --version v1.3.3

# 2. Deploy Fluxibri with llm-d enabled
helm upgrade fluxibri ./deploy/helm/fluxibri \
  --set llmd.enabled=true \
  --set llmd.gatewayURL="http://llm-d-gateway.llm-d-system.svc:80"

# 3. Verify tier routing
kubectl logs -n fluxibri deployment/orchestrator | grep "tier="
# Expected: "Query classified as tier=micro", "tier=small", "tier=big"
```

------------------------------------------------------------------------

# # Status

**Deliverable 3**: Orchestrator Integration Design Complete ✅

**Next**: Deliverable 4 - Risk Assessment Document
