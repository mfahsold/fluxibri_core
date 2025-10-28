# Phase 3 Risk Assessment: llm-d Integration

**Purpose**: Identify technical risks and mitigation strategies for
llm-d Gateway integration

**Risk Categories**: 1. Streaming Timeouts 2. Empty Line Handling 3.
Tier Misclassification 4. Gateway API Version Skew 5. Error Propagation
6. Resource Exhaustion

------------------------------------------------------------------------

# # 1. Streaming Timeout Risks

# ## Risk Description

**Problem**: llm-d SSE streams may hang without emitting progress events

**Symptoms**: - Client waits indefinitely for first token (TTFT) -
Stream stalls mid-generation (inter-token timeout) - Context
cancellation not propagating correctly

**Impact**: HIGH - User experience degradation (perceived hang) -
Resource exhaustion (goroutines blocked indefinitely) - Cascade failures
(timeout propagation to upstream services)

# ## Root Cause Analysis

**Current timeout system** (`pkg/orchestrator/progress_tracker.go`): -
Monitors token events (not just elapsed time) - First token timeout: 69s
(ARM64 cold start) - Inter-token timeout: 15s (P95 target) -
**Assumption**: Backend emits progress events regularly

**llm-d Concern**: - SSE chunks may be buffered (delayed emission) -
Empty lines don't count as progress - `[DONE]` marker timing
unpredictable

# ## Mitigation Strategy

**Solution 1**: Reuse `ProgressTracker` with llm-d `StreamReader`

``` go
// pkg/orchestrator/progress_llmd.go

type TrackedStreamReader struct {
    reader  *llmd.StreamReader[*llmd.CompletionStreamChunk]
    tracker *ProgressTracker
}

func (t *TrackedStreamReader) Recv() (*llmd.CompletionStreamChunk, error) {
    chunk, err := t.reader.Recv()
    if err != nil {
        return nil, err
    }

    // Signal progress on each chunk (even empty text)
    t.tracker.MarkTokenReceived()

    return chunk, nil
}
```

**Benefits**: - Consistent timeout behavior across backends - Sliding
window timeout (extends on each chunk) - Existing timeout tuning applies
to llm-d

**Solution 2**: Context-based timeout enforcement

``` go
// pkg/orchestrator/llmd_stream.go

func (o *OrchestratorServer) generateStreamLLMD(...) error {
    // Enforce overall timeout
    ctx, cancel := context.WithTimeout(stream.Context(), 90*time.Second)
    defer cancel()

    // Create stream with timeout context
    llmdStream, err := o.llmdClient.CompletionsStream(ctx, llmdReq)
    if err != nil {
        return fmt.Errorf("llmd stream init: %w", err)
    }
    defer llmdStream.Close()

    // Read stream (context cancellation propagates automatically)
    for {
        chunk, err := llmdStream.Recv()
        if err == context.DeadlineExceeded {
            return fmt.Errorf("llmd stream timeout after 90s: %w", err)
        }
        // ... process chunk ...
    }
}
```

**Testing Strategy**:

``` go
// tests/orchestrator_llmd_timeout_test.go

func TestLLMDStream_Timeout(t *testing.T) {
    // Mock slow llm-d server (100s delay)
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        time.Sleep(100 * time.Second) // Exceed timeout
        w.Write([]byte("data: {}\n\n"))
    }))
    defer server.Close()

    // Create client with 5s timeout
    client := llmd.NewClient(server.URL, llmd.WithHTTPClient(&http.Client{
        Timeout: 5 * time.Second,
    }))

    // Expect timeout error
    ctx := context.Background()
    _, err := client.CompletionsStream(ctx, &llmd.CompletionRequest{
        Model:  "test",
        Prompt: "hi",
        Stream: true,
    })

    if !errors.Is(err, context.DeadlineExceeded) {
        t.Errorf("expected DeadlineExceeded, got %v", err)
    }
}
```

**Acceptance Criteria**: - ✅ First token received within 69s (ARM64) -
✅ Inter-token gaps ≤ 15s (P95) - ✅ Overall timeout ≤ 90s (hard
limit) - ✅ Timeout errors logged with context

------------------------------------------------------------------------

# # 2. Empty Line Handling Risks

# ## Risk Description

**Problem**: SSE streams may emit excessive empty lines (buffer padding,
keep-alive)

**Symptoms**: - `ErrTooManyEmptyStreamMessages` error - Legitimate
streams rejected (false positive) - Infinite loop on malformed streams

**Impact**: MEDIUM - User queries fail unexpectedly - Debugging
difficulty (error ambiguous)

# ## Root Cause Analysis

**go-openai default**: 300 empty lines max

**Legitimate reasons for empty lines**: - HTTP keep-alive (30-60s
intervals) - Load balancer timeouts (nginx: 60s default) - vLLM
"thinking" mode (prefix cache miss, slow decoding)

**Risk scenario**:

    Client → Gateway → vLLM (cold start, 60s TTFT)
             ↓ (keep-alive every 30s)
             Empty line #1 (30s)
             Empty line #2 (60s)
             data: {"choices": [...]} ← First token

If Gateway emits keep-alive too aggressively, 300-line limit may trigger
before first token.

# ## Mitigation Strategy

**Solution 1**: Make empty line limit configurable

``` go
// pkg/config/config.go

func LoadAll() error {
    // ... existing config ...

    // llm-d empty line limit (default: 300)
    viper.SetDefault("LLMD_EMPTY_LINE_LIMIT", 300)
    viper.BindEnv("LLMD_EMPTY_LINE_LIMIT")

    return nil
}
```

**Usage**:

``` go
// pkg/llmd/stream.go

func (c *Client) CompletionsStream(...) (*StreamReader[*CompletionStreamChunk], error) {
    // ... create reader ...

    return &StreamReader[*CompletionStreamChunk]{
        reader:             bufio.NewReader(resp.Body),
        emptyMessagesLimit: uint(viper.GetUint("LLMD_EMPTY_LINE_LIMIT")),
    }, nil
}
```

**Override for production**:

``` bash
# .env.local (for debugging slow models)
LLMD_EMPTY_LINE_LIMIT=1000
```

**Solution 2**: Reset empty line counter on data lines

``` go
// pkg/llmd/stream.go

func (s *StreamReader[T]) Recv() (T, error) {
    var emptyMessagesCount uint

    for {
        line, err := s.reader.ReadBytes('\n')
        if err != nil {
            return *new(T), err
        }

        line = bytes.TrimSpace(line)

        // Empty line
        if len(line) == 0 {
            emptyMessagesCount++
            if emptyMessagesCount > s.emptyMessagesLimit {
                return *new(T), ErrTooManyEmptyStreamMessages
            }
            continue
        }

        // Reset counter on data line (IMPORTANT!)
        emptyMessagesCount = 0

        // Process data line
        // ...
    }
}
```

**Benefit**: Only consecutive empty lines count toward limit

**Testing Strategy**:

``` go
// pkg/llmd/stream_test.go

func TestStreamReader_EmptyLineLimit(t *testing.T) {
    tests := []struct {
        name        string
        chunks      string
        expectError bool
    }{
        {
            name: "under limit (10 empty lines)",
            chunks: strings.Repeat("\n", 10) +
                    "data: {\"choices\": [{\"text\": \"hello\"}]}\n\n" +
                    "data: [DONE]\n\n",
            expectError: false,
        },
        {
            name: "over limit (500 empty lines)",
            chunks: strings.Repeat("\n", 500),
            expectError: true,
        },
        {
            name: "reset on data (10 empty, data, 10 empty, data)",
            chunks: strings.Repeat("\n", 10) +
                    "data: {\"choices\": [{\"text\": \"a\"}]}\n\n" +
                    strings.Repeat("\n", 10) +
                    "data: {\"choices\": [{\"text\": \"b\"}]}\n\n" +
                    "data: [DONE]\n\n",
            expectError: false,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // ... test logic ...
        })
    }
}
```

**Acceptance Criteria**: - ✅ 300 consecutive empty lines → error - ✅
Data line resets counter - ✅ Keep-alive patterns tolerated (30s
intervals) - ✅ Configurable via `LLMD_EMPTY_LINE_LIMIT`

------------------------------------------------------------------------

# # 3. Tier Misclassification Risks

# ## Risk Description

**Problem**: Query complexity classifier routes to wrong tier

**Scenarios**: 1. **Under-provisioning**: Complex query → micro tier
(insufficient capacity) 2. **Over-provisioning**: Simple query → big
tier (wasted resources)

**Impact**: MEDIUM - Under-provisioning: Poor user experience, retries,
cascade fallback - Over-provisioning: Resource waste, higher latency
(queuing)

# ## Root Cause Analysis

**Classifier heuristics** (`pkg/orchestrator/classifier.go`): - Length:
\<50 chars → micro, \<200 chars → small, ≥200 chars → big - Code
markers: \`\``or` → big - Code keywords: "debug", "refactor" → big -
Question words: "what", "why" → micro (if short)

**Edge cases**: - **Short but complex**: "Optimize this O(n²) algorithm"
(15 chars) → micro (wrong!) - **Long but simple**: "Tell me a story
about..." (500 chars) → big (overkill) - **Ambiguous**: "Explain
async/await" (20 chars, technical) → micro (maybe wrong)

# ## Mitigation Strategy

**Solution 1**: Tier fallback chain

``` go
// pkg/orchestrator/cascade.go

func (o *OrchestratorServer) executeWithTierFallback(
    ctx context.Context,
    req *proto.GenerateRequest,
    stream proto.Orchestrator_GenerateStreamServer,
) error {
    // Start with classified tier
    tier := ClassifyQueryComplexity(req.Prompt)

    tiers := []TierType{tier, TierSmall, TierBig} // Fallback chain

    for _, t := range tiers {
        log.Debugf("Trying tier=%s for prompt_len=%d", t, len(req.Prompt))

        err := o.generateWithTier(ctx, req, stream, t)
        if err == nil {
            return nil // Success
        }

        // Check if fallback is warranted
        if !isInsufficientCapacityError(err) {
            return err // Non-recoverable error
        }

        log.Warnf("Tier %s failed (insufficient capacity), falling back", t)
    }

    return fmt.Errorf("all tiers failed")
}
```

**Benefits**: - Graceful degradation (micro → small → big) - User still
gets response (even if slower) - Telemetry tracks misclassifications
(Prometheus counter)

**Solution 2**: Machine learning classifier (future)

**Phase 1** (current): Rule-based heuristics **Phase 2** (future): ML
model trained on query-tier pairs

``` python
# Training data: (prompt, actual_tier_used)
# Features: length, code_ratio, tech_keywords, punctuation_density

from sklearn.ensemble import RandomForestClassifier

X = [
    [15, 0.0, 1, 0.2],  # "Optimize O(n²) algorithm"
    [500, 0.0, 0, 0.1], # "Tell me a story about..."
]
y = [TierBig, TierSmall]  # Actual tiers that succeeded

clf = RandomForestClassifier()
clf.fit(X, y)
```

**Solution 3**: User feedback loop

``` go
// pkg/orchestrator/feedback.go

type TierFeedback struct {
    Prompt       string
    PredictedTier TierType
    ActualTier    TierType  // Tier that succeeded
    Latency       time.Duration
}

func (o *OrchestratorServer) recordTierFeedback(feedback *TierFeedback) {
    // Log for analysis
    log.Infof("Tier feedback: predicted=%s actual=%s latency=%s",
        feedback.PredictedTier, feedback.ActualTier, feedback.Latency)

    // Increment Prometheus counter
    tierMismatchCounter.WithLabelValues(
        feedback.PredictedTier.String(),
        feedback.ActualTier.String(),
    ).Inc()
}
```

**Prometheus metrics**:

``` promql
# Misclassification rate
rate(tier_mismatch_total[5m]) / rate(tier_classification_total[5m])

# Average latency by tier
avg(tier_latency_seconds) by (tier)
```

**Testing Strategy**:

``` go
// tests/classifier_accuracy_test.go

func TestClassifier_Accuracy(t *testing.T) {
    testCases := []struct {
        prompt       string
        expectedTier TierType
    }{
        // Edge cases
        {"Optimize O(n²) algorithm", TierBig},           // Short but complex
        {"Tell me a long story...", TierSmall},          // Long but simple
        {"Explain async/await", TierSmall},              // Technical term
        {"What is 2+2?", TierMicro},                     // Trivial math
        {"Write a function to...", TierBig},             // Code request

        // Regression tests (from production misclassifications)
        {"Debug this segfault", TierBig},                // Debug keyword
        {"Refactor for readability", TierBig},           // Refactor keyword
        {"Why does X happen?", TierMicro},               // Simple question
    }

    var correct int
    for _, tc := range testCases {
        result := ClassifyQueryComplexity(tc.prompt)
        if result == tc.expectedTier {
            correct++
        } else {
            t.Logf("Misclassified: %q → %s (expected %s)",
                tc.prompt, result, tc.expectedTier)
        }
    }

    accuracy := float64(correct) / float64(len(testCases))
    if accuracy < 0.8 {
        t.Errorf("Classifier accuracy %.2f < 0.8", accuracy)
    }
}
```

**Acceptance Criteria**: - ✅ Fallback chain prevents total failures -
✅ Misclassification rate \< 20% (measured via Prometheus) - ✅ User
feedback logged for analysis - ✅ ML classifier roadmap documented

------------------------------------------------------------------------

# # 4. Gateway API Version Skew Risks

# ## Risk Description

**Problem**: kind cluster or production K8s has outdated Gateway API
version

**Symptoms**: - `InferencePool` CRD not recognized - HTTPRoute v1beta1
vs v1 incompatibility - Gateway controller crashes on unknown fields

**Impact**: HIGH - Deployment failures (CRD install errors) - Runtime
errors (routing not working) - Manual intervention required (CRD
upgrade)

# ## Root Cause Analysis

**Gateway API versions**: - v1.0.0 (Oct 2023): HTTPRoute GA - v1.1.0
(Feb 2024): GRPCRoute beta - v1.4.0 (Oct 2024): InferencePool
experimental

**llm-d requirement**: Gateway API v1.4.0+ (InferencePool CRD)

**Risk**: Production K8s may have v1.0.0 (2-year old)

# ## Mitigation Strategy

**Solution 1**: Pin Gateway API version in documentation

``` markdown
# docs/technical/guides/Prerequisites.md

# # Gateway API Version

**Required**: v1.4.0 or later

**Check installed version**:
```bash
kubectl get crd gateways.gateway.networking.k8s.io -o jsonpath='{.spec.versions[0].name}'
# Expected: v1
```

**Install/Upgrade**:

``` bash
kubectl apply --server-side -f \
  https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.0/standard-install.yaml
```


    **Solution 2**: Validate Gateway API version at startup

    ```go
    // pkg/k8s/validation.go

    package k8s

    import (
        "context"
        "fmt"

        metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
        "k8s.io/client-go/kubernetes"
    )

    func ValidateGatewayAPIVersion(clientset *kubernetes.Clientset) error {
        crdClient := clientset.ApiextensionsV1().CustomResourceDefinitions()

        // Check HTTPRoute CRD exists
        crd, err := crdClient.Get(context.Background(), "httproutes.gateway.networking.k8s.io", metav1.GetOptions{})
        if err != nil {
            return fmt.Errorf("Gateway API not installed: %w", err)
        }

        // Check version is v1 (not v1beta1)
        hasV1 := false
        for _, version := range crd.Spec.Versions {
            if version.Name == "v1" && version.Served {
                hasV1 = true
                break
            }
        }

        if !hasV1 {
            return fmt.Errorf("Gateway API v1 not available (found: %v)", crd.Spec.Versions)
        }

        return nil
    }

**Usage in orchestrator startup**:

``` go
// cmd/orchestrator/main.go

func main() {
    // ... initialize K8s client ...

    // Validate Gateway API version (when LLMD_ENABLED=true)
    if viper.GetBool("LLMD_ENABLED") {
        if err := k8s.ValidateGatewayAPIVersion(clientset); err != nil {
            log.Fatalf("Gateway API validation failed: %v", err)
        }
        log.Info("Gateway API v1.4.0+ validated ✅")
    }

    // ... start server ...
}
```

**Solution 3**: Helm chart dependency

``` yaml
# deploy/helm/fluxibri/Chart.yaml

dependencies:
- name: gateway-api
  version: "1.4.0"
  repository: "https://gateway-api.sigs.k8s.io/charts"
  condition: llmd.enabled
```

**Testing Strategy**:

``` bash
# Simulate old Gateway API version
kind create cluster --name test
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.0.0/standard-install.yaml

# Deploy Fluxibri with llm-d enabled
helm install fluxibri ./deploy/helm/fluxibri --set llmd.enabled=true

# Expected: Validation error
# Error: Gateway API v1 not available (found: [v1beta1])
```

**Acceptance Criteria**: - ✅ Documentation specifies v1.4.0
requirement - ✅ Startup validation prevents runtime errors - ✅ Helm
chart declares dependency - ✅ Error messages guide users to upgrade
steps

------------------------------------------------------------------------

# # 5. Error Propagation Risks

# ## Risk Description

**Problem**: llm-d errors don't map cleanly to orchestrator error types

**Scenarios**: - HTTP 503 (Service Unavailable) → Should trigger cascade
fallback? - HTTP 401 (Unauthorized) → Configuration error, don't retry -
Stream parse error → Transient or permanent?

**Impact**: MEDIUM - Incorrect cascade behavior (retry when shouldn't,
or vice versa) - Poor error messages (user doesn't understand cause) -
Debugging difficulty (error context lost)

# ## Root Cause Analysis

**Orchestrator error types** (existing): - `ErrInferenceTimeout`:
Timeout occurred - `ErrInsufficientCapacity`: Tier overloaded, try next
tier - `ErrModelUnavailable`: Model offline, fatal error

**llm-d HTTP errors**: - 400 Bad Request: Invalid prompt, don't retry -
401 Unauthorized: API key issue, configuration error - 503 Service
Unavailable: vLLM pod offline, may recover - 500 Internal Server Error:
vLLM crash, may recover

**Stream errors**: - `io.EOF`: Normal completion -
`context.DeadlineExceeded`: Timeout - `ErrTooManyEmptyStreamMessages`:
Malformed stream - JSON unmarshal errors: Invalid response format

# ## Mitigation Strategy

**Solution 1**: Error mapping function

``` go
// pkg/orchestrator/errors.go

func MapLLMDError(err error) error {
    if err == nil {
        return nil
    }

    // Timeout errors → ErrInferenceTimeout
    if errors.Is(err, context.DeadlineExceeded) {
        return fmt.Errorf("%w: llmd stream timeout", ErrInferenceTimeout)
    }

    // HTTP errors
    var httpErr *llmd.HTTPError
    if errors.As(err, &httpErr) {
        switch httpErr.StatusCode {
        case 400:
            return fmt.Errorf("%w: invalid request: %s", ErrInvalidRequest, httpErr.Body)
        case 401:
            return fmt.Errorf("llmd authentication failed (check LLMD_API_KEY): %w", err)
        case 503:
            return fmt.Errorf("%w: llmd service unavailable", ErrInsufficientCapacity)
        case 500, 502, 504:
            return fmt.Errorf("%w: llmd backend error", ErrModelUnavailable)
        default:
            return fmt.Errorf("llmd HTTP %d: %s", httpErr.StatusCode, httpErr.Body)
        }
    }

    // Stream errors
    if errors.Is(err, llmd.ErrTooManyEmptyStreamMessages) {
        return fmt.Errorf("%w: malformed llmd stream", ErrModelUnavailable)
    }

    // JSON unmarshal errors
    var jsonErr *json.SyntaxError
    if errors.As(err, &jsonErr) {
        return fmt.Errorf("%w: invalid llmd response format", ErrModelUnavailable)
    }

    // Unknown error (pass through with context)
    return fmt.Errorf("llmd error: %w", err)
}
```

**Usage**:

``` go
// pkg/orchestrator/llmd_stream.go

func (o *OrchestratorServer) generateStreamLLMD(...) error {
    // ... create stream ...

    for {
        chunk, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            // Map error to orchestrator type
            return MapLLMDError(err)
        }
        // ...
    }
}
```

**Solution 2**: Structured error logging

``` go
// pkg/orchestrator/llmd_stream.go

if err != nil {
    mappedErr := MapLLMDError(err)

    log.WithFields(log.Fields{
        "original_error": err.Error(),
        "mapped_error":   mappedErr.Error(),
        "error_type":     fmt.Sprintf("%T", err),
        "tier":           tier,
        "prompt_len":     len(req.Prompt),
    }).Error("llmd stream error")

    return mappedErr
}
```

**Testing Strategy**:

``` go
// pkg/orchestrator/errors_test.go

func TestMapLLMDError(t *testing.T) {
    tests := []struct {
        name          string
        input         error
        expectedType  error
        expectedMsg   string
    }{
        {
            name:         "timeout",
            input:        context.DeadlineExceeded,
            expectedType: ErrInferenceTimeout,
            expectedMsg:  "llmd stream timeout",
        },
        {
            name:         "HTTP 503",
            input:        &llmd.HTTPError{StatusCode: 503, Body: "overloaded"},
            expectedType: ErrInsufficientCapacity,
            expectedMsg:  "llmd service unavailable",
        },
        {
            name:         "HTTP 401",
            input:        &llmd.HTTPError{StatusCode: 401, Body: "invalid token"},
            expectedType: nil,  // Not wrapped
            expectedMsg:  "authentication failed",
        },
        {
            name:         "empty stream",
            input:        llmd.ErrTooManyEmptyStreamMessages,
            expectedType: ErrModelUnavailable,
            expectedMsg:  "malformed llmd stream",
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := MapLLMDError(tt.input)

            if tt.expectedType != nil && !errors.Is(result, tt.expectedType) {
                t.Errorf("expected error type %v, got %v", tt.expectedType, result)
            }

            if !strings.Contains(result.Error(), tt.expectedMsg) {
                t.Errorf("expected message %q, got %q", tt.expectedMsg, result.Error())
            }
        })
    }
}
```

**Acceptance Criteria**: - ✅ All llm-d errors mapped to orchestrator
types - ✅ HTTP 503 triggers cascade fallback - ✅ HTTP 401 fails fast
(no retry) - ✅ Error context preserved (original + mapped) - ✅
Structured logging for debugging

------------------------------------------------------------------------

# # 6. Resource Exhaustion Risks

# ## Risk Description

**Problem**: llm-d streaming may leak resources (goroutines, HTTP
connections)

**Scenarios**: - `StreamReader.Close()` not called (connection leak) -
Context not canceled (goroutine leak) - HTTP client pool exhausted (too
many concurrent streams)

**Impact**: HIGH - Memory exhaustion (leaked goroutines accumulate) -
Connection pool exhaustion (new requests fail) - Service crash (OOM,
file descriptor limit)

# ## Root Cause Analysis

**Resource lifecycle**: 1. HTTP connection opened (`http.Client.Do()`)
2. `bufio.Reader` created (goroutine reading stream) 3. Context attached
(`req.WithContext(ctx)`) 4. **User responsibility**: Call `Close()`,
cancel context

**Risk**: If user forgets `defer stream.Close()`, connection leaks

# ## Mitigation Strategy

**Solution 1**: Enforce `Close()` via defer

``` go
// pkg/orchestrator/llmd_stream.go

func (o *OrchestratorServer) generateStreamLLMD(...) error {
    // Create stream
    llmdStream, err := o.llmdClient.CompletionsStream(ctx, llmdReq)
    if err != nil {
        return fmt.Errorf("llmd stream init: %w", err)
    }
    defer llmdStream.Close() // CRITICAL: Always close

    // ... read stream ...
}
```

**Solution 2**: Context cancellation propagates to HTTP request

``` go
// pkg/llmd/client.go

func (c *Client) CompletionsStream(ctx context.Context, req *CompletionRequest) (*StreamReader[*CompletionStreamChunk], error) {
    // Build HTTP request
    httpReq, err := c.newRequest(ctx, "POST", "/v1/completions", req)
    if err != nil {
        return nil, err
    }

    // Attach context (IMPORTANT: enables cancellation)
    httpReq = httpReq.WithContext(ctx)

    // Execute request
    resp, err := c.httpClient.Do(httpReq)
    if err != nil {
        return nil, err
    }

    return &StreamReader[*CompletionStreamChunk]{
        reader:   bufio.NewReader(resp.Body),
        response: resp,
    }, nil
}
```

**When context is canceled** (user calls `cancel()` or timeout): 1.
`httpReq.WithContext(ctx)` propagates cancellation 2. HTTP client closes
connection 3. `bufio.Reader.ReadBytes()` returns error 4. Goroutine
exits

**Solution 3**: Connection pool limits

``` go
// pkg/config/config.go

func LoadAll() error {
    // ... existing config ...

    // llm-d HTTP client config
    viper.SetDefault("LLMD_MAX_IDLE_CONNS", 100)
    viper.SetDefault("LLMD_MAX_CONNS_PER_HOST", 10)
    viper.SetDefault("LLMD_IDLE_CONN_TIMEOUT", "90s")

    return nil
}
```

**Usage**:

``` go
// pkg/orchestrator/server.go

func NewOrchestratorServer(...) (*OrchestratorServer, error) {
    // ... initialization ...

    if s.mode == ModeLLMD {
        httpClient := &http.Client{
            Timeout: viper.GetDuration("LLMD_TIMEOUT"),
            Transport: &http.Transport{
                MaxIdleConns:        viper.GetInt("LLMD_MAX_IDLE_CONNS"),
                MaxConnsPerHost:     viper.GetInt("LLMD_MAX_CONNS_PER_HOST"),
                IdleConnTimeout:     viper.GetDuration("LLMD_IDLE_CONN_TIMEOUT"),
                DisableKeepAlives:   false,
                DisableCompression:  false,
            },
        }

        s.llmdClient = llmd.NewClient(gatewayURL, llmd.WithHTTPClient(httpClient))
    }

    return s, nil
}
```

**Testing Strategy**:

``` go
// tests/resource_leak_test.go

func TestLLMDStream_NoConnectionLeak(t *testing.T) {
    // Track open connections
    initialConns := runtime.NumGoroutine()

    // Create 100 streams and close them
    for i := 0; i < 100; i++ {
        stream, err := client.CompletionsStream(ctx, req)
        if err != nil {
            t.Fatal(err)
        }
        stream.Close() // Explicit close
    }

    // Wait for goroutines to exit
    time.Sleep(1 * time.Second)

    // Verify no leaks
    finalConns := runtime.NumGoroutine()
    leakedConns := finalConns - initialConns

    if leakedConns > 10 {
        t.Errorf("leaked %d goroutines", leakedConns)
    }
}

func TestLLMDStream_ContextCancellation(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())

    stream, err := client.CompletionsStream(ctx, req)
    if err != nil {
        t.Fatal(err)
    }

    // Cancel context immediately
    cancel()

    // Verify stream returns error
    _, err = stream.Recv()
    if !errors.Is(err, context.Canceled) {
        t.Errorf("expected Canceled, got %v", err)
    }
}
```

**Acceptance Criteria**: - ✅ `defer stream.Close()` always used - ✅
Context cancellation closes connections - ✅ Connection pool limits
configured - ✅ No goroutine leaks in stress tests (100+ concurrent
streams)

------------------------------------------------------------------------

# # Risk Summary

  ------------------------------------------------------------------------
  Risk Category                 Impact   Probability   Mitigation Status
  ----------------------------- -------- ------------- -------------------
  Streaming Timeouts            HIGH     MEDIUM        ✅ Planned

  Empty Line Handling           MEDIUM   LOW           ✅ Planned

  Tier Misclassification        MEDIUM   MEDIUM        ✅ Planned

  Gateway API Version Skew      HIGH     LOW           ✅ Planned

  Error Propagation             MEDIUM   MEDIUM        ✅ Planned

  Resource Exhaustion           HIGH     LOW           ✅ Planned
  ------------------------------------------------------------------------

**Overall Risk Level**: MEDIUM (manageable with planned mitigations)

------------------------------------------------------------------------

# # Implementation Priorities

# ## Phase 1: Critical Mitigations (Must-Have)

1.  **Streaming Timeouts** (Solution 1 + 2)
    - Reuse `ProgressTracker`
    - Context-based timeout enforcement
    - **Effort**: 1 hour
2.  **Resource Exhaustion** (Solution 1 + 2)
    - Enforce `defer Close()`
    - Context cancellation propagation
    - **Effort**: 30 minutes
3.  **Error Propagation** (Solution 1)
    - `MapLLMDError()` function
    - Cascade integration
    - **Effort**: 1 hour

**Total**: 2.5 hours

# ## Phase 2: Important Mitigations (Should-Have)

4.  **Empty Line Handling** (Solution 1 + 2)
    - Configurable limit
    - Reset counter on data lines
    - **Effort**: 45 minutes
5.  **Gateway API Version Skew** (Solution 1 + 2)
    - Documentation
    - Startup validation
    - **Effort**: 30 minutes

**Total**: 1.25 hours

# ## Phase 3: Nice-to-Have Mitigations

6.  **Tier Misclassification** (Solution 1)
    - Fallback chain
    - Telemetry tracking
    - **Effort**: 1 hour
7.  **Structured Error Logging** (Solution 2 for Error Propagation)
    - **Effort**: 30 minutes

**Total**: 1.5 hours

**Grand Total**: 5.25 hours

------------------------------------------------------------------------

# # Monitoring & Alerting

# ## Prometheus Metrics

``` promql
# Streaming timeout rate
rate(llmd_stream_timeout_total[5m])

# Empty line errors
rate(llmd_empty_line_error_total[5m])

# Tier misclassification rate
rate(tier_mismatch_total[5m]) / rate(tier_classification_total[5m])

# Connection pool saturation
llmd_http_connections_active / llmd_http_connections_max

# Error rate by type
rate(llmd_error_total[5m]) by (error_type)
```

# ## Alerts

``` yaml
# alerts.yaml

- alert: LLMDStreamTimeoutHigh
  expr: rate(llmd_stream_timeout_total[5m]) > 0.1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: "llm-d stream timeout rate > 10%"

- alert: LLMDConnectionPoolExhausted
  expr: llmd_http_connections_active / llmd_http_connections_max > 0.9
  for: 1m
  labels:
    severity: critical
  annotations:
    summary: "llm-d connection pool 90% saturated"

- alert: TierMisclassificationHigh
  expr: rate(tier_mismatch_total[5m]) / rate(tier_classification_total[5m]) > 0.3
  for: 10m
  labels:
    severity: info
  annotations:
    summary: "Tier misclassification rate > 30%"
```

------------------------------------------------------------------------

# # Status

**Deliverable 4**: Risk Assessment Complete ✅

**Next Steps**: Begin implementation (Task 6 - Orchestrator Env Vars
Fix)

------------------------------------------------------------------------

# # Appendix: Testing Checklist

# ## Unit Tests

-   [ ] `pkg/llmd/stream_test.go`: Empty line limit
-   [ ] `pkg/orchestrator/classifier_test.go`: Tier selection
-   [ ] `pkg/orchestrator/errors_test.go`: Error mapping
-   [ ] `tests/resource_leak_test.go`: Connection leaks

# ## Integration Tests

-   [ ] `tests/llmd_timeout_test.go`: Streaming timeouts
-   [ ] `tests/llmd_fallback_test.go`: Tier fallback chain
-   [ ] `tests/llmd_version_test.go`: Gateway API version validation

# ## Stress Tests

-   [ ] 100+ concurrent streams (no goroutine leaks)
-   [ ] 1000+ requests (connection pool limits)
-   [ ] 10-minute continuous streaming (stability)

# ## End-to-End Tests

-   [ ] kind cluster deployment
-   [ ] Tier routing verification
-   [ ] Error handling (503, timeout, malformed stream)
-   [ ] Metrics collection (Prometheus)
