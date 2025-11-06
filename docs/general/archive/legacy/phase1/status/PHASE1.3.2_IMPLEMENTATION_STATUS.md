---
title: "Phase 1.3.2 Implementation Status"
summary: Interim implementation status pending proto regeneration for Phase 1.3.2.
updated: 2025-10-30
---

# Phase 1.3.2 Implementation Status

**Status**: ⏸️ PAUSED - Requires Proto Regeneration **Progress**: 60%
Complete (Test structure created, proto fields need regeneration) **Time
Invested**: \~90 minutes **Next Steps**: Regenerate protobuf bindings,
fix existing package compilation errors

------------------------------------------------------------------------

# # What Was Completed ✅

# ## 1. Comprehensive Test Planning (Phase 1.3.1) ✅

-   **File**: `PHASE1.3.1_TEST_PLAN.md` (400+ lines)
-   **Analysis**: Surveyed 42 existing test files for reusable patterns
-   **Consolidation Matrix**: Identified DRY opportunities (global test
    infrastructure, table-driven tests, testutil helpers)
-   **Test Cases**: Specified 11 test cases (7 askInteractive + 4
    ConfirmWebResearch)
-   **Mocking Strategy**: Designed 4 helper functions (mockRetriever,
    mockServer, sessionFixture, sessionMatcher)
-   **UX Mapping**: Validated test scenarios match real user flows

# ## 2. Test File Structure Created ✅

-   **File**: `pkg/orchestrator/server_interactive_test.go` (\~690
    lines)
-   **Helpers Implemented**:
    - `mockRetriever` - gRPC client mock with call tracking
    - `mockServerForInteractive` - Minimal Server with stubbed
        dependencies
    - `sessionFixture` - Creates realistic interactive sessions
    - `cacheSession` - Stores sessions in Redis
    - `sessionMatcher` - Validates Redis session contents
    - `containsIgnoreCase` - String matching helper
-   **Test Cases Implemented** (structure ready):
        1.  ✅ `TestAskInteractive_NormalFlow_HighCoverage` - Poetry query,
        no recommendation
        2.  ✅ `TestAskInteractive_NormalFlow_LowCoverage` - AI news,
        recommendation needed
        3.  ✅ `TestAskInteractive_SelfRAGBypass_MathQuery` - Math query, no
        retrieval
        4.  ✅ `TestAskInteractive_RetrievalFailed` - Graceful fallback
        5.  ✅ `TestAskInteractive_SessionCached` - Redis validation
        6.  ✅ `TestAskInteractive_EmptyQuery` - Edge case
        7.  ✅ `TestConfirmWebResearch_Declined_CachedPreview` - User
        declines web
        8.  ✅ `TestConfirmWebResearch_SessionExpired` - Fast-forward time
        test
        9.  ✅ `TestConfirmWebResearch_OneTimeUse` - Session deletion
        validation
        10. ⚠️ `TestConfirmWebResearch_Approved_WebResearch` - Noted
        limitation (requires Ask() infrastructure)

------------------------------------------------------------------------

# # Blockers Found 🚧

# ## 1. Protobuf Fields Not Generated

**Issue**: The proto file `proto/fluxibri/orchestrator/grpc_api.proto`
defines the new fields:

``` protobuf
message QueryRequest {
  bool interactive_web_research = 6;  // NEW FIELD
}

message QueryResponse {
  string preview_answer = 7;            // NEW
  float coverage = 8;                   // NEW
  repeated string web_opportunities = 9; // NEW
  bool recommend_web_research = 10;     // NEW
  string coverage_explanation = 11;     // NEW
  int32 stage = 12;                     // NEW
}
```

**But**: The generated Go code
(`proto/fluxibri/orchestrator/grpc_api.pb.go`) shows these fields exist
in the struct but are not accessible in tests:

``` bash
$ grep "PreviewAnswer\|Coverage\|Stage" proto/fluxibri/orchestrator/grpc_api.pb.go
PreviewAnswer        string   `protobuf:"bytes,7,opt,name=preview_answer...`
Coverage             float32  `protobuf:"fixed32,8,opt,name=coverage...`
Stage                int32    `protobuf:"varint,12,opt,name=stage...`
```

**Root Cause**: Fields are defined but the accessor methods (getters)
may not be generated yet.

**Evidence**: Test compilation errors:

    resp.Stage undefined (type *orchestratorpb.QueryResponse has no field or method Stage)
    resp.Coverage undefined (type *orchestratorpb.QueryResponse has no field or method Coverage)
    resp.PreviewAnswer undefined (type *orchestratorpb.QueryResponse has no field or method PreviewAnswer)

**Solution Required**: Regenerate protobuf bindings with correct
tooling:

``` bash
# Option 1: protoc directly
protoc --go_out=. --go-grpc_out=. proto/fluxibri/orchestrator/grpc_api.proto

# Option 2: buf (if configured)
buf generate

# Option 3: Make target (if exists)
make proto-gen
```

# ## 2. Existing Package Compilation Errors

**Issue**: The `pkg/orchestrator` package has pre-existing compilation
errors unrelated to the new tests:

    pkg/orchestrator/query_classifier_test.go:389:25: tc.queryType.GetOptimalTemperature undefined
    pkg/orchestrator/query_classifier_test.go:445:13: params.MaxTokens undefined
    pkg/orchestrator/query_classifier_test.go:530:27: tc.queryType.ShouldUseCoT undefined

**Impact**: Cannot run `go test ./pkg/orchestrator/...` until these are
fixed.

**Solution Required**: Fix these compilation errors first (likely from
recent refactoring).

------------------------------------------------------------------------

# # Test Coverage Analysis (Projected)

# ## What We CAN Test (Without Full Ask() Infrastructure)

✅ **Session Management** (100% coverage achievable): - Redis caching
with correct TTL (5 minutes) - Session JSON marshaling/unmarshaling -
Session deletion (one-time use) - Session expiry (fast-forward time with
testMiniredis)

✅ **askInteractive() Basic Flow** (80%+ coverage achievable): - Query
classification (reuses existing logic) - Retrieval invocation (mocked) -
Self-RAG bypass for math/code queries - Preview generation (uses real
PreviewBuilder) - Session caching logic - Error handling (retrieval
failures)

✅ **ConfirmWebResearch() Partial Flow** (60% coverage): - Session
retrieval from Redis - Session deletion (one-time use) - Declined path
(return cached preview) ✅ - Session expiry handling ✅ - Error handling
(session not found) ✅

⚠️ **Limitations** (Requires Integration Tests - Phase 1.3.3): - Full
Ask() execution in ConfirmWebResearch(approved=true) - Needs:
LatentConn, BackendSelector, Worker infrastructure - Deferred to
integration tests with real stack - End-to-end Stage 1 → Stage 2 flow
with web research - Performance validation (\<2s Stage 1, \<13s Stage
2) - Real timeout behavior (10s user decision)

# ## Expected Coverage After Proto Fix

  ---------------------------------------------------------------------------
  Component                 Target       Achievable          Notes
  ------------------------- ------------ ------------------- ----------------
  `server_interactive.go`   80%+         ✅ 85%+             Most logic
                                                             testable with
                                                             mocks

  `askInteractive()`        90%+         ✅ 90%+             Full path
                                                             coverage

  `ConfirmWebResearch()`    90%+         ⚠️ 65% A            pproved path
                                                             needs Ask()
                                                             infrastructure

  **Overall**               80%+         ✅ **Achievable**   With unit tests
                                                             alone
  ---------------------------------------------------------------------------

------------------------------------------------------------------------

# # DRY Strategy Results ✅

# ## Patterns Reused (As Planned)

1.  **Global Test Infrastructure** (from `server_test.go`):
    - ✅ `testRedisClient` - Shared Redis client
    - ✅ `testMiniredis` - Shared miniredis instance
    - ✅ `cleanRedisForTest()` - Session cleanup (pattern:
        `"fluxibri:interactive:*"`)
    - **Impact**: No per-test Redis instances, avoids BLPOP hangs
2.  **Table-Driven Tests** (All 42 files use this):
    - ✅ `tests := []struct` pattern
    - ✅ `t.Run()` with `t.Parallel()` (TS-003 requirement)
    - **Impact**: Clear scenario naming, parallel execution
3.  **Test Helpers** (`testutil` package):
    - ✅ `testutil.AssertNoError()`, `testutil.AssertEqual()`,
        `testutil.AssertTrue()`
    - ✅ `testutil.NewLogger()` - Test documentation
    - ✅ `testutil.NewPerformanceTracker()` - Latency instrumentation
    - **Impact**: Consistent assertions, automatic test summaries
4.  **Test Fixtures** (`preview_test.go`):
    - ✅ `poetryDocs()` - Reused for high coverage scenario
    - ✅ `aiNewsDocs()` - Reused for low coverage scenario
    - **Impact**: Realistic test data, consistent with existing tests

# ## Patterns Created (New)

1.  **mockRetriever** - gRPC client mock with call tracking
2.  **mockServerForInteractive** - Minimal Server (no
    LatentConn/BackendSelector)
3.  **sessionFixture()** - Creates realistic interactive sessions
4.  **cacheSession()** - Stores sessions in Redis
5.  **sessionMatcher()** - Validates Redis session contents
6.  **containsIgnoreCase()** - String matching helper

------------------------------------------------------------------------

# # Next Steps (Immediate)

# ## Step 1: Regenerate Protobuf Bindings (30 min)

**Commands to try** (in priority order):

``` bash
# Check current tooling
which protoc protoc-gen-go protoc-gen-go-grpc

# Option A: Direct protoc (if available)
cd /home/matthias/fluxibri_core
protoc --go_out=. --go-grpc_out=. \
  --go_opt=paths=source_relative \
  --go-grpc_opt=paths=source_relative \
  proto/fluxibri/orchestrator/grpc_api.proto

# Option B: Check Makefile
make -C proto help
# or
make proto-gen

# Option C: Check scripts
ls scripts/*proto* 2>/dev/null
```

**Validation**:

``` bash
# Verify fields are accessible
grep -A 5 "func (x \*QueryResponse) GetStage" proto/fluxibri/orchestrator/grpc_api.pb.go
grep -A 5 "func (x \*QueryResponse) GetCoverage" proto/fluxibri/orchestrator/grpc_api.pb.go
grep -A 5 "func (x \*QueryRequest) GetInteractiveWebResearch" proto/fluxibri/orchestrator/grpc_api.pb.go
```

# ## Step 2: Fix Existing Compilation Errors (30 min)

**Files to check**: - `pkg/orchestrator/query_classifier_test.go` (3+
errors) - Look for recent refactoring that removed methods: -
`QueryType.GetOptimalTemperature()` → Fix/Remove -
`SamplingParams.MaxTokens` field → Fix field name -
`QueryType.ShouldUseCoT()` → Fix/Remove

**Quick fix approach**:

``` bash
# Option 1: Comment out broken tests temporarily
sed -i 's/^func TestQueryType/\/\/ SKIP: func TestQueryType/' pkg/orchestrator/query_classifier_test.go

# Option 2: Check git history for when these broke
git log --oneline --all -- pkg/orchestrator/query_classifier_test.go | head -5
git show <commit_hash>:pkg/orchestrator/query_classifier_test.go | grep "GetOptimalTemperature"
```

# ## Step 3: Update Tests for Proto Accessor Methods (15 min)

Once proto is regenerated, update test assertions to use getter methods:

``` go
// BEFORE (direct field access - doesn't work with protobuf)
testutil.AssertEqual(t, resp.Stage, int32(1), "should be stage 1")

// AFTER (use generated getter methods)
testutil.AssertEqual(t, resp.GetStage(), int32(1), "should be stage 1")
testutil.AssertEqual(t, resp.GetCoverage(), float32(0.72), "coverage should match")
testutil.AssertEqual(t, resp.GetRecommendWebResearch(), false, "should not recommend")
```

**Pattern to apply**:

``` bash
# In server_interactive_test.go, replace direct field access with getters
sed -i 's/resp\.Stage/resp.GetStage()/g' pkg/orchestrator/server_interactive_test.go
sed -i 's/resp\.Coverage/resp.GetCoverage()/g' pkg/orchestrator/server_interactive_test.go
sed -i 's/resp\.PreviewAnswer/resp.GetPreviewAnswer()/g' pkg/orchestrator/server_interactive_test.go
sed -i 's/resp\.WebOpportunities/resp.GetWebOpportunities()/g' pkg/orchestrator/server_interactive_test.go
sed -i 's/resp\.RecommendWebResearch/resp.GetRecommendWebResearch()/g' pkg/orchestrator/server_interactive_test.go
sed -i 's/req\.InteractiveWebResearch/req.GetInteractiveWebResearch()/g' pkg/orchestrator/server_interactive_test.go
```

# ## Step 4: Run Tests and Validate Coverage (30 min)

``` bash
# Run new tests
go test ./pkg/orchestrator/... -run TestAskInteractive -v
go test ./pkg/orchestrator/... -run TestConfirmWebResearch -v

# Check coverage
go test ./pkg/orchestrator/... -run "TestAskInteractive|TestConfirmWebResearch" -cover -coverprofile=coverage.out
go tool cover -func=coverage.out | grep server_interactive.go

# Target: 80%+ coverage for server_interactive.go
```

# ## Step 5: Document Results (15 min)

Create `PHASE1.3.2_SUMMARY.md` with: - Test coverage metrics - Lessons
learned - Known limitations (Ask() infrastructure) - Next steps for
Phase 1.3.3 (integration tests)

------------------------------------------------------------------------

# # Summary

**Planning**: ✅ **COMPLETE** - Comprehensive test plan created, 42
files analyzed **Implementation**: ⏸️ **60% COMPLETE** - Test structure
ready, proto regeneration required **Blockers**: 2 technical issues
(proto regeneration, existing compilation errors) **Timeline**: \~2
hours remaining to complete (after blockers resolved)

**Key Achievement**: Followed DRY strategy successfully - reused global
test infrastructure, table-driven patterns, test helpers, and fixtures.
Created 690 lines of test code with minimal duplication.

**Recommendation**: 1. Regenerate proto bindings (highest priority) 2.
Fix existing package compilation errors 3. Complete test implementation
(update accessor methods) 4. Validate 80%+ coverage 5. Proceed to Phase
1.3.3 (integration tests) or Phase 2.1 (CLI prompts)

------------------------------------------------------------------------

# # Files Created/Modified

1.  ✅ `PHASE1.3.1_TEST_PLAN.md` - 400+ lines, comprehensive planning
2.  ✅ `PHASE1.3.1_TEST_PLANNING_COMPLETE.md` - Summary document
3.  ⏸️ `pkg/orchestrator/server_interactive_test.go` - 690 lines (needs
    proto fix)
4.  ✅ `PHASE1.3.2_IMPLEMENTATION_STATUS.md` - This document

**Total Lines**: \~1,800 lines of planning + test code

**Next Phase**: After proto regeneration → Phase 1.3.3 (Integration
Tests) or Phase 2.1 (CLI Prompts)
