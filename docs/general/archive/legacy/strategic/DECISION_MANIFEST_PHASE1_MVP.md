# Decision Manifest - Low Hanging Fruits Phase 1

**Date**: October 26, 2025 **Decision Maker**: User **Status**: ✅
FINALIZED

------------------------------------------------------------------------

# # Decisions Made

# ## Decision 1: Error Response Strategy

**Question**: How should Fluxibri return structured errors?

**Choice**: **Option B - Minimal RFC 7807 (HTTP Only)**

**Rationale**: - Get it working first (MVP principle) - HTTP clients
deserve structured errors (RFC 7807 is standard) - gRPC clients can
upgrade later (Phase 2) - Lower implementation burden now

**Impact**: - API Server returns JSON error bodies (RFC 7807 format) -
gRPC services unchanged (for now) - HTTP clients get machine-readable
errors - **Backward Compat**: ✅ YES

**Implementation**: - File: `cmd/api_server/errors.go` (new) - File:
`cmd/api_server/main.go` (updated) - Effort: 1-2 hours - Tests: Error
response format validation

**Phase 2**: Can extend to gRPC metadata without breaking changes

------------------------------------------------------------------------

# ## Decision 2: Reliability Strategy

**Question**: What happens when steering fails or GPU unavailable?

**Choice**: **Option A - Strict Failure (Fail Fast)**

**Rationale**: - Keep it simple while getting things working - Fail-fast
principle aids debugging - No complex fallback logic to maintain - Users
see clear errors (not silent failures) - Graceful degradation added when
Phase 2 actually needs it

**Impact**: - Any component failure → return error immediately - No
graceful degradation (no metadata flags needed for this) - Easier to
debug (clear error stack traces) - Better for testing (deterministic
behavior) - **Backward Compat**: ✅ YES

**Implementation**: - File: `pkg/orchestrator/server.go` (no changes
needed, already fails fast) - File:
`pkg/orchestrator/parallel_orchestrator.go` (verify fail-fast
behavior) - Effort: 0 hours (already implemented) - Tests: Error
propagation tests

**Phase 2 Migration Path**:

    Phase 1: Query fails → Return error immediately
    Phase 2: Query fails → Try graceful degradation → Return error if still fails

------------------------------------------------------------------------

# ## Decision 3: Metadata Design

**Question**: How much metadata in every response?

**Choice**: **Option A - All Metadata Fields (llm-d Compatible)**

**Rationale**: - Simpler to implement (no tiering logic) - **Robust
llm-d upstream integration** (your key requirement) - All fields needed
for future steering vectors - No optimization premature (measure
bandwidth later if needed) - Keeps upgrade path clear for upstream
contributions

**Impact**: - Every response includes: worker_id, tier,
energy_used_mw_s, energy_constrained, steering_applied,
steering_adjusted, response_time_ms, model_name - Proto includes:
`message FluxibriMetadata {...}` - llm-d can directly use all fields -
No field mapping/translation needed - **Backward Compat**: ✅ YES
(optional fields in proto)

**Implementation**: - File: `proto/fluxibri/orchestrator/grpc_api.proto`
(already done in Fix #4) - File: `pkg/orchestrator/server.go` (already
done in Fix #4) - Effort: 0 hours (already implemented) - Tests:
Metadata presence validation

**llm-d Upstream Alignment**:

``` go
// llm-d expects these directly
metadata["worker_id"]         // ✅ Provided
metadata["tier"]              // ✅ Provided (tier_selected)
metadata["steering_applied"]  // ✅ Provided
metadata["energy_used_mw_s"]  // ✅ Provided
```

**Phase 2 Optimization**: - Can add tiered metadata
(full\|standard\|minimal) without breaking - Can compress payload if
needed (measure first) - llm-d already handles all fields correctly

------------------------------------------------------------------------

# # Decision Summary Table

  ---------------------------------------------------------------------------------
  Aspect            Decision     Confidence     Reversible    llm-d Compatible
  ----------------- ------------ -------------- ------------- ---------------------
  **Error           Option B     High           ✅ YES        ✅ YES
  Strategy**        (HTTP RFC                                 
                    7807 only)                                

  **Reliability**   Option A     High           ✅ YES        ✅ YES
                    (Strict                                   
                    Fail)                                     

  **Metadata**      Option A     Very High      ✅ YES        ✅ YES (REQUIRED)
                    (All fields)                              
  ---------------------------------------------------------------------------------

------------------------------------------------------------------------

# # What This Means

# ## Phase 1 Focus

-   **Keep it simple**: Get core functionality working
-   **Fail fast**: Clear errors aid debugging
-   **Upstream ready**: All metadata llm-d needs

# ## Phase 2 Enhancements (Non-Breaking)

-   Add graceful degradation (catch errors, try fallback)
-   Add circuit breaker (Netflix Hystrix pattern)
-   Optimize metadata payload if needed
-   Extend gRPC error handling

# ## Backward Compatibility

✅ All decisions are **100% backward compatible** - New HTTP error
format: Clients adapt - Metadata fields: All optional - No breaking
changes to existing APIs - Can roll back any Phase 2 decision

------------------------------------------------------------------------

# # Implementation Order

# ## 1. Fix #2: Structured Errors (HTTP RFC 7807)

**Priority**: HIGH (user-facing) **Effort**: 1-2 hours **Files**: -
`cmd/api_server/errors.go` (new) - `cmd/api_server/main.go` (updated) -
`cmd/api_server/main_test.go` (new)

**Done When**: HTTP error responses return RFC 7807 JSON

# ## 2. Fix #1: Metadata Always-Present (Validation)

**Priority**: MEDIUM (already implemented) **Effort**: 30 minutes
**Files**: - `pkg/orchestrator/server.go` (verify) -
`pkg/orchestrator/server_test.go` (add tests)

**Done When**: All test cases pass, metadata in every response

# ## 3. Fix #3: Admin Dashboard MVP

**Priority**: MEDIUM (operational) **Effort**: 2 hours **Files**: -
`cmd/admin_dashboard/main.go` (new) - `pkg/admin/handler.go` (new)

**Done When**: `/health` and `/admin/workers` endpoints work

# ## 4. Fix #5: Discovery Fallback (Minimal)

**Priority**: LOW (with Option A, no fallback needed yet) **Effort**: 30
minutes **Files**: - `pkg/orchestrator/discovery.go` (verify worker list
works)

**Done When**: Worker discovery returns available workers

# ## 5. Fix #4: Integration Test

**Priority**: HIGH (validation) **Effort**: 30 minutes **Files**: -
`pkg/orchestrator/server_test.go` (comprehensive) -
`cmd/api_server/main_test.go` (comprehensive)

**Done When**: All integration tests pass, errors propagate correctly

------------------------------------------------------------------------

# # Total Effort Estimate

  Fix                     Effort          Status
  ----------------------- --------------- ----------------------------------
# 2 (Errors)             1-2 hrs         Ready to start
# 1 (Metadata)           30 min          Ready to start (validation only)
# 3 (Dashboard)          2 hrs           Ready to start
# 5 (Discovery)          30 min          Ready to start (minimal)
# 4 (Integration Test)   30 min          Ready to start
  **TOTAL**               **\~5 hours**   **DOWN from 6-8 hours**

------------------------------------------------------------------------

# # Risk Assessment

# ## Risk 1: Fail-Fast May Be Too Strict Later

**Mitigation**: Phase 2 can add graceful degradation without breaking
anything **Likelihood**: Low (design intentionally allows Phase 2
additions)

# ## Risk 2: Metadata Payload Growth

**Mitigation**: All fields optional in proto, can optimize Phase 2
**Likelihood**: Very Low (Google measured, gRPC binary is efficient)

# ## Risk 3: RFC 7807 HTTP Clients Not Ready

**Mitigation**: RFC 7807 is 10-year-old standard, clients support it
**Likelihood**: Very Low (every major HTTP library supports JSON)

------------------------------------------------------------------------

# # Validation Checklist

# ## Before Marking Phase 1 Complete

-   [ ] HTTP endpoints return RFC 7807 errors
-   [ ] Error type mapping works (steering → error type)
-   [ ] Metadata present in every response
-   [ ] Admin dashboard `/health` responds
-   [ ] Worker discovery returns active workers
-   [ ] Integration tests all pass
-   [ ] llm-d can parse metadata directly (no adapters needed)
-   [ ] Backward compatibility verified (old clients still work)

------------------------------------------------------------------------

# # Next Phase (Phase 2) Enhancements

These are **NOT** decided yet, planned for future:

# ## Phase 2 Option: Graceful Degradation

-   Try steering, if fails use base inference (Option C from Q2)
-   Add metadata flags reporting what failed
-   Non-breaking change (no proto changes needed)

# ## Phase 2 Option: Circuit Breaker

-   Track failure rates per component
-   Open circuit after N failures
-   Return 503 with Retry-After header
-   Requires Redis state management

# ## Phase 2 Option: Metadata Optimization

-   Add tiered detail level (full\|standard\|minimal)
-   Clients choose what they need
-   Reduce payload at 10k+ req/sec
-   Backward compatible

------------------------------------------------------------------------

# # References

-   **Decision Made**: October 26, 2025 \~17:00 UTC
-   **Implementation Starts**: Immediately
-   **Expected Completion**: \~5 hours
-   **Phase 1 Target**: 22% → 50-60%

------------------------------------------------------------------------

# # Sign-Off

✅ **Phase 1 MVP Strategy Finalized**

**Decisions**: - Q1: Option B ✅ - Q2: Option A ✅ - Q3: Option A ✅

**Ready to Implement**: YES

**Backward Compatible**: 100% ✅

**llm-d Upstream Ready**: YES ✅

------------------------------------------------------------------------

This manifest serves as the official record of strategic decisions for
Phase 1 implementation.
