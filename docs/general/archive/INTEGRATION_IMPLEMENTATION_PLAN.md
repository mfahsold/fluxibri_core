# Integration Implementation Plan - Detailed Execution

This document tracks the detailed implementation of the integration
fixes identified in INTEGRATION_PLAN.md.

# # Overview

**Goal**: Fix critical integration gaps to make Fluxibri
production-ready **Timeline**: 3 phases, \~40-50 hours total **Current
Phase**: Phase 1 - Critical Path Fixes

# # Phase 1: Critical Path Fixes (CURRENT)

# ## Task 1.1: Streaming Support ✅ COMPLETE

**Status**: COMPLETE (2025-10-21) **Time Spent**: 2 hours **Files**: -
`pkg/orchestrator/streaming.go` (300 lines) - NEW -
`pkg/orchestrator/streaming_test.go` (250 lines) - NEW -
`pkg/orchestrator/inference_client.go` (modified) - Ollama streaming -
`pkg/orchestrator/localai_client.go` (modified) - Refactored to use
ParseSSEStream

**Results**: - ✅ Token-by-token streaming for LocalAI and Ollama - ✅
Context cancellation support - ✅ Malformed JSON tolerance - ✅ 8 test
functions, 100% pass rate - ✅ Production-ready implementation

**Documentation**: See INTEGRATION_QUICKWINS.md

------------------------------------------------------------------------

# ## Task 1.2: Error Classification System ⚡ NEXT

**Priority**: HIGH (Foundation for circuit breaker and retry logic)
**Estimated Effort**: 1-2 hours **Dependencies**: None **Blocks**:
Circuit Breaker (Task 3.1), Retry Logic (Task 3.2)

# ### Design Overview

**Problem Statement**: Current code cannot distinguish between: -
Retryable errors (503 Service Unavailable, timeout) - Fatal errors (400
Bad Request, 404 Not Found) - User-cancelled operations
(context.Canceled)

This breaks circuit breaker logic and retry strategies.

**Solution Design**:

``` go
// pkg/orchestrator/errors.go

// ErrorType classifies errors for retry and circuit breaker logic
type ErrorType int

const (
    ErrorTypeUnknown ErrorType = iota
    ErrorTypeRetryable     // Temporary failures (503, timeout, connection refused)
    ErrorTypeFatal         // Permanent failures (400, 401, 404, invalid request)
    ErrorTypeCancelled     // User/context cancellation
    ErrorTypeRateLimited   // 429 Too Many Requests
)

// ClassifiedError wraps an error with classification metadata
type ClassifiedError struct {
    Err         error
    Type        ErrorType
    StatusCode  int       // HTTP status if applicable
    Retryable   bool
    Backoff     time.Duration  // Suggested backoff
}

// Helper constructors
func NewRetryableError(err error, backoff time.Duration) *ClassifiedError
func NewFatalError(err error) *ClassifiedError
func NewCancelledError(err error) *ClassifiedError

// Classification functions
func ClassifyHTTPError(statusCode int, err error) *ClassifiedError
func ClassifyNetworkError(err error) *ClassifiedError
func IsRetryable(err error) bool
```

# ### Implementation Steps

1.  **Create `pkg/orchestrator/errors.go`** (150 lines)
    - Define ErrorType enum
    - Define ClassifiedError struct
    - Implement helper constructors
    - Implement classification logic
2.  **Update `inference_client.go`** (Ollama)
    - Wrap errors with classification
    - Use ClassifyHTTPError for API responses
    - Use ClassifyNetworkError for connection errors
3.  **Update `localai_client.go`**
    - Wrap errors with classification
    - Update retry logic in Generate() to use error classification
    - Remove hardcoded status code checks (use ClassifyHTTPError)
4.  **Create `pkg/orchestrator/errors_test.go`** (200 lines)
    - Test error classification for common scenarios
    - Test HTTP status code mapping
    - Test network error detection
    - Test context cancellation detection
5.  **Update Health() methods**
    - Return ClassifiedError for better error reporting
    - Distinguish between "service down" (retryable) vs "service
        misconfigured" (fatal)

# ### Expected Outcomes

-   ✅ All errors classified as Retryable/Fatal/Cancelled
-   ✅ Circuit breaker can make intelligent open/close decisions
-   ✅ Retry logic knows when to retry vs give up
-   ✅ Better error messages for users
-   ✅ Foundation for metrics (error rate by type)

# ### Test Coverage Requirements

-   HTTP errors: 400, 401, 404, 429, 500, 503, 504
-   Network errors: connection refused, timeout, DNS failure
-   Context errors: context.Canceled, context.DeadlineExceeded
-   Edge cases: nil error, wrapped errors

------------------------------------------------------------------------

# ## Task 1.3: Health Check Dependencies

**Priority**: MEDIUM-HIGH (Prevents startup failures) **Estimated
Effort**: 1 hour **Dependencies**: Error Classification (Task 1.2)

# ### Design Overview

**Problem Statement**: Services start before dependencies are ready,
causing: - Orchestrator tries to connect to Redis before Redis is
healthy - Workers try to register before orchestrator is ready -
Cascading connection failures - Race conditions during startup

**Current Behavior** (from docker-compose.yml):

``` yaml
orchestrator:
  depends_on:
    redis:
      condition: service_healthy
```

This ensures Redis container is healthy but doesn't guarantee: - Redis
accepts connections (network lag) - Orchestrator waits for gRPC
endpoints - Workers wait for orchestrator readiness

**Solution Design**:

``` go
// pkg/orchestrator/health.go

// WaitForDependencies blocks until all dependencies are healthy
// Returns error if any dependency fails after max retries
func WaitForDependencies(ctx context.Context, deps []Dependency) error

// Dependency represents a required service
type Dependency struct {
    Name        string
    HealthCheck func(context.Context) error
    MaxRetries  int
    Backoff     time.Duration
}

// Common health checks
func RedisHealthCheck(addr string) func(context.Context) error
func GRPCHealthCheck(addr string, opts ...grpc.DialOption) func(context.Context) error
func HTTPHealthCheck(url string) func(context.Context) error
```

# ### Implementation Steps

1.  **Create `pkg/orchestrator/health.go`** (200 lines)
    - WaitForDependencies with exponential backoff
    - Dependency struct and common health checks
    - Logging for dependency wait progress
2.  **Update orchestrator startup** (`cmd/fluxibri-orchestrator/main.go`
    or equivalent)
    - Add WaitForDependencies before server start
    - Define dependencies: Redis, Retriever (if enabled)
    - Set reasonable timeouts (30s for Redis, 60s for Retriever)
3.  **Update worker startup**
    - Wait for orchestrator before registration
    - Wait for Redis before worker operations
4.  **Create `pkg/orchestrator/health_test.go`** (150 lines)
    - Test successful dependency wait
    - Test timeout behavior
    - Test partial failure (some deps healthy, some not)
    - Test context cancellation
5.  **Update docker-compose.yml**
    - Add healthcheck endpoints to all services
    - Use `condition: service_healthy` consistently
    - Document startup order in comments

# ### Expected Outcomes

-   ✅ No more "connection refused" errors during startup
-   ✅ Orchestrator waits for Redis before accepting requests
-   ✅ Workers wait for orchestrator before registration
-   ✅ Graceful degradation if optional services unavailable
-   ✅ Clear logs showing dependency wait progress

------------------------------------------------------------------------

# # Phase 2: LocalAI Frontend Integration (CRITICAL)

# ## Task 2.1: LocalAI Middleware ⚡ MOST CRITICAL

**Priority**: CRITICAL (Enables orchestration features) **Estimated
Effort**: 4-6 hours **Dependencies**: Error Classification, Health
Checks **Impact**: HIGH - Enables energy-aware routing, metrics, circuit
breaker

# ### Design Overview

**Problem Statement**: LocalAI frontend runs independently, bypassing
Fluxibri orchestrator: - No worker tier selection (micro/small/big) - No
energy-aware routing - No circuit breaker protection - No metrics
tracking - No retry logic

**Current Architecture**:

    User → LocalAI (port 8080) → llama.cpp → Response
          (bypasses Fluxibri completely)

**Desired Architecture**:

    User → LocalAI Frontend (port 8080)
              ↓
           Fluxibri Middleware (intercepts requests)
              ↓
           Orchestrator → Backend Selector → Worker Tier
                               ↓
                        [Micro/Small/Big Worker]
                               ↓
                          Response

# ### Implementation Strategy

**Option 1: HTTP Proxy Middleware** (RECOMMENDED) - Create reverse proxy
that sits between LocalAI and users - Intercepts OpenAI-compatible API
requests - Routes through Fluxibri orchestrator - Returns responses in
OpenAI format

**Option 2: LocalAI Plugin** - Modify LocalAI to call Fluxibri as
backend - Requires LocalAI source changes - Not recommended (upstream
dependency)

**Option 3: API Gateway Pattern** - Create new API service that wraps
orchestrator - Expose OpenAI-compatible endpoints - LocalAI clients
point to this instead

**Decision: Option 1 - HTTP Proxy Middleware**

Reasons: - No LocalAI source modifications needed - Transparent to
users - Can add features incrementally - Easy to test and debug

# ### Implementation Steps

1.  **Create `pkg/localai_middleware/`** package structure

    - `middleware.go` - Core proxy logic
    - `openai_adapter.go` - OpenAI format conversion
    - `config.go` - Configuration
    - `middleware_test.go` - Tests

2.  **Implement HTTP Reverse Proxy** (`middleware.go`, \~300 lines)

    ``` go
    type Middleware struct {
        orchestrator *orchestrator.Client
        config       *Config
    }

    // ServeHTTP intercepts OpenAI API requests
    func (m *Middleware) ServeHTTP(w http.ResponseWriter, r *http.Request)

    // Routes:
    // POST /v1/chat/completions → orchestrator.Generate()
    // POST /v1/completions → orchestrator.Generate()
    // GET /v1/models → list available models
    // POST /v1/embeddings → orchestrator.Embed()
    ```

3.  **Implement OpenAI Format Conversion** (`openai_adapter.go`, \~250
    lines)

    ``` go
    // ConvertOpenAIRequest converts OpenAI chat completion to GenerateRequest
    func ConvertOpenAIRequest(req *OpenAIChatCompletionRequest) (*orchestrator.GenerateRequest, error)

    // ConvertToOpenAIResponse converts GenerateResponse to OpenAI format
    func ConvertToOpenAIResponse(resp *orchestrator.GenerateResponse) *OpenAIChatCompletionResponse

    // StreamOpenAIResponse streams tokens in SSE format
    func StreamOpenAIResponse(w http.ResponseWriter, callback func(string) bool)
    ```

4.  **Create deployment container** (`cmd/localai-middleware/main.go`,
    \~150 lines)

    - HTTP server on port 8081
    - Connects to orchestrator via gRPC
    - Health check endpoint
    - Metrics endpoint

5.  **Update docker-compose.yml**

    ``` yaml
    localai_middleware:
      image: fluxibri-localai-middleware
      ports:
        - "8081:8081"  # Proxy port
      environment:
        ORCHESTRATOR_ADDR: "orchestrator:9000"
        UPSTREAM_LOCALAI: "http://localai:8080"  # Fallback
      depends_on:
        - orchestrator
    ```

6.  **Comprehensive testing** (`middleware_test.go`, \~300 lines)

    - Test chat completion conversion
    - Test streaming responses
    - Test error handling
    - Test metrics collection
    - Integration test with mock orchestrator

# ### Expected Outcomes

-   ✅ LocalAI requests routed through Fluxibri orchestrator
-   ✅ Energy-aware worker tier selection working
-   ✅ Circuit breaker protecting backend services
-   ✅ Metrics collected for all requests
-   ✅ Retry logic applied to transient failures
-   ✅ OpenAI-compatible API maintained (no breaking changes)

# ### Migration Path

**Phase 1: Optional Middleware** (Week 1) - Deploy middleware on port
8081 - Users can opt-in by changing endpoint - LocalAI port 8080 still
works (direct access)

**Phase 2: Default Middleware** (Week 2) - Update documentation to use
port 8081 - Add deprecation notice for port 8080

**Phase 3: Mandatory Middleware** (Week 3) - Disable LocalAI port 8080
external access - Only middleware can access LocalAI - Full
orchestration enforced

------------------------------------------------------------------------

# # Phase 3: Resilience Patterns

# ## Task 3.1: Circuit Breaker

**Priority**: MEDIUM **Estimated Effort**: 2-3 hours **Dependencies**:
Error Classification (Task 1.2)

# ### Design Overview

**Pattern**: Circuit Breaker with three states (Closed, Open, Half-Open)

``` go
// pkg/orchestrator/circuit_breaker.go

type State int
const (
    StateClosed State = iota  // Normal operation
    StateOpen                 // Reject requests (backend unhealthy)
    StateHalfOpen            // Testing recovery
)

type CircuitBreaker struct {
    failures      int
    threshold     int           // Open after N failures
    timeout       time.Duration // Reset attempt delay
    lastFailure   time.Time
    state         State
}

func (cb *CircuitBreaker) Call(fn func() error) error
```

**Rules**: - **Closed**: Normal operation, count failures - **Open**:
After 5 consecutive failures, reject all requests for 30s -
**Half-Open**: After timeout, allow 1 request to test recovery - If
success: transition to Closed - If failure: transition back to Open

# ### Implementation Steps

1.  Create `pkg/orchestrator/circuit_breaker.go` (\~200 lines)
2.  Create `pkg/orchestrator/circuit_breaker_test.go` (\~250 lines)
3.  Integrate with LocalAIClient.Generate()
4.  Integrate with OllamaClient.Generate()
5.  Add metrics for circuit breaker state changes

------------------------------------------------------------------------

# ## Task 3.2: Retry Logic with Exponential Backoff

**Priority**: MEDIUM **Estimated Effort**: 1 hour **Dependencies**:
Error Classification (Task 1.2)

# ### Design Overview

``` go
// pkg/orchestrator/retry.go

type RetryConfig struct {
    MaxAttempts int
    InitialBackoff time.Duration
    MaxBackoff time.Duration
    Multiplier float64
}

func RetryWithBackoff(ctx context.Context, cfg RetryConfig, fn func() error) error
```

**Rules**: - Only retry ErrorTypeRetryable errors - Exponential backoff:
1s, 2s, 4s, 8s, 16s (max) - Respect context cancellation - Log retry
attempts

# ### Implementation Steps

1.  Create `pkg/orchestrator/retry.go` (\~150 lines)
2.  Create `pkg/orchestrator/retry_test.go` (\~200 lines)
3.  Replace manual retry in localai_client.go:203-281
4.  Add retry to OllamaClient.Generate()

------------------------------------------------------------------------

# # Implementation Timeline

# ## Week 1 (Days 1-5)

**Day 1 (2-3 hours)**: - ✅ Streaming Support (COMPLETE)

**Day 2 (2-3 hours)**: - ⏸️ Error Classification System (Task 1.2) - ⏸️
Health Check Dependencies (Task 1.3)

**Day 3-5 (6-8 hours)**: - ⏸️ LocalAI Middleware (Task 2.1) - CRITICAL -
⏸️ Testing and documentation

# ## Week 2 (Days 6-10)

**Day 6-7 (4-5 hours)**: - ⏸️ Circuit Breaker (Task 3.1) - ⏸️ Retry
Logic (Task 3.2)

**Day 8-10 (6-8 hours)**: - ⏸️ Integration testing - ⏸️ Performance
testing - ⏸️ Documentation updates

------------------------------------------------------------------------

# # Success Criteria

# ## Phase 1 Success Criteria

-   [x] Token-by-token streaming works (DONE)
-   [ ] All errors properly classified
-   [ ] No startup failures due to dependency timing
-   [ ] Health checks pass consistently

# ## Phase 2 Success Criteria

-   [ ] LocalAI requests routed through orchestrator
-   [ ] Worker tier selection active
-   [ ] Energy-aware scheduling working
-   [ ] Metrics collected for all requests

# ## Phase 3 Success Criteria

-   [ ] Circuit breaker prevents cascading failures
-   [ ] Transient errors automatically retried
-   [ ] System resilient to backend failures
-   [ ] Production-ready error handling

------------------------------------------------------------------------

# # Measurement & Validation

# ## Error Classification Validation

``` bash
# Test retryable error handling
curl http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "nonexistent", "messages": [...]}'
# Expected: ClassifiedError with ErrorTypeFatal

# Test service unavailable
docker stop compose-localai-1
curl http://localhost:8080/v1/chat/completions ...
# Expected: ClassifiedError with ErrorTypeRetryable

# Test context cancellation
# Expected: ClassifiedError with ErrorTypeCancelled
```

# ## Health Check Validation

``` bash
# Start stack and monitor logs
./fluxibri up
# Expected: "Waiting for Redis..." → "Redis healthy" → "Starting orchestrator"

# Restart Redis mid-operation
docker restart compose-redis-1
# Expected: Circuit opens → Health check fails → Circuit closes when Redis recovers
```

# ## LocalAI Middleware Validation

``` bash
# Query via middleware
curl http://localhost:8081/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "qwen3-0.6b", "messages": [{"role": "user", "content": "Hello"}]}'

# Check orchestrator logs for routing decision
./fluxibri logs orchestrator | grep "worker tier selected"
# Expected: "worker tier selected: micro" (or small/big based on complexity)

# Check metrics
curl http://localhost:8081/metrics
# Expected: fluxibri_requests_total, fluxibri_latency_seconds, etc.
```

------------------------------------------------------------------------

# # Risk Management

# ## Risk: LocalAI Middleware breaks existing clients

**Mitigation**: - Deploy on separate port (8081) initially - Maintain
backward compatibility with port 8080 - Gradual migration path

# ## Risk: Performance regression from proxy overhead

**Mitigation**: - Benchmark latency before/after - Optimize middleware
(connection pooling, caching) - Target \<50ms overhead

# ## Risk: Error classification too aggressive (false positives)

**Mitigation**: - Conservative classification (default to retryable if
uncertain) - Monitor error rates in production - Tune thresholds based
on real data

------------------------------------------------------------------------

# # Documentation Deliverables

1.  **This document** - Implementation tracking
2.  **INTEGRATION_QUICKWINS.md** - Quick wins completed (streaming)
3.  **Error Classification Guide** - How to use ClassifiedError
4.  **LocalAI Middleware Guide** - Deployment and configuration
5.  **Troubleshooting Guide** - Common issues and solutions

------------------------------------------------------------------------

**Status**: Phase 1 Task 1.1 ✅ COMPLETE, Task 1.2 ⚡ STARTING NOW
**Next Update**: After error classification implementation **Estimated
Completion**: Week 2 (all phases)
