# 3 Strategic Questions for Low Hanging Fruits (Phase 1, Remaining Fixes)

# # Context & Research Foundation

This document presents 3 strategic questions arising from comprehensive
research into: - **RFC 7807** - Problem Details for HTTP APIs
(standardized error response format) - **Circuit Breaker Pattern** -
Martin Fowler & Netflix Hystrix (graceful degradation) - **gRPC
Middleware** - Fault tolerance, error recovery, context propagation -
**Distributed Systems** - Fault tolerance techniques, graceful
degradation requirements

These questions directly inform **Fixes #2, #3, #5** from the
implementation roadmap.

------------------------------------------------------------------------

# # Question 1: Error Response Strategy (Fix #2 Foundation)

**Problem Context:** Currently, Fluxibri returns raw gRPC errors without
structured context. Users and clients cannot programmatically
determine: - What went wrong (e.g., "steering vector load failed" vs
"worker timeout") - Whether it's retryable (transient) or permanent -
What corrective action is needed (retry, fallback, user notification) -
Diagnostic context for support/debugging

**RFC 7807 Analysis:** The standard defines "Problem Details" as a
machine-readable error format with: - `type` (URI): Problem type
identifier - `title` (string): Short description (consistent per problem
type) - `status` (HTTP code): 4xx/5xx class - `detail` (string):
Occurrence-specific explanation - `instance` (URI): This specific
occurrence ID (for logs/support) - Extensions: Custom fields (e.g.,
`retry_after_ms`, `failed_component`, `steering_vector_reason`)

**Decision Points:**

# ## Option A: No Structured Errors (Status Quo)

-   **Pros**: Minimal code change, no proto updates, backward compatible
-   **Cons**:
    - Clients must parse error messages as strings
    - No programmatic retry logic possible
    - Support tickets harder to diagnose
    - Phase 2 AI/monitoring cannot classify errors automatically
-   **Risk**: Leads to messy error handling downstream

# ## Option B: Minimal RFC 7807 (HTTP only)

-   **Pros**:
    - Follows internet standard
    - HTTP clients can reuse existing RFC 7807 libraries
    - Extensible (can add custom fields later)
    - Better error messages
-   **Cons**:
    - Only for HTTP/REST endpoints, not gRPC internal calls
    - Requires proto change for HTTP error bodies
    - Client needs to parse JSON/XML
-   **Effort**: Medium (1-2 hours)
-   **Best For**: API-facing responses, web clients

# ## Option C: Full RFC 7807 in gRPC Metadata

-   **Pros**:
    - Standard everywhere (HTTP + gRPC)
    - Consistent error format across all layers
    - gRPC metadata carries rich error context
    - Easy to add observability (prometheus counters by error type)
-   **Cons**:
    - More complex proto design
    - Requires custom gRPC interceptor
    - Metadata size overhead (mitigated by compression)
-   **Effort**: Medium-High (2-3 hours)
-   **Best For**: Distributed system with both HTTP + gRPC

# ## Option D: Hybrid (HTTP + gRPC + Graceful Degradation)

-   **Implementation**:
    - HTTP: Full RFC 7807 JSON responses
    - gRPC: Rich error struct in proto (not bare metadata)
    - All errors include: error_code, retriable_flag, component,
        timestamp
    - Workers return `PartialResult` on steering failures (continue
        with base inference)
-   **Pros**:
    - Unified error handling
    - Supports graceful degradation natively (see Q2)
    - Excellent observability
    - Future-proof for Phase 2
-   **Cons**: Highest implementation effort
-   **Effort**: High (3-4 hours)
-   **Best For**: Production-ready error handling

# ## Option E: Error Interceptor Middleware Only

-   **Idea**: Use gRPC middleware chain to catch errors, add structured
    metadata without proto changes
-   **Pros**:
    - No proto changes
    - Works for existing code
    - Decoupled from business logic
-   **Cons**:
    - Metadata is harder to parse than proto fields
    - Doesn't fix gRPC→HTTP boundary
    - Still limited context information
-   **Effort**: Low (1 hour)
-   **Best For**: Quick fix, temporary solution

------------------------------------------------------------------------

# # Question 2: Graceful Degradation vs Circuit Breaker (Fix #4 Edge Cases)

**Problem Context:** Fix #4 (Energy → Scheduler) stops at 80% - it
doesn't handle failure modes: 1. **Steering vector loading fails** →
Should we skip steering or fail the entire request? 2. **Worker becomes
unavailable** → Should we retry with smaller model or degrade quality?
3. **Latent reasoning timeout** → Should we fall back to non-steered
inference? 4. **GPU acceleration unavailable** → Should we silently
downgrade to CPU?

**Distributed Systems Analysis:**

From research: - **Graceful Degradation**: System continues operating at
reduced capability (e.g., lower resolution video if bandwidth drops) -
**Circuit Breaker**: Detects repeated failures, stops making requests
(prevents cascading failures) - **Resilience vs Fault Tolerance**:
Resilience = reduced performance + recovery; Fault Tolerance = full
performance always

**Decision Points:**

# ## Option A: Strict Failure (Current Behavior)

-   **Pattern**: Any error in steering/latent reasoning → Return error
    to client
-   **Pros**:
    - Simple, deterministic
    - No surprise quality degradation
    - Client knows exactly what happened
-   **Cons**:
    - Single point of failure
    - Poor user experience (100ms steering fail = whole query fails)
    - Wastes base inference capability
-   **Circuit Breaker**: No (fails immediately)

# ## Option B: Silent Fallback (Graceful Degradation Level 1)

-   **Pattern**:

    - Steering load fails → Use non-steered inference (same speed,
        less quality)
    - GPU unavailable → Auto-downgrade to CPU (slower, but works)
    - Worker timeout → Retry with smaller tier

-   **Behavior Example**:

        [Query] → Try big worker with steering → Steering fails (timeout)
               → Silently use big worker WITHOUT steering → Return result
               → Log [STEERING_SKIPPED] in metadata

-   **Pros**:

    - Users always get an answer
    - No user-visible failures
    - Batch requests tolerate individual component failures

-   **Cons**:

    - Quality degradation not transparent (metadata only)
    - Can hide systemic issues
    - Harder to debug when steering silently doesn't apply

-   **Circuit Breaker**: Implicit (gives up on steering after N
    failures)

# ## Option C: Informative Fallback (Graceful Degradation + Transparency)

-   **Pattern**: Same as B, but add explicit flags to response

-   **Response Changes**:

    ``` protobuf
    message FluxibriMetadata {
      bool steering_attempted = 1;
      bool steering_succeeded = 2;
      string steering_skip_reason = 3;  // e.g., "timeout", "vector_not_found"

      bool gpu_available = 4;
      string backend_selected = 5;      // "cpu" | "gpu_vulkan" | "gpu_cuda"
      bool backend_fallback_occurred = 6;
    }
    ```

-   **Behavior**: Same as B, but clients are ALWAYS informed of
    degradation

-   **Pros**:

    - Users get answers
    - Transparency preserved
    - Clients can use metadata to decide follow-up action
    - Excellent for logging/monitoring

-   **Cons**: Requires metadata changes (already planned for Fix #1)

-   **Circuit Breaker**: Implicit + logged

# ## Option D: Explicit Circuit Breaker (Netflix Hystrix Pattern)

-   **Implementation**:

    - Track steering failures in Redis:
        `steering:failures:<vector_id>`
    - If failure rate \> 30% in 5min window → Open circuit (stop
        trying)
    - Return error with HTTP 503 (Service Unavailable)
    - Retry-After header suggests wait time

-   **Behavior**:

        Steering OK 90% of time → Use steering always
        Steering fails 5 times in 100 calls → Circuit opens
        Next 10 calls → Return 503 "Steering temporarily unavailable"
        After 5min → Try again (half-open)
        If OK → Reset circuit

-   **Pros**:

    - Protects worker pool from overload
    - Prevents cascading failures
    - Clients can implement retry logic
    - Good for high-volume services

-   **Cons**:

    - More complex state management
    - Redis coupling
    - Users see 503 errors during recovery

-   **Circuit Breaker**: Explicit (3-state: closed, open, half-open)

# ## Option E: Hybrid (Graceful Degradation + Circuit Breaker)

-   **Strategy**:

    - Layer 1: Always attempt steering/acceleration (graceful
        degradation)
    - Layer 2: If failures exceed threshold → Circuit opens
    - Layer 3: In open state, return informative error with
        Retry-After

-   **Behavior Sequence**:

        Request 1-100: Try steering
          → ~97% succeed, 3% fail → Use base inference
          → Metadata reports [steering_attempted: true/false]

        Requests 101-110: 30% failure rate detected
          → Circuit opens
          → Return 503 + Retry-After: 30s

        Request 140 (after 30s): Half-open state
          → Try steering again
          → If success → Reset circuit
          → If fail → Extend Retry-After, stay open

-   **Pros**:

    - Combines user experience (get answers) with system stability
        (protect workers)
    - Transparent to clients via metadata
    - Self-healing (half-open state)

-   **Cons**: Most complex, requires Redis + monitoring

-   **Effort**: High (3-4 hours)

-   **Best For**: Production-grade distributed system

------------------------------------------------------------------------

# # Question 3: Metadata Payload Optimization (Fix #1 Completion)

**Problem Context:** Current `FluxibriMetadata` design (from Phase 1
spec) includes many fields: - worker_id, tier_selected,
energy_used_mw_s, energy_constrained - steering_applied,
steering_adjusted - response_time_ms, model_name

**Real-World Concern:** - Every response includes metadata - Metadata
serialized in every proto message - At scale: 1000s of requests/sec =
metadata payload overhead - gRPC uses binary format (efficient), but
still measurable

**Research Finding (gRPC Middleware):** Context propagation should
be: 1. **In-band** (proto fields) for critical data (needed by clients)
2. **Out-of-band** (gRPC metadata/headers) for observability (needed by
middleware/logging) 3. **Cached/Deduplicated** (not repeated across
streaming calls)

**Decision Points:**

# ## Option A: Include All Fields in Proto (Current Spec)

-   **Payload per response**: \~200 bytes of metadata + 500 bytes of
    response = 700 bytes
-   **Pros**:
    - Clients always have full context
    - No extra gRPC metadata calls
    - Easy to parse
-   **Cons**:
    - \~28% overhead (metadata) per response
    - Bloats streaming responses (repeated across thousands of tokens)
    - Not all clients need all fields
-   **Scale**: 10k req/sec × 200 bytes = 2 MB/sec metadata only

# ## Option B: Minimal Proto + Out-of-Band Metadata

-   **Proto fields**: worker_id, tier_selected, response_time_ms (only
    essential)
-   **gRPC Metadata** (headers, not in body):
    - `x-fluxibri-energy-used-mw-s`
    - `x-fluxibri-steering-applied`
    - `x-fluxibri-backend-selected`
-   **Pros**:
    - Smaller proto payload (\~50 bytes)
    - Clients can ignore if not needed
    - Observability stays in middleware
-   **Cons**:
    - Clients need to extract from headers
    - Streaming: headers sent once per RPC (efficient)
    - Not all HTTP → gRPC bridges handle metadata well
-   **Scale**: 10k req/sec × 50 bytes = 500 KB/sec metadata

# ## Option C: Tiered Metadata (Configurable Detail Level)

-   **Request Parameter**: `metadata_detail_level` (full \| standard \|
    minimal)

    - `full`: All fields (developer debugging)
    - `standard`: Essential fields (production, default)
    - `minimal`: None (read-only metrics, max performance)

-   **Behavior**:

    ``` protobuf
    enum MetadataDetailLevel {
      FULL = 0;
      STANDARD = 1;
      MINIMAL = 2;
    }
    message QueryRequest {
      string query = 1;
      MetadataDetailLevel metadata_detail_level = 2;  // Default: STANDARD
    }
    ```

-   **Pros**:

    - Clients choose trade-off
    - Scalable (minimal = no overhead)
    - Backward compatible

-   **Cons**:

    - More complex proto/API
    - Server must compute selectively
    - Requires documentation

-   **Effort**: Medium (1-2 hours)

# ## Option D: Metadata in Separate Response Stream

-   **Pattern**: For streaming inference, send metadata in separate
    message

    ``` protobuf
    message QueryResponse {
      oneof content {
        string token = 1;           // Inference token
        FluxibriMetadata metadata = 2;  // Metadata (once, not repeated)
      }
    }
    ```

-   **Behavior**:

    - Send metadata once at stream start
    - Send 1000s of token messages without metadata
    - Clients filter by message type

-   **Pros**:

    - No repeated payload
    - Metadata sent once per stream
    - Scales perfectly for streaming

-   **Cons**:

    - Changes response stream contract
    - Clients must handle two message types
    - Not applicable to unary RPC

-   **Best For**: Streaming inference only

# ## Option E: Hybrid (Proto + Selective Out-of-Band)

-   **In-proto**: worker_id, tier_selected, response_time_ms (always
    needed)

-   **In metadata** (only if requested): Energy metrics, steering
    details

-   **Request flag**: `include_energy_metrics: bool` (default: false)

-   **Behavior**:

    ``` protobuf
    message QueryResponse {
      string response = 1;
      FluxibriMetadata minimal_metadata = 2;

      // Only if requested
      EnergyMetrics energy_metrics = 3;
      SteeringMetrics steering_metrics = 4;
    }
    ```

-   **Pros**:

    - Flexible
    - Backward compatible
    - Opt-in overhead

-   **Cons**: Complexity increases slightly

------------------------------------------------------------------------

# # Research Recommendations

# ## For Question 1 (Error Responses):

**Best Practice** (from RFC 7807 + gRPC community): - **Use Option D or
C** for production systems - **Rationale**: - RFC 7807 is internet
standard (every HTTP library supports parsing) - gRPC metadata for error
context is common pattern (see grpc-ecosystem) - Circuit breaker
requires explicit error codes to identify transient failures -
**Implementation**: 1. Create `ErrorDetail` proto matching RFC 7807
fields 2. Add `error_detail` field to responses (nullable) 3. Return
error codes from enum (e.g., `STEERING_LOAD_FAILED`, `WORKER_TIMEOUT`)
4. CLI/HTTP bridge converts proto to RFC 7807 JSON

# ## For Question 2 (Degradation):

**Best Practice** (from distributed systems research): - **Use Option E
(Hybrid)** for MVP, **Option D (Circuit Breaker)** for later -
**Rationale**: - Graceful degradation improves user experience
immediately - Circuit breaker protects infrastructure - Combination is
industry standard (Netflix Hystrix pattern) - Start simple (silent
fallback), add monitoring layer 2 - **Implementation**: 1. Add fallback
logic (skip steering, use base inference) 2. Add metadata flags
reporting what failed 3. Phase 2: Add circuit breaker + Retry-After

# ## For Question 3 (Metadata):

**Best Practice** (from gRPC middleware research): - **Use Option C or
E** (Tiered or Hybrid) - **Rationale**: - Streaming RPC will dominate
traffic (tokens repeated 1000s times) - Metadata in streaming is handled
once per stream (efficient) - Clients should choose detail level -
**Implementation**: 1. Keep essential fields in proto (always) 2. Move
observability metrics to gRPC metadata headers (if requested) 3. Add
`metadata_detail_level` parameter (Phase 2)

------------------------------------------------------------------------

# # Decision Matrix

  Aspect               Q1 (Errors)   Q2 (Degradation)   Q3 (Metadata)
  -------------------- ------------- ------------------ ---------------
  **Recommended**      Option D/C    Option E           Option C/E
  **MVP**              Option B      Option B           Option A
  **Effort**           2-3 hrs       3-4 hrs            1-2 hrs
  **Affects Proto**    Yes           Yes                Yes
  **Requires Redis**   No            Yes (Phase 2)      No
  **User-Visible**     Yes           Yes                No
  **Phase 1 Fit**      High          High               Medium

------------------------------------------------------------------------

# # Next Steps

Once you provide answers to these 3 questions, I will: 1. Create
`RESEARCH_FINDINGS_LOW_HANGING_FRUITS.md` with detailed best practices
2. Generate copy-paste code examples for chosen options 3. Update
implementation roadmap with exact file locations and line numbers 4.
Create test specifications for validation

**Expected Timeline**: - Questions answered: 30 min - Research
document + code examples: 1 hour - Implementation: 6-8 hours total
(Fixes #1, #2, #3, #5 enhanced)
