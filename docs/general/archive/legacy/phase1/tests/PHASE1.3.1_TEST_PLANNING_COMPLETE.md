---
title: "Phase 1.3.1 Test Planning Summary"
summary: Summary of outcomes from the Phase 1.3.1 interactive web research test planning.
updated: 2025-10-30
---

# Phase 1.3.1 Test Planning - Complete Summary

**Status**: ✅ Planning Complete - Ready for Implementation **Next**:
Implement `server_interactive_test.go` (estimated 4-5 hours)

------------------------------------------------------------------------

# # Planning Deliverables

# ## 1. Comprehensive Test Plan Document

**File**: `PHASE1.3.1_TEST_PLAN.md` (400+ lines)

**Contents**: - ✅ Existing test pattern analysis (42 test files
surveyed) - ✅ Consolidation matrix (what to reuse, what to create, what
to avoid) - ✅ UX flow validation (11 scenarios mapped to test cases) -
✅ Test file architecture (avoid god module, separate
unit/integration) - ✅ Test cases specification (7 askInteractive + 4
ConfirmWebResearch tests) - ✅ Mocking strategy (mockRetriever,
mockServer, sessionFixture, sessionMatcher) - ✅ Implementation
checklist (6 steps, success criteria, estimated time)

# ## 2. Key Findings from Analysis

# ### Reusable Patterns (DRY Approach)

1.  **Global Test Infrastructure** (`server_test.go`)
    - `testMiniredis` - Shared miniredis instance
    - `testRedisClient` - Shared Redis client
    - `cleanRedisForTest()` - Session cleanup helper (supports glob
        patterns)
    - **Impact**: No need to create 11+ miniredis instances (avoids
        BLPOP hangs)
2.  **Table-Driven Tests** (All 42 test files)
    - `tests := []struct` pattern
    - `t.Run()` with `t.Parallel()` (TS-003 requirement)
    - **Impact**: Clear scenario naming, parallel execution
3.  **Test Helpers** (`testutil` package)
    - `testutil.AssertNoError()`, `testutil.AssertEqual()`,
        `testutil.AssertTrue()`
    - `testutil.NewLogger()`, `testutil.NewPerformanceTracker()`
    - **Impact**: Consistent assertions, automatic test documentation
4.  **Mock Functions** (`preview_test.go`)
    - `mockGenerateAnswer()` - Validates parameters, returns fixed
        answer
    - **Impact**: Reuse for preview generation tests
5.  **Test Fixtures** (`preview_test.go`)
    - `poetryDocs()` - High coverage scenario (no recommendation)
    - `aiNewsDocs()` - Low coverage scenario (recommendation needed)
    - **Impact**: Realistic test data for UX scenarios

# ### New Components to Create

1.  **mockRetriever** - Return fixed documents, validate top_k=3
2.  **mockServer** - Minimal Server with stubbed dependencies
3.  **sessionFixture()** - Create realistic interactive sessions
4.  **cacheSession()** - Helper to populate Redis
5.  **sessionMatcher()** - Validate Redis session contents

# ### Anti-Patterns to Avoid

1.  ❌ **Per-test Redis instances** - Causes BLPOP hangs (use global
    testRedisClient)
2.  ❌ **Full Server mocking** - Too complex (test methods directly)
3.  ❌ **God module** - Single 5000+ line test file (separate
    unit/integration)
4.  ❌ **Complex integration tests** - Defer to Phase 1.3.3 (focus on
    unit tests)

------------------------------------------------------------------------

# # Test Cases Specification

# ## askInteractive() Tests (Stage 1) - 7 Test Cases

1.  **TestAskInteractive_NormalFlow_HighCoverage**
    - Scenario: Poetry query, coverage=0.72, no recommendation
    - Validates: Stage=1, RecommendWebResearch=false, session cached
2.  **TestAskInteractive_NormalFlow_LowCoverage**
    - Scenario: AI news query, coverage=0.18, recommendation needed
    - Validates: Stage=1, RecommendWebResearch=true, opportunities
        exist
3.  **TestAskInteractive_SelfRAGBypass_MathQuery**
    - Scenario: Math query (15 \* 3), no retrieval
    - Validates: Self-RAG bypass works, no docs, no web needed
4.  **TestAskInteractive_RetrievalFailed**
    - Scenario: Retrieval service fails
    - Validates: Graceful fallback, coverage=0.0, no recommendation
5.  **TestAskInteractive_SessionCached**
    - Scenario: Normal flow
    - Validates: Redis SET called, TTL=5min, JSON marshaling correct
6.  **TestAskInteractive_EmptyQuery**
    - Scenario: Empty query string
    - Validates: No error, preview generated
7.  **TestAskInteractive_GenerateFailed**
    - Scenario: Generate service fails
    - Validates: Error returned, response=nil

# ## ConfirmWebResearch() Tests (Stage 2) - 4 Test Cases

1.  **TestConfirmWebResearch_Approved_WebResearch**
    - Scenario: User approves web research
    - Validates: Stage=2, full Ask() executed, web-augmented answer,
        citations exist, session deleted
2.  **TestConfirmWebResearch_Declined_CachedPreview**
    - Scenario: User declines web research
    - Validates: Stage=2, cached preview returned, no citations,
        session deleted
3.  **TestConfirmWebResearch_SessionExpired**
    - Scenario: Session TTL expired (fast-forward 6 minutes)
    - Validates: Error returned, "session expired" message
4.  **TestConfirmWebResearch_OneTimeUse**
    - Scenario: Call ConfirmWebResearch() twice
    - Validates: First call succeeds, second call fails (session
        deleted)

------------------------------------------------------------------------

# # UX Consistency Gaps Addressed

# ## Gap 1: Timeout Behavior (10s user decision)

-   **Test Coverage**: Out of scope for unit tests (CLI owns timeout
    logic)
-   **Solution**: Validate in Phase 2.1 (CLI interactive prompts)
-   **Note**: Server is stateless, doesn't enforce timeout

# ## Gap 2: Privacy-First Default (decline on timeout)

-   **Test Coverage**: Unit tests assume explicit decision
    (approved=true/false)
-   **Solution**: Validate in Phase 2.1 (CLI defaults to decline)
-   **Note**: Server accepts both values

# ## Gap 3: Performance Targets (\<2s Stage 1, \<13s Stage 2)

-   **Test Coverage**: Unit tests don't validate latency (synchronous)
-   **Solution**: Create benchmarks in Phase 1.3.4
-   **Note**: Use `testutil.NewPerformanceTracker()` for instrumentation

# ## Gap 4: Session Expiry (5-min TTL)

-   **Test Coverage**: ✅ ADDRESSED in
    `TestConfirmWebResearch_SessionExpired`
-   **Solution**: Use `testMiniredis.FastForward(6 * time.Minute)` to
    test expiry
-   **Note**: Validates Redis TTL behavior without real-time waiting

# ## Gap 5: Stage Transitions (stage=0/1/2)

-   **Test Coverage**: ✅ ADDRESSED in all tests
-   **Solution**: Assert `stage=1` in askInteractive() tests, `stage=2`
    in ConfirmWebResearch() tests
-   **Note**: CLI uses stage to determine UI flow

------------------------------------------------------------------------

# # File Architecture

# ## Proposed Structure (Avoid God Module)

    pkg/orchestrator/
    ├── server_interactive.go              # Implementation (370 lines)
    ├── server_interactive_test.go         # Unit tests (NEW - ~600-800 lines)
    │   ├── Test Helpers (80 lines)
    │   │   ├── mockRetriever()
    │   │   ├── mockServer()
    │   │   ├── sessionFixture()
    │   │   ├── cacheSession()
    │   │   └── sessionMatcher()
    │   ├── askInteractive() Tests (7 tests, ~350 lines)
    │   └── ConfirmWebResearch() Tests (4 tests, ~250 lines)
    ├── interactive_integration_test.go    # Integration tests (OPTIONAL - Phase 1.3.3)
    └── preview_test.go                    # Existing (610 lines, 96.6% coverage)

**Rationale**: - ✅ One test file per implementation file (KISS) - ✅
Unit tests separate from integration tests (separate concerns) - ✅
Helpers in same file as tests (avoid over-abstraction) - ✅ Integration
tests optional (defer to Phase 1.3.3)

------------------------------------------------------------------------

# # Implementation Checklist

# ## Step 1: Create test file (30 min)

-   [ ] Create `pkg/orchestrator/server_interactive_test.go`
-   [ ] Add package, imports, comment header

# ## Step 2: Implement test helpers (60 min)

-   [ ] `mockRetriever()` - Validate top_k, return docs
-   [ ] `mockServer()` - Minimal dependencies
-   [ ] `sessionFixture()` - Create test sessions
-   [ ] `cacheSession()` - Populate Redis
-   [ ] `sessionMatcher()` - Validate Redis contents
-   [ ] `extractSessionID()` - Parse session_id from response

# ## Step 3: Implement askInteractive() tests (120 min)

-   [ ] 7 test cases (see specification above)

# ## Step 4: Implement ConfirmWebResearch() tests (90 min)

-   [ ] 4 test cases (see specification above)

# ## Step 5: Run tests and validate (30 min)

-   [ ] Run tests:
    `go test ./pkg/orchestrator/... -v -run TestAskInteractive`
-   [ ] Run tests:
    `go test ./pkg/orchestrator/... -v -run TestConfirmWebResearch`
-   [ ] Check race conditions: `go test ./pkg/orchestrator/... -race`
-   [ ] Check coverage: `go test ./pkg/orchestrator/... -cover` (target:
    80%+)

# ## Step 6: Refine and document (30 min)

-   [ ] Add missing edge case tests (if coverage \< 80%)
-   [ ] Add comments to complex test logic
-   [ ] Create `PHASE1.3.1_SUMMARY.md` (metrics, coverage, next steps)
-   [ ] Update todo list (mark Phase 1.3.1 complete)

------------------------------------------------------------------------

# # Success Criteria

# ## Coverage Targets

-   [ ] `server_interactive.go`: **80%+ coverage** (370 lines)
-   [ ] `askInteractive()`: **90%+ coverage** (180 lines)
-   [ ] `ConfirmWebResearch()`: **90%+ coverage** (90 lines)

# ## Test Quality Metrics

-   [ ] All 11 test cases implemented (7 + 4)
-   [ ] All tests use `t.Parallel()` (TS-003)
-   [ ] All tests use `cleanRedisForTest()` (isolation)
-   [ ] All tests use `testutil` helpers (DRY)
-   [ ] All tests pass: `go test ./pkg/orchestrator/... -v` ✅
-   [ ] No race conditions: `go test ./pkg/orchestrator/... -race` ✅

# ## UX Consistency Validation

-   [ ] High coverage scenarios don't recommend web research ✅
-   [ ] Low coverage scenarios recommend web research ✅
-   [ ] Math queries bypass retrieval (Self-RAG) ✅
-   [ ] Sessions cached with 5-min TTL ✅
-   [ ] Sessions deleted after use (one-time use) ✅
-   [ ] Session expiry handled gracefully ✅
-   [ ] Stage field correct (1 for preview, 2 for final) ✅

------------------------------------------------------------------------

# # Estimated Time

**Total**: 4-5 hours (including refactoring and documentation)

  Task                                   Time      Notes
  -------------------------------------- --------- ---------------------------
  Create test file                       30 min    Boilerplate, imports
  Implement helpers                      60 min    6 helper functions
  Implement askInteractive() tests       120 min   7 test cases
  Implement ConfirmWebResearch() tests   90 min    4 test cases
  Run tests and validate                 30 min    Coverage, race conditions
  Refine and document                    30 min    Edge cases, summary

------------------------------------------------------------------------

# # Risks and Mitigation

# ## Risk 1: Mock Server Complexity

-   **Issue**: May need to stub more dependencies (LatentConn,
    BackendSelector)
-   **Mitigation**: Focus on testing askInteractive() and
    ConfirmWebResearch() directly (minimal deps)

# ## Risk 2: Integration Test Scope

-   **Issue**: May defer full E2E tests to Phase 1.3.3
-   **Mitigation**: Prioritize unit tests first, integration tests
    optional

# ## Risk 3: Coverage Target

-   **Issue**: May need additional edge case tests to reach 80%+
-   **Mitigation**: Iterate on tests until coverage achieved, use
    `go test -cover` frequently

------------------------------------------------------------------------

# # Next Steps

1.  ✅ **Planning complete** - This document
2.  ⏭️ **Implement tests** - Create `server_interactive_test.go` (4-5
    hours)
3.  ⏭️ **Validate coverage** - Ensure 80%+ coverage achieved
4.  ⏭️ **Create summary** - Document metrics, lessons learned
5.  ⏭️ **Proceed to Phase 2.1** - CLI interactive prompts (after tests
    pass)

------------------------------------------------------------------------

# # Key References

-   **Test Plan**: `PHASE1.3.1_TEST_PLAN.md` (400+ lines, comprehensive)
-   **Global Test Infrastructure Guide**:
    `docs/technical/guides/Global_Test_Infrastructure.md`
-   **Preview Builder Tests** (Proven TDD):
    `pkg/orchestrator/preview_test.go` (610 lines, 96.6% coverage)
-   **Server Tests** (Global Infrastructure):
    `pkg/orchestrator/server_test.go` (TestMain pattern)
-   **Code Quality Rules**:
    `.clinerules/go-code-quality-implementation-rules.md` (TS-001-003)
-   **Implementation**: `pkg/orchestrator/server_interactive.go` (370
    lines, build passing)

------------------------------------------------------------------------

**Ready to proceed with implementation!** 🚀
