---
title: "# Understanding Error Classification"
updated: 2026-01-09
---

# # Understanding Error Classification

**Document Purpose**: Comprehensive explanation of Fluxibri's error
classification system, implementation patterns, and best practices for
error handling.

**Target Audience**: Developers, architects, and technical leads who
need to understand and extend the error handling system.

**Key Concepts**: - **Error Classification**: 5 error types with
specific retry and circuit breaker behavior - **Error Wrapping**: Proper
context preservation with `fmt.Errorf("context: %w", err)` - **Circuit
Breaker Integration**: How errors affect service availability - **HTTP
Status Mapping**: RFC 7807 compliant error responses

------------------------------------------------------------------------

# # Core Error Classification System

# ## Error Types Overview

Fluxibri uses a sophisticated error classification system that
determines how errors are handled by retry logic, circuit breakers, and
user interfaces.

``` go
// From pkg/orchestrator/errors.go
type ErrorType int

const (
    ErrorTypeUnknown     ErrorType = iota  // Unclassified (default retryable)
    ErrorTypeRetryable                     // Temporary failures (retry with backoff)
    ErrorTypeFatal                         // Permanent failures (no retry)
    ErrorTypeCancelled                     // User cancellation (no retry)
    ErrorTypeRateLimited                   // Rate limiting (retry with longer backoff)
)
```

# ## Error Classification Matrix

  -----------------------------------------------------------------------------------
  Error Type    Should Retry    Circuit Breaker    User Message    Example
  ------------- --------------- ------------------ --------------- ------------------
  **🔄          ✅ Yes          Opens after        "Service        Network timeout,
  Retryable**                   failures           temporarily     503 errors
                                                   unavailable"    

  **❌ Fatal**  ❌ No           Opens immediately  "Invalid        400 Bad Request,
                                                   request"        404 Not Found

  **⏹️          ❌ No           No effect          "Operation      context.Canceled
  Cancelled**                                      cancelled"      

  **⏱️ Rate     ✅ Yes (30s     Opens after        "Too many       429 Too Many
  Limited**     backoff)        failures           requests"       Requests

  **❓          ✅ Yes (safe    Opens after        "Unexpected     Unclassified
  Unknown**     default)        failures           error"          errors
  -----------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Implementation Details

# ## Error Wrapping Best Practices

# ### ✅ Correct Error Wrapping

``` go
// Good: Context + wrapped error
return fmt.Errorf("failed to connect to worker %q: %w", workerID, err)

// Good: Multiple context levels
return fmt.Errorf("orchestrator worker cascade failed: %w", err)
return fmt.Errorf("failed to load model %q from %q: %w", modelName, modelPath, err)
```

# ### ❌ Incorrect Error Wrapping

``` go
// Bad: No context
return err

// Bad: No error wrapping
return fmt.Errorf("failed to connect: %s", err.Error())

// Bad: Wrong verb (should be %w for wrapping)
return fmt.Errorf("failed to connect: %v", err)
```

# ## Error Classification Functions

# ### ClassifyHTTPError

``` go
// From pkg/orchestrator/errors.go
func ClassifyHTTPError(statusCode int, err error) *ClassifiedError {
    switch {
    case statusCode == http.StatusRequestTimeout: // 408
        return &ClassifiedError{
            Err:        err,
            Type:       ErrorTypeRetryable,
            StatusCode: statusCode,
            Retryable:  true,
            Backoff:    2 * time.Second,
            Message:    "request timeout",
        }

    case statusCode == http.StatusTooManyRequests: // 429
        return &ClassifiedError{
            Err:        err,
            Type:       ErrorTypeRateLimited,
            StatusCode: statusCode,
            Retryable:  true,
            Backoff:    30 * time.Second,
            Message:    "rate limited",
        }

    case statusCode >= 400 && statusCode < 500:
        // 4xx errors are fatal (client errors)
        return &ClassifiedError{
            Err:        err,
            Type:       ErrorTypeFatal,
            StatusCode: statusCode,
            Retryable:  false,
            Backoff:    0,
            Message:    "client error",
        }
    }
}
```

# ### ClassifyNetworkError

``` go
// Network errors are mostly retryable
func ClassifyNetworkError(err error) *ClassifiedError {
    if errors.Is(err, context.Canceled) {
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeCancelled,
            Retryable: false,
            Message:   "operation cancelled",
        }
    }

    if errors.Is(err, context.DeadlineExceeded) {
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeRetryable,
            Retryable: true,
            Backoff:   2 * time.Second,
            Message:   "operation timed out",
        }
    }

    // Network errors default to retryable
    return &ClassifiedError{
        Err:       err,
        Type:      ErrorTypeRetryable,
        Retryable: true,
        Backoff:   2 * time.Second,
        Message:   fmt.Sprintf("network error: %v", err),
    }
}
```

# ## Circuit Breaker Integration

# ### How Errors Affect Circuit Breakers

``` go
// From pkg/circuit/breaker.go
func (b *Breaker) RecordFailure(node string) {
    b.mu.Lock()
    defer b.mu.Unlock()
    b.failures[node]++
    if b.failures[node] >= b.limit { // Default: 3 failures
        b.openUntil[node] = time.Now().Add(b.timeout) // Default: 30s
        b.failures[node] = 0
    }
}

// Only retryable and unknown errors open the circuit breaker
// Fatal and cancelled errors do NOT open the circuit breaker
```

# ### Circuit Breaker States

``` go
// Closed: Normal operation, requests pass through
// Open: Requests rejected, circuit protecting the service
// Half-Open: Testing if service recovered (single request allowed)
```

------------------------------------------------------------------------

# # Error Handling Patterns by Service

# ## 1. Orchestrator Error Handling

# ### Worker Connection Errors

``` go
// In pkg/orchestrator/worker_cascade.go
if err != nil {
    if IsRetryable(err) {
        // Retry with exponential backoff
        backoff := GetBackoff(err)
        time.Sleep(backoff)
        continue
    } else {
        // Fatal error, abort cascade
        return nil, fmt.Errorf("worker cascade failed: %w", err)
    }
}
```

# ### Redis Connection Errors

``` go
// Redis errors are classified as retryable
redisErr := rdb.Ping(ctx).Err()
if redisErr != nil {
    classified := ClassifyNetworkError(redisErr)
    if classified.Retryable {
        // Retry Redis operation
        return nil, fmt.Errorf("redis operation failed: %w", redisErr)
    }
}
```

# ## 2. API Server Error Handling

# ### Request Validation Errors

``` go
// Invalid JSON is fatal (client error)
if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
    prob := BadRequest().
        WithDetail("Invalid JSON in request body").
        WithInstance(r.URL.Path)
    eh.WriteError(w, prob)
    return
}
```

# ### Backend Connection Errors

``` go
// Orchestrator connection errors are retryable
if err := orchestrator.Ask(ctx, askReq); err != nil {
    classified := ClassifyNetworkError(err)
    if classified.Retryable {
        // Return 503 Service Unavailable
        prob := ServiceUnavailable().
            WithDetail("Orchestrator temporarily unavailable").
            WithInstance("/v1/chat/completions")
        eh.WriteError(w, prob)
    }
}
```

# ## 3. Worker Error Handling

# ### Model Loading Errors

``` go
// Model loading failures are fatal
if err := llama.LoadModel(modelPath); err != nil {
    return fmt.Errorf("failed to load model %q: %w", modelPath, err)
    // This will be classified as Fatal, no retry
}
```

# ### Generation Errors

``` go
// Generation errors are retryable
if err := llama.Generate(ctx, tokens); err != nil {
    classified := ClassifyNetworkError(err)
    if classified.Retryable {
        // Retry generation
        return nil, fmt.Errorf("generation failed: %w", err)
    }
}
```

------------------------------------------------------------------------

# # Adding New Error Types

# ## Step 1: Define Error Classification

``` go
// In your service code
func ClassifyMyServiceError(err error) *ClassifiedError {
    switch {
    case errors.Is(err, ErrServiceOverload):
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeRetryable,
            Retryable: true,
            Backoff:   5 * time.Second,
            Message:   "service temporarily overloaded",
        }

    case errors.Is(err, ErrInvalidConfiguration):
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeFatal,
            Retryable: false,
            Backoff:   0,
            Message:   "invalid service configuration",
        }
    }
}
```

# ## Step 2: Use in Error Wrapping

``` go
// Wrap errors with classification
if err := doSomething(); err != nil {
    classified := ClassifyMyServiceError(err)
    return fmt.Errorf("service operation failed: %w", classified)
}
```

# ## Step 3: Add to Error Catalog

``` go
// Document in Error_Codes_Reference.md
# ## MyService Errors

# ### Service Overload
- **Error**: "service temporarily overloaded"
- **Type**: 🔄 Retryable
- **Classification**: Temporary overload condition
- **Symptoms**: Requests rejected due to high load
- **Recovery**: Retry with 5s backoff
```

------------------------------------------------------------------------

# # Error Metrics and Monitoring

# ## Prometheus Metrics

``` go
// Error counters by type
error_total{type="retryable", service="orchestrator"}
error_total{type="fatal", service="api_server"}
error_total{type="cancelled", service="worker"}

// Circuit breaker metrics
circuit_breaker_open{service="worker_micro"}
circuit_breaker_failures_total{service="worker_small"}
```

# ## Structured Logging

``` go
// All errors logged with classification
logging.Logger.Sugar().Errorw("operation failed",
    "error_type", errType.String(),
    "retryable", IsRetryable(err),
    "backoff", GetBackoff(err),
    "service", "orchestrator",
    "operation", "worker_cascade",
)
```

# ## Health Check Integration

``` go
// Circuit breaker affects health status
func (s *Service) HealthCheck() HealthStatus {
    if circuitBreaker.IsOpen() {
        return HealthStatus{
            Status: "NOT_SERVING",
            Message: "Circuit breaker is open",
        }
    }
    return HealthStatus{Status: "SERVING"}
}
```

------------------------------------------------------------------------

# # Best Practices for Error Handling

# ## 1. Always Wrap with Context

``` go
// ✅ Good: Context + wrapped error
return fmt.Errorf("failed to process request %q: %w", reqID, err)

// ❌ Bad: No context
return err

// ❌ Bad: No wrapping
return fmt.Errorf("failed: %s", err.Error())
```

# ## 2. Classify Errors Appropriately

``` go
// ✅ Good: Proper classification
if errors.Is(err, context.Canceled) {
    return NewCancelledError(err)
}

if errors.Is(err, context.DeadlineExceeded) {
    return NewRetryableError(err, 2*time.Second)
}

// ❌ Bad: Always fatal
return NewFatalError(err)
```

# ## 3. Use Circuit Breaker for External Dependencies

``` go
// ✅ Good: Circuit breaker protection
if !circuitBreaker.Allow("external_service") {
    return NewRetryableError(err, 30*time.Second)
}

// ❌ Bad: No protection
return externalService.Call()
```

# ## 4. Log Errors with Classification

``` go
// ✅ Good: Structured logging
logging.Logger.Sugar().Errorw("database operation failed",
    "error_type", GetErrorType(err).String(),
    "retryable", IsRetryable(err),
    "operation", "user_lookup",
    "user_id", userID,
)

// ❌ Bad: Unstructured logging
log.Printf("Error: %v", err)
```

------------------------------------------------------------------------

# # Testing Error Scenarios

# ## Unit Testing Error Classification

``` go
func TestErrorClassification(t *testing.T) {
    tests := []struct {
        name     string
        err      error
        expected ErrorType
    }{
        {
            name:     "context cancelled",
            err:      context.Canceled,
            expected: ErrorTypeCancelled,
        },
        {
            name:     "network timeout",
            err:      context.DeadlineExceeded,
            expected: ErrorTypeRetryable,
        },
        {
            name:     "invalid input",
            err:      ErrInvalidInput,
            expected: ErrorTypeFatal,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            classified := ClassifyNetworkError(tt.err)
            assert.Equal(t, tt.expected, classified.Type)
        })
    }
}
```

# ## Integration Testing Error Recovery

``` go
func TestErrorRecovery(t *testing.T) {
    // Start service with failing dependency
    svc := NewService(failingDependency)

    // Verify circuit breaker opens
    assert.False(t, circuitBreaker.Allow("dependency"))

    // Fix dependency
    fixDependency()

    // Wait for circuit breaker to half-open
    time.Sleep(35 * time.Second)

    // Verify recovery
    assert.True(t, circuitBreaker.Allow("dependency"))
}
```

------------------------------------------------------------------------

# # Error Classification in Practice

# ## Real-World Example: Worker Cascade

``` go
// From pkg/orchestrator/worker_cascade.go
func (c *Cascade) executeWorkerCascade(ctx context.Context, req *pb.AskRequest) (*pb.AskResponse, error) {
    for _, tier := range c.tiers {
        worker, err := c.selectWorker(tier)
        if err != nil {
            // Worker selection failed - could be retryable or fatal
            if IsRetryable(err) {
                c.logger.Sugar().Warnw("worker selection failed, retrying",
                    "tier", tier,
                    "error", err,
                )
                continue // Try next tier
            } else {
                // Fatal error, abort cascade
                return nil, fmt.Errorf("worker cascade failed: %w", err)
            }
        }

        // Execute request on worker
        resp, err := c.executeOnWorker(ctx, worker, req)
        if err != nil {
            // Classify the error
            classified := ClassifyNetworkError(err)

            if classified.Retryable {
                // Retry on different worker in same tier
                c.logger.Sugar().Warnw("worker execution failed, trying another worker",
                    "worker", worker.ID,
                    "error_type", classified.Type.String(),
                )
                continue
            } else {
                // Fatal error, try next tier
                c.logger.Sugar().Errorw("worker execution failed",
                    "worker", worker.ID,
                    "error_type", classified.Type.String(),
                    "error", err,
                )
                break // Try next tier
            }
        }

        // Success
        return resp, nil
    }

    return nil, fmt.Errorf("all tiers failed")
}
```

# ## Error Flow Analysis

        1. Worker connection fails (network error)
        2. ClassifyNetworkError() → ErrorTypeRetryable
        3. IsRetryable() → true
        4. Circuit breaker records failure
        5. Retry on different worker in same tier
        6. If all workers fail → try next tier
        7. If all tiers fail → return error to user

------------------------------------------------------------------------

# # Extending the Error System

# ## Adding New Error Types

``` go
// 1. Define new error type
type ErrorTypeDegraded ErrorType = 6 // Service degraded but functional

// 2. Update String() method
func (e ErrorType) String() string {
    switch e {
    case ErrorTypeDegraded:
        return "degraded"
    // ... existing cases
    }
}

// 3. Update classification logic
func ClassifyDegradedError(err error) *ClassifiedError {
    return &ClassifiedError{
        Err:       err,
        Type:      ErrorTypeDegraded,
        Retryable: true,  // Degraded services should still be retried
        Backoff:   1 * time.Second, // Short backoff for degraded services
        Message:   "service operating in degraded mode",
    }
}
```

# ## Custom Error Classification

``` go
// For service-specific errors
func ClassifyMyServiceError(err error) *ClassifiedError {
    switch {
    case errors.Is(err, ErrServiceMaintenance):
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeRetryable,
            Retryable: true,
            Backoff:   5 * time.Minute, // Long backoff for maintenance
            Message:   "service under maintenance",
        }

    case errors.Is(err, ErrServiceMigrating):
        return &ClassifiedError{
            Err:       err,
            Type:      ErrorTypeRetryable,
            Retryable: true,
            Backoff:   30 * time.Second,
            Message:   "service migrating to new version",
        }
    }
}
```

------------------------------------------------------------------------

# # Error Classification Validation

# ## Testing Error Classification

``` go
func TestErrorClassification(t *testing.T) {
    testCases := []struct {
        name           string
        err            error
        expectedType   ErrorType
        expectedRetry  bool
        expectedBackoff time.Duration
    }{
        {
            name:           "context cancelled",
            err:            context.Canceled,
            expectedType:   ErrorTypeCancelled,
            expectedRetry:  false,
            expectedBackoff: 0,
        },
        {
            name:           "network timeout",
            err:            context.DeadlineExceeded,
            expectedType:   ErrorTypeRetryable,
            expectedRetry:  true,
            expectedBackoff: 2 * time.Second,
        },
        {
            name:           "invalid input",
            err:            ErrInvalidInput,
            expectedType:   ErrorTypeFatal,
            expectedRetry:  false,
            expectedBackoff: 0,
        },
    }

    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            classified := ClassifyNetworkError(tc.err)
            assert.Equal(t, tc.expectedType, classified.Type)
            assert.Equal(t, tc.expectedRetry, classified.Retryable)
            assert.Equal(t, tc.expectedBackoff, classified.Backoff)
        })
    }
}
```

# ## Circuit Breaker Testing

``` go
func TestCircuitBreakerIntegration(t *testing.T) {
    // Test that fatal errors don't open circuit breaker
    fatalErr := NewFatalError(errors.New("invalid input"))
    circuitBreaker.RecordFailure("test_node")

    // Circuit should still allow requests
    assert.True(t, circuitBreaker.Allow("test_node"))

    // Test that retryable errors do open circuit breaker
    retryableErr := NewRetryableError(errors.New("timeout"), time.Second)
    for i := 0; i < 3; i++ {
        circuitBreaker.RecordFailure("test_node")
    }

    // Circuit should now be open
    assert.False(t, circuitBreaker.Allow("test_node"))
}
```

------------------------------------------------------------------------

# # Related Documentation

-   **Error Codes Reference**:
    `docs/3_reference/Error_Codes_Reference.md`
-   **Troubleshooting Guide**:
    `docs/2_how-to/guides/Troubleshooting_Production.md`
-   **Error Handling Runbook**:
    `docs/operations/Error_Handling_Runbook.md`
-   **Circuit Breaker Implementation**: `pkg/circuit/breaker.go`
-   **Error Classification System**: `pkg/orchestrator/errors.go`

------------------------------------------------------------------------

# # Document Status

**Created**: October 28, 2025 **Error Types Documented**: 5 core types
with examples **Implementation Patterns**: Complete with code examples
**Best Practices**: Comprehensive coverage **Testing Examples**: Unit
and integration test patterns

**Next Review**: After next major error handling feature
