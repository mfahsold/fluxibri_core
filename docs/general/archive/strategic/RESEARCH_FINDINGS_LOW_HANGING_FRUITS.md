# Research Findings: Low Hanging Fruits Implementation Strategy

**Date**: October 26, 2025 **Phase**: Phase 1 (MVP to get it working)
**Decisions Made**: - Q1: Option B (Minimal RFC 7807 for HTTP only) -
Q2: Option A (Strict failure - fail fast, debug later) - Q3: Option A
(All metadata fields - simple, robust, upstream compatible)

------------------------------------------------------------------------

# # Executive Summary

Your decision prioritizes **pragmatism and simplicity**: 1. **HTTP
Errors**: RFC 7807 standard (clients understand it immediately) 2.
**Reliability**: Fail fast - if something breaks, know it immediately
(easier debugging) 3. **Metadata**: All fields always (no optimization
complexity, aligns with llm-d design)

**Benefits**: - ✅ Simple to implement (no complex fallback logic) - ✅
Compatible with llm-d upstream - ✅ Easier to debug (no hidden
failures) - ✅ Production-ready error messages - ✅ Phase 2 can add
graceful degradation (non-breaking)

------------------------------------------------------------------------

# # Question 1: Option B - Minimal RFC 7807 (HTTP Only)

# ## What This Means

Return RFC 7807 structured errors for **HTTP endpoints only**: - API
Server (`cmd/api_server/main.go`) returns JSON error bodies - gRPC
services continue returning raw gRPC errors (for now) - HTTP clients get
machine-readable error details - Internal services can upgrade to
structured errors later (Phase 2)

# ## RFC 7807 Error Format

``` json
{
  "type": "https://fluxibri.example.com/errors/steering-load-failed",
  "title": "Steering Vector Load Failed",
  "status": 503,
  "detail": "Could not load steering vector from embedding service",
  "instance": "/queries/req-12345/errors/1"
}
```

# ## Implementation Pattern (Go)

# ### Step 1: Define Error Types

``` go
// pkg/api/errors.go
package api

import "net/http"

type ProblemDetail struct {
    Type       string                 `json:"type"`
    Title      string                 `json:"title"`
    Status     int                    `json:"status"`
    Detail     string                 `json:"detail"`
    Instance   string                 `json:"instance"`
    Extensions map[string]interface{} `json:"extensions,omitempty"`
}

var ErrorTypes = map[string]struct {
    HTTPStatus int
    Title      string
}{
    "steering-load-failed": {
        HTTPStatus: http.StatusServiceUnavailable,
        Title:      "Steering Vector Load Failed",
    },
    "worker-timeout": {
        HTTPStatus: http.StatusGatewayTimeout,
        Title:      "Worker Timeout",
    },
    "embedding-unavailable": {
        HTTPStatus: http.StatusServiceUnavailable,
        Title:      "Embedding Service Unavailable",
    },
    "invalid-query": {
        HTTPStatus: http.StatusBadRequest,
        Title:      "Invalid Query",
    },
}

// NewProblemDetail creates a RFC 7807 error
func NewProblemDetail(errorType, detail, instanceID string) *ProblemDetail {
    spec, ok := ErrorTypes[errorType]
    if !ok {
        spec = ErrorTypes["invalid-query"]
    }
    return &ProblemDetail{
        Type:     "https://fluxibri.example.com/errors/" + errorType,
        Title:    spec.Title,
        Status:   spec.HTTPStatus,
        Detail:   detail,
        Instance: instanceID,
    }
}
```

# ### Step 2: HTTP Handler Middleware

``` go
// cmd/api_server/middleware.go
package main

import (
    "encoding/json"
    "net/http"
    "log"
)

// ErrorHandler wraps HTTP handlers to catch errors
func ErrorHandler(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if err := recover(); err != nil {
                w.Header().Set("Content-Type", "application/problem+json")
                w.WriteHeader(http.StatusInternalServerError)

                problem := api.NewProblemDetail(
                    "steering-load-failed",
                    "Internal server error",
                    r.URL.Path,
                )
                json.NewEncoder(w).Encode(problem)
                log.Printf("PANIC: %v", err)
            }
        }()
        next(w, r)
    }
}

// ResponseWriter wrapper for capturing errors
type ResponseWriter struct {
    http.ResponseWriter
    statusCode int
}

func (rw *ResponseWriter) WriteHeader(code int) {
    rw.statusCode = code
    rw.ResponseWriter.WriteHeader(code)
}

func WriteError(w http.ResponseWriter, errorType, detail, instanceID string) {
    spec := api.ErrorTypes[errorType]
    w.Header().Set("Content-Type", "application/problem+json")
    w.WriteHeader(spec.HTTPStatus)

    problem := api.NewProblemDetail(errorType, detail, instanceID)
    json.NewEncoder(w).Encode(problem)
}
```

# ### Step 3: API Handler Update

``` go
// cmd/api_server/main.go - Ask endpoint
func (s *Server) Ask(w http.ResponseWriter, r *http.Request) {
    instanceID := generateRequestID() // uuid or similar

    var req QueryRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        api.WriteError(w, "invalid-query", err.Error(), instanceID)
        return
    }

    // Call orchestrator
    ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
    defer cancel()

    resp, err := s.orchestrator.Query(ctx, &pb.QueryRequest{
        Query: req.Query,
    })
    if err != nil {
        // Map gRPC errors to RFC 7807
        errorType := mapGrpcErrorToType(err)
        detail := err.Error()
        api.WriteError(w, errorType, detail, instanceID)
        return
    }

    // Success - return response
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(resp)
}

// mapGrpcErrorToType converts gRPC errors to problem types
func mapGrpcErrorToType(err error) string {
    if strings.Contains(err.Error(), "deadline exceeded") {
        return "worker-timeout"
    }
    if strings.Contains(err.Error(), "steering") {
        return "steering-load-failed"
    }
    if strings.Contains(err.Error(), "embedding") {
        return "embedding-unavailable"
    }
    return "invalid-query"
}
```

# ## Testing

``` go
// cmd/api_server/main_test.go
func TestErrorResponse_SteeringFailed(t *testing.T) {
    server := setupTestServer(t)
    defer server.Close()

    // Mock orchestrator to return steering error
    req := QueryRequest{Query: "test query"}
    body, _ := json.Marshal(req)

    resp, err := http.Post(
        server.URL+"/api/ask",
        "application/json",
        bytes.NewReader(body),
    )
    require.NoError(t, err)
    defer resp.Body.Close()

    // Verify RFC 7807 format
    var problem api.ProblemDetail
    json.NewDecoder(resp.Body).Decode(&problem)

    assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
    assert.Contains(t, problem.Type, "steering-load-failed")
    assert.NotEmpty(t, problem.Detail)
    assert.NotEmpty(t, problem.Instance)
}
```

# ## Deployment Impact

-   **Proto Changes**: NONE (HTTP error handling is layer on top)
-   **Backward Compat**: YES (new HTTP behavior, gRPC unchanged)
-   **Client Impact**: HTTP clients get structured errors, gRPC clients
    unchanged
-   **Effort**: 1-2 hours
-   **Risk**: Low

------------------------------------------------------------------------

# # Question 2: Option A - Strict Failure (Fail Fast)

# ## What This Means

If steering fails, worker times out, or GPU unavailable → **return error
immediately**. - No graceful degradation - No silent fallbacks - Fail
fast principle (easier debugging, clearer error messages) - Phase 2: Add
graceful degradation when needed

# ## Implementation Pattern

**Current state** (already implemented in Fix #4):

``` go
// pkg/orchestrator/server.go - selectWorkerTier()
func selectWorkerTier(ctx context.Context, energySignals *pb.EnergySignals) string {
    // NO tier adjustment for energy signals
    // Just use base tier
    return "big"  // Always use big tier
}

// backend_selector.go - selectBackend()
func selectBackend(ctx context.Context) string {
    // NO energy-based selection
    // Just use CPU (GPU support can be added Phase 2)
    return "cpu"
}
```

**Steering: Fail on error**

``` go
// pkg/orchestrator/server.go
func (s *Server) Query(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    // Try to load steering vector
    steeringVec, err := s.latentReasoner.LoadSteeringVector(ctx, req.ModelName)
    if err != nil {
        // FAIL FAST - return error, don't try base inference
        return nil, fmt.Errorf("steering vector load failed: %w", err)
    }

    // Continue with steering applied
    resp := s.executeQuery(ctx, req, steeringVec)
    return resp, nil
}
```

**Worker timeout: Return error**

``` go
// pkg/orchestrator/parallel_orchestrator.go
func (s *Server) RouteInParallel(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    // Get first available worker
    worker := s.getAvailableWorker(ctx)
    if worker == nil {
        // FAIL FAST - no workers available
        return nil, status.Error(codes.Unavailable, "no workers available")
    }

    // Route with timeout
    respChan := make(chan *pb.QueryResponse, 1)
    errChan := make(chan error, 1)

    go func() {
        resp, err := worker.Execute(ctx, req)
        if err != nil {
            errChan <- err
            return
        }
        respChan <- resp
    }()

    select {
    case resp := <-respChan:
        return resp, nil
    case err := <-errChan:
        // FAIL FAST - worker error
        return nil, fmt.Errorf("worker execution failed: %w", err)
    case <-ctx.Done():
        // FAIL FAST - timeout
        return nil, status.Error(codes.DeadlineExceeded, "worker timeout")
    }
}
```

# ## Benefits

-   ✅ **Debugging**: Clear error messages tell you exactly what failed
-   ✅ **Monitoring**: Easy to track failure rates per component
-   ✅ **Testing**: Deterministic - same input = same error
-   ✅ **Simplicity**: No complex fallback logic

# ## Limitations

-   ❌ Any single component failure = entire query fails
-   ❌ User sees error instead of partial result
-   ❌ Not suitable for multi-worker batch processing

# ## Migration Path to Phase 2

    Phase 1 (now):
      Query fails → Return error immediately

    Phase 2 (later):
      Query fails → Try graceful degradation
      Still fails → Return error with details

------------------------------------------------------------------------

# # Question 3: Option A - All Metadata Fields (llm-d Compatible)

# ## What This Means

Every response includes **complete metadata**: - worker_id,
tier_selected, energy_used_mw_s, energy_constrained - steering_applied,
steering_adjusted - response_time_ms, model_name

# ## Why This Choice (llm-d Alignment)

The llm-d upstream project expects rich metadata from orchestrators:

``` go
// llm-d ServiceNode structure (upstream)
type ServiceNode struct {
    ID       string                 // Required
    Service  string                 // "orchestrator"
    Addr     string                 // "localhost:9000"
    Metadata map[string]interface{} // Custom metadata
}
```

**llm-d expects**: - `metadata["worker_id"]` - to track latent advice
application - `metadata["tier"]` - to understand capability level -
`metadata["steering_applied"]` - to correlate with steering vectors -
`metadata["energy_used_mw_s"]` - energy-aware scheduling hints

**Your choice (Option A) provides all of these** ✅

# ## Proto Definition

``` protobuf
// proto/fluxibri/orchestrator/grpc_api.proto
message FluxibriMetadata {
  string worker_id = 1;
  string tier_selected = 2;
  int32 energy_used_mw_s = 3;
  bool energy_constrained = 4;
  bool steering_applied = 5;
  bool steering_adjusted = 6;
  int32 response_time_ms = 7;
  string model_name = 8;
}

message QueryResponse {
  string response = 1;
  FluxibriMetadata fluxibri_metadata = 2;
}
```

# ## Implementation (Already Done in Fix #4)

``` go
// pkg/orchestrator/server.go
func (s *Server) executeQuery(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    start := time.Now()

    // ... execute query ...

    // Build metadata (ALWAYS include)
    metadata := &pb.FluxibriMetadata{
        WorkerId:           workerID,
        TierSelected:       tier,
        EnergyUsedMwS:      int32(energyUsed),
        EnergyConstrained:  wasConstrained,
        SteeringApplied:    steeringApplied,
        SteeringAdjusted:   steeringAdjusted,
        ResponseTimeMs:     int32(time.Since(start).Milliseconds()),
        ModelName:          modelName,
    }

    return &pb.QueryResponse{
        Response: responseText,
        FluxibriMetadata: metadata,  // ALWAYS included
    }, nil
}
```

# ## llm-d Integration Example

``` go
// pkg/orchestrator/llm_d_adapter.go (Phase 2)
func (s *Server) PublishToLLMD(metadata *pb.FluxibriMetadata) {
    node := &llmd.ServiceNode{
        ID:      metadata.WorkerId,
        Service: "orchestrator",
        Addr:    s.grpcAddr,
        Metadata: map[string]interface{}{
            "tier":              metadata.TierSelected,
            "steering_applied":  metadata.SteeringApplied,
            "energy_used_mw_s":  metadata.EnergyUsedMwS,
            "response_time_ms":  metadata.ResponseTimeMs,
            "model":             metadata.ModelName,
        },
    }

    // Register with llm-d registry
    s.llmdRegistry.Register(node)
}
```

# ## Benefits for Upstream Compatibility

-   ✅ llm-d can parse all fields directly
-   ✅ No custom field mapping needed
-   ✅ Easy to share improvements upstream
-   ✅ Future steering vectors work with existing metadata
-   ✅ No surprises when upgrading llm-d version

------------------------------------------------------------------------

# # Implementation Roadmap (Updated for Your Choices)

# ## Fix #1: Metadata Always-Present (30 min)

-   ✅ Already implemented in Energy Signals phase
-   Validate all responses include metadata
-   Write tests

# ## Fix #2: Structured Errors (HTTP RFC 7807) (1 hr)

-   Create error type enum
-   Implement ErrorHandler middleware
-   Update API endpoints
-   Write tests
-   **File**: `cmd/api_server/errors.go`, `cmd/api_server/main.go`

# ## Fix #3: Admin Dashboard MVP (2 hrs)

-   HTTP server on `:9001`
-   `/health` endpoint
-   `/admin/workers` endpoint (list active workers)
-   Basic HTML dashboard (optional)

# ## Fix #5: Discovery Fallback (1 hr)

-   Minimal implementation (already have worker list)
-   No circuit breaker (Phase 2)
-   **Note**: With Option A (strict fail), no fallback needed yet

# ## Fix #4: Integration Test (30 min)

-   Test error responses with RFC 7807 format
-   Verify metadata in responses
-   Test with llm-d integration

------------------------------------------------------------------------

# # Code Examples Summary

# ## 1. HTTP Error Response (Option B)

``` bash
$ curl -X POST http://localhost:8100/api/ask \
  -H "Content-Type: application/json" \
  -d '{"query": "test"}'

# Response (503 when steering fails):
{
  "type": "https://fluxibri.example.com/errors/steering-load-failed",
  "title": "Steering Vector Load Failed",
  "status": 503,
  "detail": "Could not load steering vector from embedding service: connection refused",
  "instance": "/api/ask/req-abc123"
}
```

# ## 2. Metadata in gRPC Response (Option A)

``` go
resp := &pb.QueryResponse{
    Response: "Generated response text",
    FluxibriMetadata: &pb.FluxibriMetadata{
        WorkerId:          "worker-big-1",
        TierSelected:      "big",
        EnergyUsedMwS:     1250,
        EnergyConstrained: false,
        SteeringApplied:   true,
        SteeringAdjusted:  false,
        ResponseTimeMs:    245,
        ModelName:         "mistral-7b",
    },
}
```

# ## 3. Fail Fast Pattern (Option A)

``` go
if err := loadSteeringVector(); err != nil {
    return nil, fmt.Errorf("steering failed: %w", err)  // Fail immediately
}
```

------------------------------------------------------------------------

# # Testing Strategy

# ## 1. Error Response Tests

``` go
func TestHTTPErrorResponse(t *testing.T) {
    tests := []struct {
        name           string
        mockError      error
        expectedType   string
        expectedStatus int
    }{
        {
            name:           "steering load failed",
            mockError:      fmt.Errorf("steering: connection timeout"),
            expectedType:   "steering-load-failed",
            expectedStatus: 503,
        },
        {
            name:           "worker timeout",
            mockError:      context.DeadlineExceeded,
            expectedType:   "worker-timeout",
            expectedStatus: 504,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // Setup server with mock that returns error
            // Send request
            // Verify RFC 7807 format response
        })
    }
}
```

# ## 2. Metadata Tests

``` go
func TestMetadataAlwaysPresent(t *testing.T) {
    resp, _ := s.Query(ctx, &pb.QueryRequest{Query: "test"})
    assert.NotNil(t, resp.FluxibriMetadata)
    assert.NotEmpty(t, resp.FluxibriMetadata.WorkerId)
    assert.Greater(t, resp.FluxibriMetadata.ResponseTimeMs, int32(0))
}
```

------------------------------------------------------------------------

# # Backward Compatibility

✅ **All changes are backward compatible**:

-   HTTP error responses: New format, but clients can parse JSON
-   Metadata: New optional fields in proto
-   gRPC errors: Unchanged (still raw gRPC errors)
-   Phase 2 can add graceful degradation without breaking this

------------------------------------------------------------------------

# # Next Steps

1.  **Fix #2**: Implement HTTP Error Handler (1 hour)
2.  **Fix #1**: Validate metadata always present (30 min)
3.  **Fix #3**: Admin dashboard (2 hours)
4.  **Testing**: Full integration test suite (1 hour)

**Total Phase 1**: \~5 hours (down from 6-8 because no graceful
degradation complexity)

------------------------------------------------------------------------

# # References

-   **RFC 7807**: https://tools.ietf.org/html/rfc7807
-   **llm-d ServiceNode**: See upstream llm-d repo
-   **gRPC Error Codes**: https://grpc.io/docs/guides/error/
-   **Go HTTP Best Practices**: https://golang.org/doc/effective_go
