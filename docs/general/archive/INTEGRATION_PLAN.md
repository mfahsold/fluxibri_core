# Fluxibri Integration and Robustness Plan

# # Current State Analysis

# ## ✅ What Works

1.  **Core Orchestrator**: Worker cascade, energy-aware routing, query
    classification
2.  **Warp-Core**: Vector store, RAG retrieval, PCA+PQ compression
3.  **Backend Adapters**: LocalAI, Ollama, llama.cpp abstractions exist
4.  **Docker Deployment**: Compose files for multi-node setup
5.  **Warp-Core MCP**: Inspection/debugging via Claude Desktop

# ## ❌ Critical Gaps

# ### 1. **Streaming Not Implemented** (HIGH PRIORITY)

**File**: `pkg/orchestrator/inference_client.go:205`

    // TODO: Implement streaming support by parsing NDJSON stream and calling callback per token.

**Impact**: No token-by-token streaming = poor UX, can't cancel
generation early **Affected**: All inference backends (LocalAI, Ollama,
llama.cpp)

# ### 2. **Error Classification Missing** (HIGH PRIORITY)

**File**: `pkg/orchestrator/inference_backend.go:190-201`

    // TODO: Implement proper error classification
    // TODO: Implement HTTP status code checking

**Impact**: Can't distinguish retryable vs fatal errors, breaks circuit
breaker logic **Affected**: All backend health checks, retry logic

# ### 3. **LocalAI Frontend Integration** (CRITICAL)

**Issue**: LocalAI runs independently, doesn't know about Fluxibri
orchestration **Impact**: - Direct LocalAI calls bypass energy-aware
routing - No worker tier selection - No Honey Badger integration -
Metrics not tracked

# ### 4. **Health Checks Incomplete** (MEDIUM PRIORITY)

**File**: Docker compose files have health checks but orchestrator
doesn't use them properly **Impact**: Services start before dependencies
ready, cascading failures

# ### 5. **Metrics Disabled** (MEDIUM PRIORITY)

**File**: `pkg/orchestrator/server.go:1196,1249,1287,1309`

    // TODO: Re-enable when metrics package updated

**Impact**: No observability, can't debug performance issues

# ### 6. **Web Research + CoT Disabled** (LOW PRIORITY)

**File**: `pkg/orchestrator/server.go:834`

    // TODO: Enable web research and CoT steering for expert mode

**Impact**: Expert mode doesn't use full capabilities

# # Prioritized Action Plan

# ## Phase 1: Critical Path Fixes (Week 1) ⚡

# ### 1.1 Implement Streaming Support

**Priority**: CRITICAL **Effort**: 2-3 hours **Files**: -
`pkg/orchestrator/inference_client.go` -
`pkg/backends/localai/client.go` (if exists) -
`pkg/backends/ollama/adapter.go`

**Tasks**:

``` go
// 1. Add NDJSON streaming parser
func parseSSEStream(reader io.Reader, callback func(token string) bool) error {
    scanner := bufio.NewScanner(reader)
    for scanner.Scan() {
        line := scanner.Text()
        if !strings.HasPrefix(line, "data: ") {
            continue
        }
        data := strings.TrimPrefix(line, "data: ")
        if data == "[DONE]" {
            break
        }
        var chunk StreamChunk
        if err := json.Unmarshal([]byte(data), &chunk); err != nil {
            continue
        }
        if !callback(chunk.Choices[0].Delta.Content) {
            break
        }
    }
    return scanner.Err()
}

// 2. Implement GenerateStream for each backend
func (c *LocalAIClient) GenerateStream(ctx context.Context, req GenerateRequest, callback func(string) bool) error {
    req.Stream = true
    resp, err := c.doRequest(ctx, req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    return parseSSEStream(resp.Body, callback)
}
```

**Success Criteria**: - \[ \] Token-by-token streaming works for
LocalAI - \[ \] Token-by-token streaming works for Ollama - \[ \]
Context cancellation aborts stream immediately - \[ \] Test:
`go test ./pkg/orchestrator -run TestStreaming`

# ### 1.2 Implement Error Classification

**Priority**: CRITICAL **Effort**: 1-2 hours **Files**: -
`pkg/orchestrator/inference_backend.go` - `pkg/orchestrator/errors.go`
(new)

**Tasks**:

``` go
// 1. Define error types
type ErrorType int

const (
    ErrorRetryable   ErrorType = iota  // 429, 503, network timeout
    ErrorFatal                          // 400, 401, 404
    ErrorCancelled                      // Context cancelled
    ErrorCircuitOpen                    // Circuit breaker tripped
)

type InferenceError struct {
    Type       ErrorType
    StatusCode int
    Message    string
    Cause      error
}

// 2. Classify HTTP errors
func ClassifyError(statusCode int, err error) *InferenceError {
    switch {
    case statusCode == 429, statusCode == 503:
        return &InferenceError{Type: ErrorRetryable, StatusCode: statusCode}
    case statusCode >= 400 && statusCode < 500:
        return &InferenceError{Type: ErrorFatal, StatusCode: statusCode}
    case errors.Is(err, context.Canceled):
        return &InferenceError{Type: ErrorCancelled}
    default:
        return &InferenceError{Type: ErrorRetryable, Cause: err}
    }
}

// 3. Add to Health() method
func (c *LocalAIClient) Health(ctx context.Context) error {
    resp, err := c.client.Get(c.baseURL + "/health")
    if err != nil {
        return ClassifyError(0, err)
    }
    defer resp.Body.Close()
    if resp.StatusCode != 200 {
        return ClassifyError(resp.StatusCode, fmt.Errorf("health check failed"))
    }
    return nil
}
```

**Success Criteria**: - \[ \] All backend errors classified correctly -
\[ \] Retryable errors trigger exponential backoff - \[ \] Fatal errors
fail fast - \[ \] Circuit breaker uses error types

# ### 1.3 Fix Health Check Dependencies

**Priority**: HIGH **Effort**: 1 hour **Files**: -
`pkg/orchestrator/server.go` - `deploy/compose/docker-compose.yml`

**Tasks**:

``` go
// 1. Add startup health check loop
func (s *Server) WaitForDependencies(ctx context.Context) error {
    checks := map[string]func() error{
        "redis": s.redisClient.Ping,
        "warp-core": func() error { return s.retriever.HealthCheck(ctx) },
        "embedding": func() error { return s.embedder.Health(ctx) },
    }

    for name, check := range checks {
        if err := retry.Do(check, retry.Attempts(30), retry.Delay(time.Second)); err != nil {
            return fmt.Errorf("%s unhealthy: %w", name, err)
        }
        logging.Logger.Sugar().Infof("✓ %s ready", name)
    }
    return nil
}

// 2. Call before starting server
func main() {
    server := orchestrator.NewServer(cfg)
    if err := server.WaitForDependencies(context.Background()); err != nil {
        log.Fatal(err)
    }
    server.Start()
}
```

**Success Criteria**: - \[ \] Orchestrator waits for Redis before
starting - \[ \] Orchestrator waits for Warp-Core before accepting
queries - \[ \] Health endpoints return proper status codes - \[ \]
Docker healthchecks pass before traffic routed

# ## Phase 2: LocalAI Frontend Integration (Week 1-2) 🔌

# ### 2.1 Create Fluxibri LocalAI Middleware

**Priority**: CRITICAL **Effort**: 4-6 hours **New Files**: -
`pkg/localai_middleware/interceptor.go` -
`pkg/localai_middleware/router.go`

**Design**:

    User → LocalAI Frontend → Fluxibri Middleware → Orchestrator → Worker (LocalAI Backend)
                                    ↓
                             Energy-Aware Routing
                             Worker Tier Selection
                             Metrics Collection

**Tasks**:

``` go
// 1. HTTP middleware that intercepts LocalAI requests
type FluxibriMiddleware struct {
    orchestrator *orchestrator.Server
    localAIURL   string // Fallback if orchestrator unavailable
}

func (m *FluxibriMiddleware) HandleChatCompletion(w http.ResponseWriter, r *http.Request) {
    // Parse OpenAI-compatible request
    var req openai.ChatCompletionRequest
    json.NewDecoder(r.Body).Decode(&req)

    // Route through Fluxibri orchestrator
    orchReq := orchestrator.GenerateRequest{
        Prompt:      extractPrompt(req.Messages),
        Model:       req.Model,
        MaxTokens:   req.MaxTokens,
        Temperature: req.Temperature,
        Stream:      req.Stream,
    }

    // Energy-aware routing happens here
    resp, err := m.orchestrator.Generate(r.Context(), orchReq)
    if err != nil {
        // Fallback to direct LocalAI
        return m.forwardToLocalAI(w, r)
    }

    // Return OpenAI-compatible response
    json.NewEncoder(w).Encode(toOpenAIResponse(resp))
}

// 2. Register routes
func (m *FluxibriMiddleware) RegisterRoutes(mux *http.ServeMux) {
    mux.HandleFunc("/v1/chat/completions", m.HandleChatCompletion)
    mux.HandleFunc("/v1/embeddings", m.HandleEmbeddings)
    mux.HandleFunc("/health", m.HandleHealth)
}
```

**Deployment**:

``` yaml
# deploy/compose/docker-compose.localai-middleware.yml
services:
  localai-middleware:
    image: fluxibri-localai-middleware
    ports:
      - "8080:8080"  # Expose instead of LocalAI directly
    environment:
      ORCHESTRATOR_URL: http://orchestrator:8081
      LOCALAI_FALLBACK_URL: http://localai:8080
      ENABLE_ENERGY_ROUTING: "true"
    depends_on:
      - orchestrator
      - localai
```

**Success Criteria**: - \[ \] LocalAI requests routed through
orchestrator - \[ \] Worker tier selection works (micro/small/big) - \[
\] Energy profiles applied (Honey Badger) - \[ \] Metrics tracked in
Prometheus - \[ \] Fallback to direct LocalAI if orchestrator down

# ### 2.2 Update LocalAI Frontend Configuration

**Priority**: HIGH **Effort**: 1 hour **Files**: - LocalAI frontend
config (wherever it's configured)

**Tasks**: 1. Change LocalAI frontend API base URL to point to
middleware 2. Add Fluxibri orchestration status indicator in UI 3.
Display worker tier and energy mode in UI

**Success Criteria**: - \[ \] UI shows which worker tier handled
request - \[ \] UI shows energy mode (performance/balanced/efficiency) -
\[ \] UI can toggle direct LocalAI vs orchestrator routing

# ## Phase 3: Resilience Patterns (Week 2) 🛡️

# ### 3.1 Add Circuit Breaker

**Priority**: HIGH **Effort**: 2-3 hours **Files**: -
`pkg/orchestrator/circuit_breaker.go` (new)

**Tasks**:

``` go
type CircuitBreaker struct {
    maxFailures  int
    resetTimeout time.Duration
    state        atomic.Value // "closed", "open", "half-open"
    failures     atomic.Int64
    lastFailure  atomic.Value // time.Time
}

func (cb *CircuitBreaker) Call(fn func() error) error {
    if cb.IsOpen() {
        if time.Since(cb.lastFailure.Load().(time.Time)) > cb.resetTimeout {
            cb.state.Store("half-open")
        } else {
            return ErrCircuitOpen
        }
    }

    err := fn()
    if err != nil {
        cb.failures.Add(1)
        cb.lastFailure.Store(time.Now())
        if cb.failures.Load() >= int64(cb.maxFailures) {
            cb.state.Store("open")
        }
        return err
    }

    cb.failures.Store(0)
    cb.state.Store("closed")
    return nil
}
```

**Success Criteria**: - \[ \] Circuit opens after 5 consecutive
failures - \[ \] Circuit stays open for 30s - \[ \] Circuit half-opens
to test recovery - \[ \] Metrics track circuit state

# ### 3.2 Add Exponential Backoff Retries

**Priority**: MEDIUM **Effort**: 1 hour **Files**: -
`pkg/orchestrator/retry.go` (new)

**Tasks**:

``` go
func RetryWithBackoff(fn func() error, maxRetries int) error {
    var err error
    for i := 0; i < maxRetries; i++ {
        err = fn()
        if err == nil {
            return nil
        }

        // Only retry retryable errors
        if inferr, ok := err.(*InferenceError); ok {
            if inferr.Type != ErrorRetryable {
                return err
            }
        }

        // Exponential backoff: 100ms, 200ms, 400ms, 800ms, 1.6s
        backoff := time.Duration(100*(1<<i)) * time.Millisecond
        time.Sleep(backoff)
    }
    return err
}
```

**Success Criteria**: - \[ \] Retries on 429, 503, network errors - \[
\] No retry on 400, 401, 404 - \[ \] Max 5 retries with exponential
backoff - \[ \] Total retry time \< 5s

# ### 3.3 Add Fallback Chains

**Priority**: MEDIUM **Effort**: 2 hours **Files**: -
`pkg/orchestrator/fallback.go` (new)

**Tasks**:

``` go
type FallbackChain struct {
    backends []InferenceBackend
}

func (f *FallbackChain) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
    var lastErr error
    for i, backend := range f.backends {
        resp, err := backend.Generate(ctx, req)
        if err == nil {
            if i > 0 {
                metrics.FallbacksTotal.Inc()
            }
            return resp, nil
        }
        lastErr = err
    }
    return GenerateResponse{}, lastErr
}

// Example usage
chain := &FallbackChain{
    backends: []InferenceBackend{
        primaryBackend,   // Try LocalAI first
        secondaryBackend, // Fallback to Ollama
        tertiaryBackend,  // Last resort: llama.cpp
    },
}
```

**Success Criteria**: - \[ \] Fallback to next backend on primary
failure - \[ \] Metrics track fallback frequency - \[ \] User sees which
backend was used - \[ \] Fallback latency \< 500ms

# ## Phase 4: Observability (Week 2-3) 📊

# ### 4.1 Re-enable Metrics

**Priority**: MEDIUM **Effort**: 2-3 hours **Files**: -
`pkg/orchestrator/server.go` - `pkg/metrics/latent_steering.go` (update)

**Tasks**: 1. Uncomment all
`// TODO: Re-enable when metrics package updated` lines 2. Update
metrics package to support new orchestrator structure 3. Add Prometheus
exporters

**Success Criteria**: - \[ \] Latent reasoning metrics tracked - \[ \]
Worker cascade metrics tracked - \[ \] Energy mode metrics tracked - \[
\] Grafana dashboards updated

# ### 4.2 Add Structured Logging

**Priority**: MEDIUM **Effort**: 1 hour **Files**: - All orchestrator
files

**Tasks**:

``` go
// Add correlation IDs to all requests
ctx = context.WithValue(ctx, "request_id", uuid.New())

// Log with structured fields
logging.Logger.With(
    zap.String("request_id", requestID),
    zap.String("worker_tier", tier),
    zap.String("energy_mode", mode),
    zap.Duration("latency", duration),
).Info("Request completed")
```

**Success Criteria**: - \[ \] All logs have request IDs - \[ \] Logs
include worker tier, energy mode - \[ \] Logs JSON-formatted for
aggregation - \[ \] Log levels configurable per package

# ### 4.3 Add Distributed Tracing

**Priority**: LOW **Effort**: 3-4 hours **Files**: -
`pkg/orchestrator/tracing.go` (new)

**Tasks**: 1. Add OpenTelemetry spans 2. Trace request through
orchestrator → worker → backend 3. Export to Jaeger or Zipkin

**Success Criteria**: - \[ \] End-to-end traces visible - \[ \] Latency
broken down by component - \[ \] Error traces highlight failure point

# ## Phase 5: Integration Tests (Week 3) 🧪

# ### 5.1 Add End-to-End Tests

**Priority**: HIGH **Effort**: 4-6 hours **New Files**: -
`tests/integration/e2e_test.go` -
`tests/integration/docker-compose.test.yml`

**Tasks**:

``` go
func TestEndToEndGeneration(t *testing.T) {
    // Start full stack
    stack := testutil.StartStack(t, "docker-compose.test.yml")
    defer stack.Stop()

    // Wait for health
    require.Eventually(t, func() bool {
        return stack.OrchestratorHealthy()
    }, 30*time.Second, time.Second)

    // Send request through LocalAI middleware
    resp, err := http.Post("http://localhost:8080/v1/chat/completions", "application/json", body)
    require.NoError(t, err)

    // Verify routing through orchestrator
    assert.Contains(t, resp.Header.Get("X-Worker-Tier"), []string{"micro", "small", "big"})
    assert.NotEmpty(t, resp.Header.Get("X-Energy-Mode"))
}
```

**Success Criteria**: - \[ \] E2E test passes with all components - \[
\] Test covers streaming path - \[ \] Test covers error scenarios - \[
\] Test runs in CI/CD

# # Implementation Priority Matrix

# ## Critical (Start Immediately)

1.  ✅ Streaming Support (2-3h) - **START HERE**
2.  ✅ Error Classification (1-2h)
3.  ✅ LocalAI Middleware (4-6h)

# ## High (Week 1-2)

4.  Health Check Dependencies (1h)
5.  Circuit Breaker (2-3h)
6.  LocalAI Frontend Config (1h)

# ## Medium (Week 2-3)

7.  Retry Logic (1h)
8.  Fallback Chains (2h)
9.  Re-enable Metrics (2-3h)
10. Structured Logging (1h)

# ## Low (Week 3+)

11. Web Research + CoT (3-4h)
12. Distributed Tracing (3-4h)
13. Integration Tests (4-6h)

# # Success Metrics

# ## Robustness

-   [ ] 99.9% uptime (measured over 1 week)
-   [ ] \< 0.1% error rate
-   [ ] Circuit breaker prevents cascading failures
-   [ ] Fallbacks work automatically

# ## Performance

-   [ ] p50 latency \< 100ms
-   [ ] p95 latency \< 500ms
-   [ ] p99 latency \< 1s
-   [ ] Streaming latency \< 50ms per token

# ## Observability

-   [ ] All requests have traces
-   [ ] Error rates visible in Grafana
-   [ ] Worker utilization tracked
-   [ ] Energy consumption measured

# # Low-Hanging Fruits (Quick Wins)

# ## Immediate (\< 1 hour each)

1.  **Fix health check wait loop** - Add retry logic before starting
    server
2.  **Add request IDs** - Simple logging enhancement
3.  **Update docker-compose dependencies** - Fix startup order
4.  **Add circuit breaker metrics** - Track open/closed state

# ## Same Day (\< 4 hours each)

5.  **Implement streaming** - Biggest UX improvement
6.  **Error classification** - Enables proper retry logic
7.  **Re-enable existing metrics** - Uncomment TODOs

# ## This Week (\< 8 hours each)

8.  **LocalAI middleware** - Critical integration piece
9.  **Circuit breaker + retries** - Major resilience improvement
10. **Basic E2E test** - Catch regressions

# # Next Actions

**Today**: 1. Create `pkg/orchestrator/streaming.go` - Implement
SSE/NDJSON parser 2. Update `LocalAIClient.GenerateStream()` - Wire up
streaming 3. Test streaming with `curl -N`

**This Week**: 4. Create `pkg/orchestrator/errors.go` - Error
classification 5. Update `Health()` methods - Use error types 6. Create
`pkg/localai_middleware/` - Orchestrator integration

**Next Week**: 7. Add circuit breaker 8. Add retry logic 9. Re-enable
metrics

------------------------------------------------------------------------

**Plan Created**: 2025-10-21 **Estimated Completion**: 2-3 weeks
(phased) **Total Effort**: \~40-50 hours **Priority**: Critical - System
currently fragile, needs resilience patterns
