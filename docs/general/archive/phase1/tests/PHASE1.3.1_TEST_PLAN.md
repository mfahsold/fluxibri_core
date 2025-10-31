---
title: "Phase 1.3.1 Test Plan"
summary: Detailed unit and integration test plan for interactive web research in Phase 1.3.1.
updated: 2025-10-30
---

# Phase 1.3.1 Test Plan - Interactive Web Research Unit Tests

**Status**: Planning Complete - Ready for Implementation **Target
Coverage**: 80%+ for `server_interactive.go` (370 lines)
**Methodology**: TDD proven in Phase 1.1 (96.6% coverage achieved)
**Files to Create**: `server_interactive_test.go`, optional
`interactive_integration_test.go`

# # Executive Summary

This document analyzes 42 existing test files in `pkg/orchestrator/` to
identify reusable patterns, consolidation opportunities, and UX
consistency gaps. The plan balances DRY principles with modularity
(avoiding god modules) and ensures tests validate the actual user
experience.

**Key Findings**: - ✅ **Global Test Infrastructure**: `server_test.go`
provides `testMiniredis`, `testRedisClient`, `cleanRedisForTest()` -
REUSE - ✅ **Table-Driven Pattern**: All tests use `tests := []struct` -
ADOPT - ✅ **Test Helpers**: `testutil.NewLogger()`,
`testutil.AssertNoError()` - REUSE - ✅ **Mock Patterns**:
`mockGenerateAnswer()` from `preview_test.go` - REUSE - ⚠️ **Server
Testing Complexity**: Many high-level Server tests are SKIPPED (need
full infrastructure) - ✅ **Solution**: Test `askInteractive()` and
`ConfirmWebResearch()` with focused mocks (minimal infrastructure)

------------------------------------------------------------------------

# # Table of Contents

1.  [Existing Test Pattern Analysis](#1-existing-test-pattern-analysis)
2.  [Consolidation Matrix](#2-consolidation-matrix)
3.  [UX Flow Validation](#3-ux-flow-validation)
4.  [Test File Architecture](#4-test-file-architecture)
5.  [Test Cases Specification](#5-test-cases-specification)
6.  [Mocking Strategy](#6-mocking-strategy)
7.  [Implementation Checklist](#7-implementation-checklist)

------------------------------------------------------------------------

# # 1. Existing Test Pattern Analysis

# ## 1.1 Global Test Infrastructure (`server_test.go`)

**Pattern**: TestMain with shared fixtures (recommended by
`Global_Test_Infrastructure.md`)

``` go
// Global test infrastructure - initialized once per package in TestMain
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
    testRegistry    *noderegistry.NodeRegistry
    testTempDir     string
)

func TestMain(m *testing.M) {
    // Setup: Initialize shared resources
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()
    testRedisClient = redis.NewClient(&redis.Options{Addr: testMiniredis.Addr()})
    // ... registry setup

    code := m.Run()

    // Cleanup: Tear down shared resources
    testRedisClient.Close()
    testMiniredis.Close()
    os.Exit(code)
}

// cleanRedisForTest flushes test-specific Redis keys to ensure test isolation.
// Supports both exact keys and glob patterns (e.g., "fluxibri:interactive:*")
func cleanRedisForTest(t *testing.T, keys ...string) {
    // ... implementation (handles patterns with SCAN)
}
```

**Reusability**: ✅ **REUSE THIS PATTERN** - `testRedisClient` for
session storage tests - `cleanRedisForTest("fluxibri:interactive:*")`
for session cleanup - No need to create per-test Redis instances

**Example Usage** (from `prompt_tuner_test.go`):

``` go
func TestPromptTuner(t *testing.T) {
    cleanRedisForTest(t, "prompt:*")  // Clean before test
    tuner := newPromptTuner(testRedisClient)  // Use global client
    // ... test logic
}
```

# ## 1.2 Table-Driven Tests (`query_classifier_test.go`, `preview_test.go`)

**Pattern**: All tests use `tests := []struct` pattern

``` go
func TestSomething(t *testing.T) {
    tests := []struct {
        name     string
        input    string
        expected string
        // ... test case fields
    }{
        {"Scenario1", "input1", "expected1"},
        {"Scenario2", "input2", "expected2"},
        // ... many scenarios
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()  // TS-003 requirement
            // ... test logic
        })
    }
}
```

**Reusability**: ✅ **ADOPT THIS PATTERN** - All test cases in
server_interactive_test.go will use this - Supports parallel execution
(TS-003 requirement) - Clear scenario naming

**Example from `preview_test.go`** (74 subtests):

``` go
func TestPreviewBuilder_BuildLocalPreview(t *testing.T) {
    tests := []struct {
        name                   string
        query                  string
        docs                   []*pb.Document
        coverage               float32
        expectedAnswer         string
        expectRecommend        bool
        // ... more fields
    }{
        {"Poetry_HighCoverage_NoGap", "what is a poem?", poetryDocs(), 0.72, "A poem is...", false},
        {"AINews_LowCoverage_RecencyGap", "what happened in AI research this week?", aiNewsDocs(), 0.18, "Our local docs...", true},
        // ... 3 more scenarios
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()
            // ... test logic
        })
    }
}
```

# ## 1.3 Test Helpers (`testutil` package)

**Pattern**: Centralized assertion and logging helpers

``` go
// Assertions
testutil.AssertNoError(t, err, "should not error")
testutil.AssertNotNil(t, obj, "should not be nil")
testutil.AssertEqual(t, got, want, "should match expected")
testutil.AssertTrue(t, condition, "should be true")

// Logging (from preview_test.go)
logger := testutil.NewLogger(t)
perf := testutil.NewPerformanceTracker(t)
defer func() {
    logger.Summary()
    perf.Report()
}()

logger.Step("Testing askInteractive()")
logger.Metric("query", tt.query, "string")
logger.Metric("coverage", tt.coverage, "float32")
logger.Success("Preview validation complete")
```

**Reusability**: ✅ **REUSE EXTENSIVELY** - Use for all assertions
(consistent error messages) - Use logger for test documentation - Use
performance tracker for latency validation

# ## 1.4 Mock Functions (`preview_test.go`)

**Pattern**: Test-specific mock generators

``` go
// mockGenerateAnswer creates a test answer generator that validates parameters
func mockGenerateAnswer(t *testing.T, expectedAnswer string) func(context.Context, string, int, string) (string, error) {
    return func(ctx context.Context, prompt string, maxTokens int, tier string) (string, error) {
        t.Helper()

        // Validate parameters
        testutil.AssertEqual(t, maxTokens, 200, "preview should use 200 tokens max")
        testutil.AssertEqual(t, tier, "micro", "preview should use micro tier")

        return expectedAnswer, nil
    }
}
```

**Reusability**: ✅ **CREATE SIMILAR MOCKS** - `mockRetriever()` -
validates top_k=3, returns fixed docs - `mockGenerate()` - reuse from
preview_test.go - `mockRedisSession()` - validates session caching
behavior

# ## 1.5 Fixtures (`preview_test.go`)

**Pattern**: Realistic test data generators

``` go
// poetryDocs returns realistic poetry documents for testing high coverage scenarios
func poetryDocs() []*pb.Document {
    return []*pb.Document{
        {DocId: "poetry_basics.pdf", Content: "A poem is a piece of writing..."},
        {DocId: "metaphors_guide.txt", Content: "Poetry employs metaphors..."},
        {DocId: "poetic_forms.md", Content: "Poetic forms include sonnets..."},
    }
}

// aiNewsDocs returns outdated AI documents for testing low coverage + recency gap
func aiNewsDocs() []*pb.Document {
    return []*pb.Document{
        {DocId: "ai_trends_2023.pdf", Content: "Archived AI trends from 2023..."},
    }
}
```

**Reusability**: ✅ **REUSE EXISTING FIXTURES** - `poetryDocs()` for
high coverage scenarios (no recommendation) - `aiNewsDocs()` for low
coverage scenarios (recommendation needed) - Create
`interactiveSession()` fixture for session tests

------------------------------------------------------------------------

# # 2. Consolidation Matrix

# ## 2.1 What to REUSE (DRY Principle)

  -----------------------------------------------------------------------------------------
  Component                  Source File         Reusability   Usage in
                                                               server_interactive_test.go
  -------------------------- ------------------- ------------- ----------------------------
  **Global testRedisClient** `server_test.go`    ✅ HIGH       Use for session storage
                                                               tests (no new instance)

  **Global testMiniredis**   `server_test.go`    ✅ HIGH       Use for session expiry tests
                                                               (Fast Forward time)

  **cleanRedisForTest()**    `server_test.go`    ✅ HIGH       Clean
                                                               `fluxibri:interactive:*`
                                                               keys before tests

  **testutil helpers**       `testutil` package  ✅ HIGH       Use for all assertions,
                                                               logging, perf tracking

  **Table-driven pattern**   All 42 test files   ✅ HIGH       Use for all test functions

  **mockGenerateAnswer()**   `preview_test.go`   ✅ MEDIUM     Reuse for preview generation
                                                               tests

  **Test fixtures (docs)**   `preview_test.go`   ✅ MEDIUM     Reuse poetryDocs(),
                                                               aiNewsDocs() for scenarios

  **t.Parallel()**           All test files      ✅ HIGH       Required for all tests
                                                               (TS-003)
  -----------------------------------------------------------------------------------------

# ## 2.2 What to CREATE (New Functionality)

  ------------------------------------------------------------------------
  Component              Reason             Implementation
  ---------------------- ------------------ ------------------------------
  **mockRetriever**      Need Retriever     Return fixed documents,
                         mock for           validate top_k=3
                         askInteractive()   

  **mockServer           Need Server with   Stub LatentConn,
  (minimal)**            minimal deps for   BackendSelector, use real
                         testing            PreviewBuilder

  **sessionFixture()**   Need realistic     Create interactiveSession with
                         session objects    all fields

  **sessionMatcher()**   Need to validate   Helper to verify Redis JSON
                         session cache      marshaling
                         contents           
  ------------------------------------------------------------------------

# ## 2.3 What to AVOID (Anti-Patterns)

  -------------------------------------------------------------------------
  Anti-Pattern            Why Avoid          Alternative
  ----------------------- ------------------ ------------------------------
  **Per-test Redis        Creates 42+        Use global testRedisClient +
  instances**             miniredis          cleanRedisForTest()
                          instances (slow,   
                          hangs)             

  **Full Server mocking** Requires           Test askInteractive() and
                          LatentConn,        ConfirmWebResearch() directly
                          BackendSelector,   
                          etc. (complex)     

  **God module**          Single 5000+ line  Separate unit tests
                          test file          (server_interactive_test.go)
                                             from integration (optional)

  **Complex integration   Need full Docker   Mark as t.Skip() for now,
  tests**                 stack (out of      defer to Phase 1.3.3
                          scope)             
  -------------------------------------------------------------------------

------------------------------------------------------------------------

# # 3. UX Flow Validation

# ## 3.1 End-User UX Steps (From Requirements)

**Stage 1: Preview Generation** (\<2s target) 1. User:
`./fluxibri ask "what happened in AI research this week?" --interactive`
2. Orchestrator: Classify query (factual), retrieve top 3 docs, check
Self-RAG bypass (no - not math/code) 3. Preview Builder: Generate
preview answer (200 tokens, micro tier) 4. Session Manager: Cache
session in Redis (5-min TTL, one-time use) 5. Response: Return preview
answer, coverage (0.18), opportunities (\["Recent updates...", "Latest
news coverage..."\]), recommend=true, stage=1

**Stage 2: User Decision** (10s timeout, privacy-first) 6. CLI: Display
preview, opportunities, recommendation 7. User: Approve/Decline/Timeout
(default: Decline on timeout) 8. CLI: Send
ConfirmWebResearch(session_id, approved=true/false)

**Stage 2: Final Answer** (\<13s target) 9. Orchestrator: Retrieve
session from Redis, delete (one-time use) 10. If approved: Execute full
Ask() with web research, return final answer + citations 11. If
declined: Return cached preview answer (no web call) 12. Response:
Return final answer, stage=2

# ## 3.2 Test Scenarios Mapped to UX Flows

  ----------------------------------------------------------------------------------------------
  Scenario          UX Step  Test Case                                         Expected Behavior
  ----------------- -------- ------------------------------------------------- -----------------
  **High Coverage   Stage 1  `TestAskInteractive_NormalFlow_HighCoverage`      No recommendation
  Poetry**                                                                     (coverage=0.72
                                                                               \>= threshold)

  **Low Coverage AI Stage 1  `TestAskInteractive_NormalFlow_LowCoverage`       Recommend web
  News**                                                                       research
                                                                               (coverage=0.18 \<
                                                                               0.75,
                                                                               opportunities
                                                                               exist)

  **Math Query**    Stage 1  `TestAskInteractive_SelfRAGBypass_MathQuery`      No retrieval
                                                                               (Self-RAG
                                                                               bypass), preview
                                                                               from generate
                                                                               only

  **Retrieval       Stage 1  `TestAskInteractive_RetrievalFailed`              Graceful fallback
  Failure**                                                                    (coverage=0.0, no
                                                                               docs, no
                                                                               recommendation)

  **Session         Stage 1  `TestAskInteractive_SessionCached`                Verify Redis SET
  Caching**                                                                    called with 5-min
                                                                               TTL, JSON
                                                                               marshaling
                                                                               correct

  **Approved Web    Stage 2  `TestConfirmWebResearch_Approved_WebResearch`     Session
  Research**                                                                   retrieved,
                                                                               deleted, full
                                                                               Ask() executed,
                                                                               web-augmented
                                                                               answer

  **Declined Web    Stage 2  `TestConfirmWebResearch_Declined_CachedPreview`   Session
  Research**                                                                   retrieved,
                                                                               deleted, cached
                                                                               preview returned
                                                                               (no web call)

  **Session         Stage 2  `TestConfirmWebResearch_SessionExpired`           Error returned
  Expired**                                                                    ("session expired
                                                                               or not found")

  **One-Time Use**  Stage 2  `TestConfirmWebResearch_OneTimeUse`               Second call fails
                                                                               (session already
                                                                               deleted)

  **Timeout         CLI      (Deferred)                                        10s timeout,
  Behavior**        (Phase                                                     privacy-first
                    2.1)                                                       default (decline)

  **Performance**   Stage 1  (Phase 1.3.4)                                     \<2s latency
                                                                               (benchmark, not
                                                                               unit test)
  ----------------------------------------------------------------------------------------------

# ## 3.3 UX Consistency Gaps to Address

**Gap 1: Timeout Behavior** (10s user decision) - **Test Coverage**:
Unit tests don't test CLI timeout (out of scope for
server_interactive_test.go) - **Solution**: Validate in Phase 2.1 (CLI
interactive prompts) with integration tests - **Note**: Server doesn't
enforce timeout (stateless); CLI owns timeout logic

**Gap 2: Privacy-First Default** (decline on timeout) - **Test
Coverage**: Unit tests assume explicit user decision
(approved=true/false) - **Solution**: Validate in Phase 2.1 (CLI prompts
default to decline) - **Note**: Server accepts both approved=true and
approved=false

**Gap 3: Performance Targets** (\<2s Stage 1, \<13s Stage 2) - **Test
Coverage**: Unit tests don't validate latency (synchronous) -
**Solution**: Create benchmarks in Phase 1.3.4 (performance
benchmarks) - **Note**: Use `testutil.NewPerformanceTracker()` for
instrumentation

**Gap 4: Session Expiry** (5-min TTL) - **Test Coverage**: Unit tests
can fast-forward time with
`testMiniredis.FastForward(6 * time.Minute)` - **Solution**: Add
`TestConfirmWebResearch_SessionExpired_FastForward` test - **Note**:
Validates Redis TTL behavior, not real-time waiting

**Gap 5: Stage Transitions** (stage=0/1/2) - **Test Coverage**: Unit
tests validate stage field in response - **Solution**: Assert `stage=1`
in askInteractive() tests, `stage=2` in ConfirmWebResearch() tests -
**Note**: CLI uses stage to determine UI flow (display preview vs final
answer)

------------------------------------------------------------------------

# # 4. Test File Architecture

# ## 4.1 File Structure (Avoid God Module)

    pkg/orchestrator/
    ├── server_interactive.go              # Implementation (370 lines)
    ├── server_interactive_test.go         # Unit tests (NEW - this plan) ~600-800 lines
    │   ├── TestAskInteractive_*           # Stage 1 tests (7 test cases)
    │   ├── TestConfirmWebResearch_*       # Stage 2 tests (4 test cases)
    │   ├── Helper: mockRetriever()        # Mock Retriever service
    │   ├── Helper: mockServer()           # Minimal Server for testing
    │   ├── Helper: sessionFixture()       # Create test sessions
    │   └── Helper: sessionMatcher()       # Validate Redis session contents
    ├── interactive_integration_test.go    # Integration tests (OPTIONAL - Phase 1.3.3)
    │   ├── TestInteractiveFlow_EndToEnd  # Full Stage 1→2 flow
    │   ├── TestInteractiveFlow_Timeout   # Timeout behavior (requires real time)
    │   └── TestInteractiveFlow_Performance # Latency validation
    └── preview_test.go                    # Existing (610 lines, 74 subtests, 96.6% coverage)

**Rationale**: - **One test file per implementation file** (KISS
principle from `PREVIEW_BUILDER_TEST_PLAN.md`) - **Unit tests separate
from integration tests** (separate concerns) - **Helpers in same file as
tests** (avoid test utilities package for one-off mocks) - **Integration
tests optional** (can defer to Phase 1.3.3 if unit tests achieve 80%+
coverage)

# ## 4.2 Test Organization Within File

``` go
// server_interactive_test.go structure
package orchestrator

import (...)

// ============================================================================
// Test Helpers - Mocks and Fixtures (DRY)
// ============================================================================

// mockRetriever creates a test Retriever that returns fixed documents
func mockRetriever(t *testing.T, docs []*pb.Document) *stubRetriever { ... }

// mockServer creates a minimal Server with stubbed dependencies
func mockServer(t *testing.T) *Server { ... }

// sessionFixture creates a realistic interactive session for testing
func sessionFixture(query string, coverage float32) *interactiveSession { ... }

// sessionMatcher validates Redis session contents
func sessionMatcher(t *testing.T, sessionID string, expected *interactiveSession) { ... }

// ============================================================================
// Unit Tests - askInteractive() (Stage 1)
// ============================================================================

func TestAskInteractive_NormalFlow_HighCoverage(t *testing.T) { ... }
func TestAskInteractive_NormalFlow_LowCoverage(t *testing.T) { ... }
func TestAskInteractive_SelfRAGBypass_MathQuery(t *testing.T) { ... }
func TestAskInteractive_RetrievalFailed(t *testing.T) { ... }
func TestAskInteractive_SessionCached(t *testing.T) { ... }
func TestAskInteractive_EmptyQuery(t *testing.T) { ... }
func TestAskInteractive_GenerateFailed(t *testing.T) { ... }

// ============================================================================
// Unit Tests - ConfirmWebResearch() (Stage 2)
// ============================================================================

func TestConfirmWebResearch_Approved_WebResearch(t *testing.T) { ... }
func TestConfirmWebResearch_Declined_CachedPreview(t *testing.T) { ... }
func TestConfirmWebResearch_SessionExpired(t *testing.T) { ... }
func TestConfirmWebResearch_OneTimeUse(t *testing.T) { ... }
```

**Rationale**: - **Grouped by function under test** (clear
organization) - **Helpers at top** (easy to find) - **Comments separate
sections** (visual clarity) - **Parallel execution** (t.Parallel() in
all tests)

------------------------------------------------------------------------

# # 5. Test Cases Specification

# ## 5.1 askInteractive() Tests (Stage 1) - 7 Test Cases

# ### Test 1: Normal Flow - High Coverage (No Recommendation)

``` go
func TestAskInteractive_NormalFlow_HighCoverage(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServer(t)
    req := &pb.QueryRequest{
        Query:                  "what is a poem?",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, resp.Stage, int32(1), "should be stage 1")
    testutil.AssertEqual(t, resp.Coverage, float32(0.72), "coverage should match")
    testutil.AssertEqual(t, resp.RecommendWebResearch, false, "should NOT recommend (coverage >= 0.75)")
    testutil.AssertEqual(t, len(resp.WebOpportunities), 0, "no opportunities for poetry")
    testutil.AssertNotEqual(t, resp.PreviewAnswer, "", "preview answer should exist")

    // Verify session cached in Redis
    sessionID := extractSessionID(resp)
    sessionMatcher(t, sessionID, &interactiveSession{
        Query:         "what is a poem?",
        Coverage:      0.72,
        Recommend:     false,
        // ... more fields
    })
}
```

# ### Test 2: Normal Flow - Low Coverage (Recommendation)

``` go
func TestAskInteractive_NormalFlow_LowCoverage(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServer(t)
    req := &pb.QueryRequest{
        Query:                  "what happened in AI research this week?",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, resp.Stage, int32(1), "should be stage 1")
    testutil.AssertEqual(t, resp.Coverage, float32(0.18), "coverage should be low")
    testutil.AssertEqual(t, resp.RecommendWebResearch, true, "SHOULD recommend (coverage < 0.75)")
    testutil.AssertTrue(t, len(resp.WebOpportunities) >= 2, "should have recency + news opportunities")
    testutil.AssertContains(t, resp.WebOpportunities, "Recent", "should mention recency gap")
}
```

# ### Test 3: Self-RAG Bypass - Math Query (No Retrieval)

``` go
func TestAskInteractive_SelfRAGBypass_MathQuery(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServer(t)
    req := &pb.QueryRequest{
        Query:                  "what is 15 * 3?",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, resp.Stage, int32(1), "should be stage 1")
    // Verify NO retrieval happened (check mock retriever was not called)
    testutil.AssertEqual(t, len(resp.Results), 0, "no docs for math query")
    testutil.AssertNotEqual(t, resp.PreviewAnswer, "", "preview answer should exist")
    testutil.AssertEqual(t, resp.RecommendWebResearch, false, "no web needed for math")
}
```

# ### Test 4: Retrieval Failed (Graceful Fallback)

``` go
func TestAskInteractive_RetrievalFailed(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServerWithFailingRetriever(t)
    req := &pb.QueryRequest{
        Query:                  "test query",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err, "should gracefully handle retrieval failure")
    testutil.AssertEqual(t, resp.Coverage, float32(0.0), "coverage should be 0.0")
    testutil.AssertEqual(t, resp.RecommendWebResearch, false, "no opportunities without docs")
    testutil.AssertContains(t, resp.PreviewAnswer, "No local documents", "should mention no docs")
}
```

# ### Test 5: Session Caching (Redis Validation)

``` go
func TestAskInteractive_SessionCached(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServer(t)
    req := &pb.QueryRequest{
        Query:                  "test query",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)
    testutil.AssertNoError(t, err)

    // Assert Redis session exists
    sessionID := extractSessionID(resp)
    sessionKey := interactiveSessionKeyPrefix + sessionID

    // Verify key exists
    exists, err := testRedisClient.Exists(context.Background(), sessionKey).Result()
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, exists, int64(1), "session should exist in Redis")

    // Verify TTL is ~5 minutes
    ttl, err := testRedisClient.TTL(context.Background(), sessionKey).Result()
    testutil.AssertNoError(t, err)
    testutil.AssertTrue(t, ttl >= 4*time.Minute && ttl <= 5*time.Minute, "TTL should be ~5 minutes")

    // Verify session contents
    sessionMatcher(t, sessionID, &interactiveSession{
        Query:    "test query",
        Coverage: resp.Coverage,
        // ... more fields
    })
}
```

# ### Test 6: Empty Query (Edge Case)

``` go
func TestAskInteractive_EmptyQuery(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServer(t)
    req := &pb.QueryRequest{
        Query:                  "",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err, "empty query should not error")
    testutil.AssertNotEqual(t, resp.PreviewAnswer, "", "should generate preview even for empty query")
}
```

# ### Test 7: Generate Failed (Error Handling)

``` go
func TestAskInteractive_GenerateFailed(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup
    server := mockServerWithFailingGenerate(t)
    req := &pb.QueryRequest{
        Query:                  "test query",
        InteractiveWebResearch: true,
    }

    // Execute
    resp, err := server.askInteractive(context.Background(), req)

    // Assert
    testutil.AssertError(t, err, "should error when generate fails")
    testutil.AssertNil(t, resp, "response should be nil on error")
}
```

# ## 5.2 ConfirmWebResearch() Tests (Stage 2) - 4 Test Cases

# ### Test 1: Approved - Web Research Executed

``` go
func TestConfirmWebResearch_Approved_WebResearch(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup: Create cached session
    server := mockServer(t)
    session := sessionFixture("what happened in AI research this week?", 0.18)
    sessionID := cacheSession(t, session)

    req := &pb.ConfirmWebResearchRequest{
        SessionId: sessionID,
        Approved:  true,
    }

    // Execute
    resp, err := server.ConfirmWebResearch(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, resp.Stage, int32(2), "should be stage 2")
    testutil.AssertNotEqual(t, resp.OutputText, session.PreviewAnswer, "should be NEW answer (web-augmented)")
    testutil.AssertTrue(t, len(resp.Citations) > 0, "should have citations (web research)")

    // Verify session deleted (one-time use)
    exists, _ := testRedisClient.Exists(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
    testutil.AssertEqual(t, exists, int64(0), "session should be deleted after use")
}
```

# ### Test 2: Declined - Cached Preview Returned

``` go
func TestConfirmWebResearch_Declined_CachedPreview(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup: Create cached session
    server := mockServer(t)
    session := sessionFixture("what happened in AI research this week?", 0.18)
    sessionID := cacheSession(t, session)

    req := &pb.ConfirmWebResearchRequest{
        SessionId: sessionID,
        Approved:  false,
    }

    // Execute
    resp, err := server.ConfirmWebResearch(context.Background(), req)

    // Assert
    testutil.AssertNoError(t, err)
    testutil.AssertEqual(t, resp.Stage, int32(2), "should be stage 2")
    testutil.AssertEqual(t, resp.OutputText, session.PreviewAnswer, "should return CACHED preview")
    testutil.AssertEqual(t, len(resp.Citations), 0, "no citations (no web research)")

    // Verify session deleted
    exists, _ := testRedisClient.Exists(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
    testutil.AssertEqual(t, exists, int64(0), "session should be deleted after use")
}
```

# ### Test 3: Session Expired (Error Handling)

``` go
func TestConfirmWebResearch_SessionExpired(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup: Create session, then fast-forward time past TTL
    server := mockServer(t)
    session := sessionFixture("test query", 0.5)
    sessionID := cacheSession(t, session)

    // Fast-forward time 6 minutes (past 5-min TTL)
    testMiniredis.FastForward(6 * time.Minute)

    req := &pb.ConfirmWebResearchRequest{
        SessionId: sessionID,
        Approved:  true,
    }

    // Execute
    resp, err := server.ConfirmWebResearch(context.Background(), req)

    // Assert
    testutil.AssertError(t, err, "should error when session expired")
    testutil.AssertContains(t, err.Error(), "session expired", "error should mention expiration")
    testutil.AssertNil(t, resp, "response should be nil on error")
}
```

# ### Test 4: One-Time Use (Session Deleted After First Call)

``` go
func TestConfirmWebResearch_OneTimeUse(t *testing.T) {
    t.Parallel()
    cleanRedisForTest(t, "fluxibri:interactive:*")

    // Setup: Create cached session
    server := mockServer(t)
    session := sessionFixture("test query", 0.5)
    sessionID := cacheSession(t, session)

    req := &pb.ConfirmWebResearchRequest{
        SessionId: sessionID,
        Approved:  true,
    }

    // Execute first call (should succeed)
    resp1, err1 := server.ConfirmWebResearch(context.Background(), req)
    testutil.AssertNoError(t, err1)
    testutil.AssertNotNil(t, resp1)

    // Execute second call (should fail - session already deleted)
    resp2, err2 := server.ConfirmWebResearch(context.Background(), req)
    testutil.AssertError(t, err2, "second call should fail (one-time use)")
    testutil.AssertContains(t, err2.Error(), "session expired", "error should mention session missing")
    testutil.AssertNil(t, resp2, "response should be nil on error")
}
```

------------------------------------------------------------------------

# # 6. Mocking Strategy

# ## 6.1 Mock Retriever (for askInteractive tests)

**Purpose**: Return fixed documents, validate retrieval parameters

``` go
type mockRetriever struct {
    pb.UnimplementedRetrieverServer
    docs       []*pb.Document
    callCount  int
    lastTopK   int32
}

func (m *mockRetriever) Retrieve(ctx context.Context, req *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
    m.callCount++
    m.lastTopK = req.TopK

    return &pb.RetrievalResponse{
        Results: m.docs,
    }, nil
}

// Helper to create mock
func mockRetrieverWithDocs(t *testing.T, docs []*pb.Document) *mockRetriever {
    return &mockRetriever{docs: docs}
}
```

**Usage**:

``` go
retriever := mockRetrieverWithDocs(t, poetryDocs())
// ... use retriever in test
testutil.AssertEqual(t, retriever.lastTopK, int32(3), "should request top 3 docs for preview")
```

# ## 6.2 Mock Server (minimal dependencies)

**Purpose**: Create Server with stubbed LatentConn, BackendSelector,
real PreviewBuilder

``` go
func mockServer(t *testing.T) *Server {
    t.Helper()

    // Use global test infrastructure
    server := &Server{
        RDB:            testRedisClient,      // Global shared Redis client
        Registry:       testRegistry,         // Global shared node registry
        previewBuilder: NewPreviewBuilder(zap.NewNop()),  // Real preview builder
        // Stub complex dependencies
        LatentConn:      nil,  // Not needed for interactive tests
        BackendSelector: nil,  // Not needed for interactive tests
    }

    return server
}
```

**Variant with failing retriever**:

``` go
func mockServerWithFailingRetriever(t *testing.T) *Server {
    server := mockServer(t)
    // ... configure retriever to return error
    return server
}
```

**Variant with failing generate**:

``` go
func mockServerWithFailingGenerate(t *testing.T) *Server {
    server := mockServer(t)
    // ... configure generate to return error
    return server
}
```

# ## 6.3 Session Fixtures

**Purpose**: Create realistic interactive sessions for testing

``` go
func sessionFixture(query string, coverage float32) *interactiveSession {
    return &interactiveSession{
        Query:         query,
        LocalDocs:     poetryDocs(),
        PreviewAnswer: "Test preview answer for: " + query,
        Coverage:      coverage,
        Opportunities: []string{"Test opportunity 1", "Test opportunity 2"},
        Recommend:     coverage < 0.75,
        Explanation:   "Test coverage explanation",
        CachedAt:      time.Now().Unix(),
        TopK:          3,
        MaxTokens:     200,
        Mode:          "micro",
    }
}
```

**Helper to cache session in Redis**:

``` go
func cacheSession(t *testing.T, session *interactiveSession) string {
    t.Helper()

    sessionID := fmt.Sprintf("test-%d", time.Now().UnixNano())
    sessionKey := interactiveSessionKeyPrefix + sessionID

    payload, err := json.Marshal(session)
    testutil.AssertNoError(t, err, "marshal session")

    err = testRedisClient.Set(context.Background(), sessionKey, payload, interactiveSessionTTL).Err()
    testutil.AssertNoError(t, err, "cache session")

    return sessionID
}
```

# ## 6.4 Session Matcher (validate Redis contents)

**Purpose**: Verify session cached correctly in Redis

``` go
func sessionMatcher(t *testing.T, sessionID string, expected *interactiveSession) {
    t.Helper()

    sessionKey := interactiveSessionKeyPrefix + sessionID

    // Retrieve session from Redis
    payload, err := testRedisClient.Get(context.Background(), sessionKey).Result()
    testutil.AssertNoError(t, err, "session should exist in Redis")

    // Unmarshal session
    var actual interactiveSession
    err = json.Unmarshal([]byte(payload), &actual)
    testutil.AssertNoError(t, err, "session should unmarshal correctly")

    // Compare fields
    testutil.AssertEqual(t, actual.Query, expected.Query, "query should match")
    testutil.AssertEqual(t, actual.Coverage, expected.Coverage, "coverage should match")
    testutil.AssertEqual(t, actual.Recommend, expected.Recommend, "recommendation should match")
    // ... compare more fields
}
```

------------------------------------------------------------------------

# # 7. Implementation Checklist

# ## 7.1 Prerequisites

-   [x] Phase 1.1 complete (preview.go, preview_test.go) ✅
-   [x] Phase 1.2 complete (proto extension) ✅
-   [x] Phase 1.3 complete (server_interactive.go) ✅
-   [x] Test plan documented (this file) ✅

# ## 7.2 Implementation Steps

**Step 1: Create test file** (30 min) - \[ \] Create
`pkg/orchestrator/server_interactive_test.go` - \[ \] Add package
declaration, imports - \[ \] Add comment header (SPDX license, file
purpose)

**Step 2: Implement test helpers** (60 min) - \[ \] Implement
`mockRetriever()` (validate top_k, return docs) - \[ \] Implement
`mockServer()` (minimal dependencies) - \[ \] Implement
`sessionFixture()` (create test sessions) - \[ \] Implement
`cacheSession()` (helper to populate Redis) - \[ \] Implement
`sessionMatcher()` (validate Redis contents) - \[ \] Implement
`extractSessionID()` (parse session_id from response)

**Step 3: Implement askInteractive() tests** (120 min) - \[ \] Test 1:
`TestAskInteractive_NormalFlow_HighCoverage` - \[ \] Test 2:
`TestAskInteractive_NormalFlow_LowCoverage` - \[ \] Test 3:
`TestAskInteractive_SelfRAGBypass_MathQuery` - \[ \] Test 4:
`TestAskInteractive_RetrievalFailed` - \[ \] Test 5:
`TestAskInteractive_SessionCached` - \[ \] Test 6:
`TestAskInteractive_EmptyQuery` - \[ \] Test 7:
`TestAskInteractive_GenerateFailed`

**Step 4: Implement ConfirmWebResearch() tests** (90 min) - \[ \] Test
1: `TestConfirmWebResearch_Approved_WebResearch` - \[ \] Test 2:
`TestConfirmWebResearch_Declined_CachedPreview` - \[ \] Test 3:
`TestConfirmWebResearch_SessionExpired` - \[ \] Test 4:
`TestConfirmWebResearch_OneTimeUse`

**Step 5: Run tests and validate** (30 min) - \[ \] Run
`go test ./pkg/orchestrator/... -v -run TestAskInteractive` - \[ \] Run
`go test ./pkg/orchestrator/... -v -run TestConfirmWebResearch` - \[ \]
Run `go test ./pkg/orchestrator/... -race` (check for race conditions) -
\[ \] Run `go test ./pkg/orchestrator/... -cover` (verify 80%+ coverage)

**Step 6: Refine and document** (30 min) - \[ \] Add missing edge case
tests (if coverage \< 80%) - \[ \] Add comments to complex test logic -
\[ \] Update `PHASE1.3.1_TEST_PLAN.md` with results - \[ \] Create
`PHASE1.3.1_SUMMARY.md` (metrics, coverage, next steps)

# ## 7.3 Success Criteria

**Coverage Targets**: - \[ \] `server_interactive.go`: **80%+ coverage**
(370 lines, \~296+ lines covered) - \[ \] `askInteractive()`: **90%+
coverage** (180 lines, \~162+ lines covered) - \[ \]
`ConfirmWebResearch()`: **90%+ coverage** (90 lines, \~81+ lines
covered)

**Test Quality Metrics**: - \[ \] All 11 test cases implemented (7
askInteractive + 4 ConfirmWebResearch) - \[ \] All tests use
`t.Parallel()` (TS-003 requirement) - \[ \] All tests use
`cleanRedisForTest()` (isolation) - \[ \] All tests use `testutil`
helpers (DRY) - \[ \] All tests pass:
`go test ./pkg/orchestrator/... -v` ✅ - \[ \] No race conditions:
`go test ./pkg/orchestrator/... -race` ✅

**UX Consistency Validation**: - \[ \] High coverage scenarios don't
recommend web research ✅ - \[ \] Low coverage scenarios recommend web
research ✅ - \[ \] Math queries bypass retrieval (Self-RAG) ✅ - \[ \]
Sessions cached with 5-min TTL ✅ - \[ \] Sessions deleted after use
(one-time use) ✅ - \[ \] Session expiry handled gracefully ✅ - \[ \]
Stage field correct (stage=1 for preview, stage=2 for final) ✅

**Documentation**: - \[ \] Test plan reviewed (this file) - \[ \] Test
implementation complete (server_interactive_test.go) - \[ \] Summary
document created (PHASE1.3.1_SUMMARY.md) - \[ \] Todo list updated (mark
Phase 1.3.1 complete)

------------------------------------------------------------------------

# # 8. Appendix: Key Patterns from Existing Tests

# ## A. Global Test Infrastructure Pattern (from `server_test.go`)

``` go
// RECOMMENDED PATTERN: Shared global infrastructure
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
    testRegistry    *noderegistry.NodeRegistry
    testTempDir     string
)

func TestMain(m *testing.M) {
    // Setup
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()
    testRedisClient = redis.NewClient(&redis.Options{Addr: testMiniredis.Addr()})
    // ... more setup

    code := m.Run()

    // Cleanup
    testRedisClient.Close()
    testMiniredis.Close()
    os.Exit(code)
}

func cleanRedisForTest(t *testing.T, keys ...string) {
    // Clean before each test for isolation
}
```

# ## B. Table-Driven Test Pattern (from `preview_test.go`)

``` go
func TestPreviewBuilder_BuildLocalPreview(t *testing.T) {
    tests := []struct {
        name                   string
        query                  string
        docs                   []*pb.Document
        coverage               float32
        expectedAnswer         string
        expectRecommend        bool
        // ... more fields
    }{
        {"Scenario1", "query1", docs1, 0.72, "answer1", false},
        {"Scenario2", "query2", docs2, 0.18, "answer2", true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()
            // ... test logic
        })
    }
}
```

# ## C. Test Helper Pattern (from `preview_test.go`)

``` go
func mockGenerateAnswer(t *testing.T, expectedAnswer string) func(context.Context, string, int, string) (string, error) {
    return func(ctx context.Context, prompt string, maxTokens int, tier string) (string, error) {
        t.Helper()
        testutil.AssertEqual(t, maxTokens, 200, "preview should use 200 tokens max")
        return expectedAnswer, nil
    }
}
```

# ## D. Fixture Pattern (from `preview_test.go`)

``` go
func poetryDocs() []*pb.Document {
    return []*pb.Document{
        {DocId: "poetry_basics.pdf", Content: "A poem is a piece of writing..."},
        {DocId: "metaphors_guide.txt", Content: "Poetry employs metaphors..."},
    }
}
```

------------------------------------------------------------------------

# # Next Steps

1.  **Review this plan** - Ensure all test scenarios match UX
    requirements
2.  **Implement tests** - Follow checklist in Section 7.2 (4-5 hours)
3.  **Validate coverage** - Ensure 80%+ coverage achieved
4.  **Create summary** - Document metrics, lessons learned
5.  **Proceed to Phase 2.1** - CLI interactive prompts (after tests
    pass)

**Estimated Time**: 4-5 hours (including refactoring and documentation)

**Dependencies**: - ✅ Global test infrastructure (server_test.go) -
EXISTS - ✅ Preview Builder fixtures (preview_test.go) - REUSE - ✅ Test
helpers (testutil package) - REUSE - ✅ Redis session implementation
(server_interactive.go) - COMPLETE

**Risks**: - ⚠️ **Mock Server complexity**: May need to stub more
dependencies (LatentConn, BackendSelector) - ⚠️ **Integration test
scope**: May defer full E2E tests to Phase 1.3.3 - ⚠️ **Coverage
target**: May need additional edge case tests to reach 80%+

**Mitigation**: - Focus on unit testing askInteractive() and
ConfirmWebResearch() directly (minimal dependencies) - Use global
testRedisClient for session storage (proven pattern) - Reuse existing
fixtures and helpers (DRY principle) - Iterate on tests until 80%+
coverage achieved
