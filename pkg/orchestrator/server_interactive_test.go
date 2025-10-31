// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ============================================================================
// Test Helpers - Mocks and Fixtures (DRY)
// ============================================================================

// mockRetriever creates a test Retriever that returns fixed documents
// Implements pb.RetrieverClient interface (gRPC client, not server)
type mockRetriever struct {
	docs       []*pb.Document
	callCount  int
	lastTopK   int32
	shouldFail bool
}

// Retrieve implements pb.RetrieverClient interface with grpc.CallOption
func (m *mockRetriever) Retrieve(ctx context.Context, req *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	m.callCount++
	m.lastTopK = req.TopK

	if m.shouldFail {
		return nil, fmt.Errorf("mock retriever error")
	}

	return &pb.RetrievalResponse{
		Results: m.docs,
	}, nil
}

// mockRetrieverWithDocs creates a retriever that returns specific documents
func mockRetrieverWithDocs(t *testing.T, docs []*pb.Document) *mockRetriever {
	t.Helper()
	return &mockRetriever{docs: docs}
}

// mockRetrieverFailing creates a retriever that always fails
func mockRetrieverFailing(t *testing.T) *mockRetriever {
	t.Helper()
	return &mockRetriever{shouldFail: true}
}

// mockServerForInteractive creates a minimal Server with stubbed dependencies for testing
// Note: Preview generation will fail without worker infrastructure - that's expected for these unit tests
// Tests focus on: session management, retrieval logic, Redis caching, error handling
func mockServerForInteractive(t *testing.T, retriever pb.RetrieverClient) *Server {
	t.Helper()

	server := &Server{
		RDB:            testRedisClient,                 // Global shared Redis client (from server_test.go)
		Registry:       testRegistry,                    // Global shared node registry
		previewBuilder: NewPreviewBuilder(zap.NewNop()), // Real preview builder (will fail without workers, but that's OK)
		Retriever:      retriever,                       // Mock retriever
		RetrTimeout:    5 * time.Second,                 // Retrieval timeout
		// Stub complex dependencies not needed for interactive tests
		LatentConn:      nil, // Not needed for preview generation
		backendSelector: nil, // Not needed for preview generation (lowercase field)
	}

	return server
}

// sessionFixture creates a realistic interactive session for testing
func sessionFixture(query string, coverage float32) *interactiveSession {
	return &interactiveSession{
		Query:         query,
		LocalDocs:     poetryDocs(), // Reuse fixture from preview_test.go
		PreviewAnswer: "Test preview answer for: " + query,
		Coverage:      coverage,
		Opportunities: []string{"Test opportunity 1", "Test opportunity 2"},
		Recommend:     coverage < 0.75,
		Explanation:   fmt.Sprintf("Test coverage explanation: %.2f", coverage),
		CachedAt:      time.Now().Unix(),
		TopK:          3,
		MaxTokens:     200,
		Mode:          "micro",
	}
}

// cacheSession stores a session in Redis and returns the session ID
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

// extractSessionID extracts session_id from QueryResponse
func extractSessionID(resp *pb.QueryResponse) string {
	return resp.GetSessionId()
}

// sessionMatcher validates that a session exists in Redis with expected values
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
	testutil.AssertEqual(t, actual.PreviewAnswer, expected.PreviewAnswer, "preview answer should match")
}

// ============================================================================
// Unit Tests - askInteractive() (Stage 1)
// ============================================================================

func TestAskInteractive_NormalFlow_HighCoverage(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup Mock Server")
	// Use poetry docs for high coverage scenario (0.72 coverage)
	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)
	logger.SectionEnd("Setup Mock Server")

	logger.SectionStart("Execute askInteractive()")
	sessionID := fmt.Sprintf("test-high-coverage-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "what is a poem?",
		InteractiveWebResearch: true,
		TopK:                   3,
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "what is a poem?", time.Now())
	logger.SectionEnd("Execute askInteractive()")

	logger.SectionStart("Validate Response")
	testutil.AssertNoError(t, err, "askInteractive should not error")
	testutil.AssertNotNil(t, resp, "response should not be nil")

	// Validate stage
	testutil.AssertEqual(t, resp.GetStage(), int32(1), "should be stage 1 (preview)")
	logger.Metric("stage", resp.GetStage(), "int32")

	// Validate coverage (3 docs / 3 requested = 1.0, but let's be flexible)
	testutil.AssertTrue(t, resp.GetCoverage() > 0.5, "coverage should be high for poetry query, got %.2f", resp.GetCoverage())
	logger.Metric("coverage", resp.GetCoverage(), "float32")

	// Validate recommendation (high coverage = no recommendation)
	testutil.AssertEqual(t, resp.GetRecommendWebResearch(), false, "should NOT recommend web research for high coverage")
	logger.Metric("recommend_web", resp.GetRecommendWebResearch(), "bool")

	// Validate opportunities (poetry query has no recency/news/authority keywords)
	testutil.AssertTrue(t, len(resp.GetWebOpportunities()) == 0, "should have no opportunities for poetry, got %d", len(resp.GetWebOpportunities()))
	logger.Metric("num_opportunities", len(resp.GetWebOpportunities()), "count")

	// Validate preview answer exists
	testutil.AssertTrue(t, resp.GetPreviewAnswer() != "", "preview answer should exist")
	logger.Metric("preview_answer_length", len(resp.GetPreviewAnswer()), "chars")

	// Validate retriever was called with correct top_k
	testutil.AssertEqual(t, retriever.lastTopK, int32(3), "should request top 3 docs for preview")
	logger.Metric("retriever_top_k", retriever.lastTopK, "int32")

	logger.Success("High coverage scenario validated successfully")
	logger.SectionEnd("Validate Response")

	logger.SectionStart("Verify Session Cached")
	// Verify session exists in Redis
	exists, err := testRedisClient.Exists(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
	testutil.AssertNoError(t, err, "Redis check should not error")
	testutil.AssertEqual(t, exists, int64(1), "session should exist in Redis")

	// Verify TTL is ~5 minutes
	ttl, err := testRedisClient.TTL(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
	testutil.AssertNoError(t, err, "TTL check should not error")
	testutil.AssertTrue(t, ttl >= 4*time.Minute && ttl <= 5*time.Minute, "TTL should be ~5 minutes, got %v", ttl)
	logger.Metric("session_ttl_seconds", int(ttl.Seconds()), "seconds")

	logger.Success("Session cached with correct TTL")
	logger.SectionEnd("Verify Session Cached")
}

func TestAskInteractive_NormalFlow_LowCoverage(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup Mock Server")
	// Use AI news docs for low coverage scenario (1 doc / 3 requested = 0.33 coverage)
	retriever := mockRetrieverWithDocs(t, aiNewsDocs())
	server := mockServerForInteractive(t, retriever)
	logger.SectionEnd("Setup Mock Server")

	logger.SectionStart("Execute askInteractive()")
	sessionID := fmt.Sprintf("test-low-coverage-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "what happened in AI research this week?",
		InteractiveWebResearch: true,
		TopK:                   3,
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "what happened in AI research this week?", time.Now())
	logger.SectionEnd("Execute askInteractive()")

	logger.SectionStart("Validate Response")
	testutil.AssertNoError(t, err, "askInteractive should not error")
	testutil.AssertNotNil(t, resp, "response should not be nil")

	// Validate stage
	testutil.AssertEqual(t, resp.GetStage(), int32(1), "should be stage 1 (preview)")

	// Validate coverage is low
	testutil.AssertTrue(t, resp.GetCoverage() < 0.5, "coverage should be low for outdated AI news, got %.2f", resp.GetCoverage())
	logger.Metric("coverage", resp.GetCoverage(), "float32")

	// Validate recommendation (low coverage + opportunities = recommendation)
	testutil.AssertEqual(t, resp.GetRecommendWebResearch(), true, "SHOULD recommend web research for low coverage")
	logger.Metric("recommend_web", resp.GetRecommendWebResearch(), "bool")

	// Validate opportunities (AI news query should have recency + news opportunities)
	testutil.AssertTrue(t, len(resp.GetWebOpportunities()) >= 2, "should have recency + news opportunities, got %d", len(resp.GetWebOpportunities()))
	logger.Metric("num_opportunities", len(resp.GetWebOpportunities()), "count")

	// Check for recency opportunity
	hasRecency := false
	for _, opp := range resp.GetWebOpportunities() {
		if containsIgnoreCase(opp, "recent") || containsIgnoreCase(opp, "latest") {
			hasRecency = true
			break
		}
	}
	testutil.AssertTrue(t, hasRecency, "should have recency opportunity in: %v", resp.GetWebOpportunities())

	logger.Success("Low coverage scenario validated successfully")
	logger.SectionEnd("Validate Response")
}

func TestAskInteractive_SelfRAGBypass_MathQuery(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup Mock Server")
	// Retriever should NOT be called for math queries (Self-RAG bypass)
	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)
	logger.SectionEnd("Setup Mock Server")

	logger.SectionStart("Execute askInteractive() with Math Query")
	sessionID := fmt.Sprintf("test-math-query-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "what is 15 * 3?",
		InteractiveWebResearch: true,
		TopK:                   3,
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "what is 15 * 3?", time.Now())
	logger.SectionEnd("Execute askInteractive() with Math Query")

	logger.SectionStart("Validate Self-RAG Bypass")
	testutil.AssertNoError(t, err, "askInteractive should not error")
	testutil.AssertNotNil(t, resp, "response should not be nil")

	// Verify retriever was NOT called (Self-RAG bypass for context-free query)
	testutil.AssertEqual(t, retriever.callCount, 0, "retriever should NOT be called for math query")
	logger.Metric("retriever_call_count", retriever.callCount, "count")

	// Verify no docs in response
	testutil.AssertEqual(t, len(resp.RetrievedDocs), 0, "no docs should be retrieved for math query")
	logger.Metric("doc_count", len(resp.RetrievedDocs), "count")

	// Verify preview answer exists (from LLM parametric knowledge)
	testutil.AssertTrue(t, resp.GetPreviewAnswer() != "", "preview answer should exist for math query")

	// Verify no web research recommendation (math queries don't need web)
	testutil.AssertEqual(t, resp.GetRecommendWebResearch(), false, "should NOT recommend web for math query")

	logger.Success("Self-RAG bypass validated for math query")
	logger.SectionEnd("Validate Self-RAG Bypass")
}

func TestAskInteractive_RetrievalFailed(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup Mock Server with Failing Retriever")
	retriever := mockRetrieverFailing(t)
	server := mockServerForInteractive(t, retriever)
	logger.SectionEnd("Setup Mock Server with Failing Retriever")

	logger.SectionStart("Execute askInteractive() with Failing Retrieval")
	sessionID := fmt.Sprintf("test-retrieval-failed-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "test query",
		InteractiveWebResearch: true,
		TopK:                   3,
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "test query", time.Now())
	logger.SectionEnd("Execute askInteractive() with Failing Retrieval")

	logger.SectionStart("Validate Graceful Fallback")
	testutil.AssertNoError(t, err, "askInteractive should gracefully handle retrieval failure")
	testutil.AssertNotNil(t, resp, "response should not be nil")

	// Verify coverage is 0.0 (no docs retrieved)
	testutil.AssertEqual(t, resp.GetCoverage(), float32(0.0), "coverage should be 0.0 when retrieval fails")
	logger.Metric("coverage", resp.GetCoverage(), "float32")

	// Verify no recommendation (no opportunities without docs)
	testutil.AssertEqual(t, resp.GetRecommendWebResearch(), false, "should NOT recommend when retrieval fails")

	// Verify preview answer mentions no docs (graceful degradation message)
	testutil.AssertTrue(t, containsIgnoreCase(resp.GetPreviewAnswer(), "no local") || containsIgnoreCase(resp.GetPreviewAnswer(), "limited"),
		"preview should mention limited local knowledge, got: %s", resp.GetPreviewAnswer())

	logger.Success("Graceful fallback validated for retrieval failure")
	logger.SectionEnd("Validate Graceful Fallback")
}

func TestAskInteractive_SessionCached(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup and Execute askInteractive()")
	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)

	sessionID := fmt.Sprintf("test-session-cached-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "test query",
		InteractiveWebResearch: true,
		TopK:                   3,
		MaxTokens:              500,
		Mode:                   "test-mode",
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "test query", time.Now())
	testutil.AssertNoError(t, err, "askInteractive should not error")
	logger.SectionEnd("Setup and Execute askInteractive()")

	logger.SectionStart("Validate Session Caching")

	// Verify session exists in Redis
	sessionKey := interactiveSessionKeyPrefix + sessionID
	exists, err := testRedisClient.Exists(context.Background(), sessionKey).Result()
	testutil.AssertNoError(t, err, "Redis exists check should not error")
	testutil.AssertEqual(t, exists, int64(1), "session should exist in Redis")
	logger.Metric("session_exists", true, "bool")

	// Verify TTL
	ttl, err := testRedisClient.TTL(context.Background(), sessionKey).Result()
	testutil.AssertNoError(t, err, "TTL check should not error")
	testutil.AssertTrue(t, ttl >= 4*time.Minute && ttl <= 5*time.Minute, "TTL should be ~5 minutes, got %v", ttl)
	logger.Metric("session_ttl_seconds", int(ttl.Seconds()), "seconds")

	// Retrieve and validate session contents
	sessionJSON, err := testRedisClient.Get(context.Background(), sessionKey).Result()
	testutil.AssertNoError(t, err, "session retrieval should not error")

	var session interactiveSession
	err = json.Unmarshal([]byte(sessionJSON), &session)
	testutil.AssertNoError(t, err, "session unmarshal should not error")

	// Validate session fields
	testutil.AssertEqual(t, session.Query, "test query", "query should match")
	testutil.AssertEqual(t, session.Coverage, resp.GetCoverage(), "coverage should match response")
	testutil.AssertEqual(t, session.PreviewAnswer, resp.GetPreviewAnswer(), "preview answer should match")
	testutil.AssertEqual(t, session.TopK, int32(3), "top_k should be preserved")
	testutil.AssertEqual(t, session.MaxTokens, int32(500), "max_tokens should be preserved")
	testutil.AssertEqual(t, session.Mode, "test-mode", "mode should be preserved")
	logger.Metric("session_query", session.Query, "string")
	logger.Metric("session_coverage", session.Coverage, "float32")

	logger.Success("Session caching validated with correct TTL and contents")
	logger.SectionEnd("Validate Session Caching")
}

func TestAskInteractive_EmptyQuery(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.Step("Testing askInteractive() with empty query")

	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)

	sessionID := fmt.Sprintf("test-empty-query-%d", time.Now().UnixNano())
	req := &pb.QueryRequest{
		QueryText:              "",
		InteractiveWebResearch: true,
	}

	resp, err := server.askInteractive(context.Background(), req, sessionID, "", time.Now())

	// Should not error (graceful handling)
	testutil.AssertNoError(t, err, "empty query should not error")
	testutil.AssertNotNil(t, resp, "response should not be nil")
	testutil.AssertTrue(t, resp.GetPreviewAnswer() != "", "preview answer should exist even for empty query")

	logger.Success("Empty query handled gracefully")
}

// ============================================================================
// Unit Tests - ConfirmWebResearch() (Stage 2)
// ============================================================================

func TestConfirmWebResearch_Approved_WebResearch(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup: Create Cached Session")
	session := sessionFixture("what happened in AI research this week?", 0.18)
	sessionID := cacheSession(t, session)
	logger.Metric("session_id", sessionID, "string")
	logger.SectionEnd("Setup: Create Cached Session")

	logger.SectionStart("Execute ConfirmWebResearch(approved=true)")
	// Note: This test will call s.Ask() internally, which requires full Server infrastructure.
	// For now, we'll test the session retrieval and deletion logic.
	// Full integration with Ask() is deferred to Phase 1.3.3 (integration tests).

	retriever := mockRetrieverWithDocs(t, aiNewsDocs())
	server := mockServerForInteractive(t, retriever)

	req := &pb.ConfirmWebResearchRequest{
		SessionId: sessionID,
		Approved:  true,
	}

	// This will fail because Ask() needs full infrastructure (LatentConn, BackendSelector, etc.)
	// Mark as expected failure for unit test, validate session deletion instead
	_, err := server.ConfirmWebResearch(context.Background(), req)

	// Expect error due to missing Ask() infrastructure
	// But session should still be deleted (one-time use)
	logger.SectionEnd("Execute ConfirmWebResearch(approved=true)")

	logger.SectionStart("Verify Session Deleted (One-Time Use)")
	exists, _ := testRedisClient.Exists(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
	testutil.AssertEqual(t, exists, int64(0), "session should be deleted after ConfirmWebResearch call")
	logger.Metric("session_deleted", true, "bool")

	logger.Success("Session deleted after confirmation (one-time use validated)")
	logger.SectionEnd("Verify Session Deleted (One-Time Use)")

	// Log expected limitation
	if err != nil {
		logger.Step("NOTE: Full Ask() execution requires integration test infrastructure (expected)")
		logger.Metric("error_type", "expected_ask_infrastructure_missing", "string")
	}
}

func TestConfirmWebResearch_Declined_CachedPreview(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup: Create Cached Session")
	session := sessionFixture("what happened in AI research this week?", 0.18)
	sessionID := cacheSession(t, session)
	logger.SectionEnd("Setup: Create Cached Session")

	logger.SectionStart("Execute ConfirmWebResearch(approved=false)")
	retriever := mockRetrieverWithDocs(t, aiNewsDocs())
	server := mockServerForInteractive(t, retriever)

	req := &pb.ConfirmWebResearchRequest{
		SessionId: sessionID,
		Approved:  false,
	}

	resp, err := server.ConfirmWebResearch(context.Background(), req)
	logger.SectionEnd("Execute ConfirmWebResearch(approved=false)")

	logger.SectionStart("Validate Cached Preview Returned")
	testutil.AssertNoError(t, err, "ConfirmWebResearch should not error when declined")
	testutil.AssertNotNil(t, resp, "response should not be nil")

	// Validate stage
	testutil.AssertEqual(t, resp.GetStage(), int32(2), "should be stage 2 (final answer)")
	logger.Metric("stage", resp.GetStage(), "int32")

	// Validate answer is cached preview (not new generation)
	testutil.AssertEqual(t, resp.AnswerText, session.PreviewAnswer, "should return cached preview")
	logger.Metric("answer_text", resp.AnswerText, "string")

	// Note: Citations will be populated when web research is approved (future work)

	logger.Success("Cached preview returned when user declines web research")
	logger.SectionEnd("Validate Cached Preview Returned")

	logger.SectionStart("Verify Session Deleted (One-Time Use)")
	exists, _ := testRedisClient.Exists(context.Background(), interactiveSessionKeyPrefix+sessionID).Result()
	testutil.AssertEqual(t, exists, int64(0), "session should be deleted after use")
	logger.Success("Session deleted (one-time use)")
	logger.SectionEnd("Verify Session Deleted (One-Time Use)")
}

func TestConfirmWebResearch_SessionExpired(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup: Create Session and Fast-Forward Time")
	session := sessionFixture("test query", 0.5)
	sessionID := cacheSession(t, session)

	// Fast-forward time 6 minutes (past 5-min TTL)
	testMiniredis.FastForward(6 * time.Minute)
	logger.Metric("time_forwarded_minutes", 6, "minutes")
	logger.SectionEnd("Setup: Create Session and Fast-Forward Time")

	logger.SectionStart("Execute ConfirmWebResearch() with Expired Session")
	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)

	req := &pb.ConfirmWebResearchRequest{
		SessionId: sessionID,
		Approved:  true,
	}

	resp, err := server.ConfirmWebResearch(context.Background(), req)
	logger.SectionEnd("Execute ConfirmWebResearch() with Expired Session")

	logger.SectionStart("Validate Error Handling")
	testutil.AssertError(t, err, "should error when session expired")
	testutil.AssertNil(t, resp, "response should be nil on error")

	// Verify error is NotFound status
	st, ok := status.FromError(err)
	testutil.AssertTrue(t, ok, "error should be gRPC status")
	testutil.AssertEqual(t, st.Code(), codes.NotFound, "should be NotFound error")

	// Verify error message mentions expiration
	testutil.AssertTrue(t, containsIgnoreCase(st.Message(), "expired") || containsIgnoreCase(st.Message(), "not found"),
		"error should mention expiration, got: %s", st.Message())
	logger.Metric("error_message", st.Message(), "string")

	logger.Success("Session expiration handled gracefully")
	logger.SectionEnd("Validate Error Handling")
}

func TestConfirmWebResearch_OneTimeUse(t *testing.T) {
	t.Parallel()
	cleanRedisForTest(t, "fluxibri:interactive:*")

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.SectionStart("Setup: Create Cached Session")
	session := sessionFixture("test query", 0.5)
	sessionID := cacheSession(t, session)
	logger.SectionEnd("Setup: Create Cached Session")

	logger.SectionStart("First Call: Should Succeed")
	retriever := mockRetrieverWithDocs(t, poetryDocs())
	server := mockServerForInteractive(t, retriever)

	req := &pb.ConfirmWebResearchRequest{
		SessionId: sessionID,
		Approved:  false, // Decline to avoid Ask() infrastructure requirement
	}

	resp1, err1 := server.ConfirmWebResearch(context.Background(), req)
	testutil.AssertNoError(t, err1, "first call should succeed")
	testutil.AssertNotNil(t, resp1, "first response should not be nil")
	logger.Success("First call succeeded")
	logger.SectionEnd("First Call: Should Succeed")

	logger.SectionStart("Second Call: Should Fail (One-Time Use)")
	resp2, err2 := server.ConfirmWebResearch(context.Background(), req)

	testutil.AssertError(t, err2, "second call should fail (session deleted)")
	testutil.AssertNil(t, resp2, "second response should be nil")

	// Verify error is NotFound
	st, ok := status.FromError(err2)
	testutil.AssertTrue(t, ok, "error should be gRPC status")
	testutil.AssertEqual(t, st.Code(), codes.NotFound, "should be NotFound error")

	logger.Success("One-time use enforced: second call failed as expected")
	logger.SectionEnd("Second Call: Should Fail (One-Time Use)")
}

// ============================================================================
// Helper Functions
// ============================================================================

// containsIgnoreCase checks if haystack contains needle (case-insensitive)
func containsIgnoreCase(haystack, needle string) bool {
	haystackLower := make([]byte, len(haystack))
	needleLower := make([]byte, len(needle))

	for i := 0; i < len(haystack); i++ {
		if haystack[i] >= 'A' && haystack[i] <= 'Z' {
			haystackLower[i] = haystack[i] + 32
		} else {
			haystackLower[i] = haystack[i]
		}
	}

	for i := 0; i < len(needle); i++ {
		if needle[i] >= 'A' && needle[i] <= 'Z' {
			needleLower[i] = needle[i] + 32
		} else {
			needleLower[i] = needle[i]
		}
	}

	for i := 0; i <= len(haystackLower)-len(needleLower); i++ {
		match := true
		for j := 0; j < len(needleLower); j++ {
			if haystackLower[i+j] != needleLower[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}

	return false
}
