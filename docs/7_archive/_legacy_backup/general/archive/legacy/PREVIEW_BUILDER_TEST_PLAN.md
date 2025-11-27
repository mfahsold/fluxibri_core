# # Preview Builder Test Plan

# ## Executive Summary

**Goal**: Create comprehensive real-world tests for `PreviewBuilder`
using TDD methodology, following project's DRY/KISS principles and
consolidating existing patterns.

**Testing Philosophy** (from codebase research): 1. **Table-driven
tests** - All tests use `tests := []struct{...}` pattern (82 examples in
query_classifier_test.go) 2. **testutil helpers** - Use AssertEqual,
AssertNotNil, AssertNoError (standardized) 3. **testhelpers/testutil
logging** - Use NewLogger(t), Step(), SectionStart/End(), Metric() for
debug output 4. **Shared test infrastructure** - TestMain() sets up
miniredis, Redis client, node registry 5. **t.Parallel()** - Enable
parallel execution (TS-003 requirement - 80%+ coverage) 6.
**cleanRedisForTest()** - Isolate test state with Redis key cleanup

# ## Existing Test Patterns (Research)

**Pattern 1: Table-Driven Unit Tests** (`query_classifier_test.go`):

``` go
func TestQueryTypeClassification(t *testing.T) {
    tests := []struct {
        name     string
        query    string
        expected QueryType
        reason   string
    }{
        {"Basic_Addition", "What is 2+2?", QueryTypeMath, "numeric pattern"},
        // ... 82 test cases
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := ClassifyQuery(tt.query)
            if result != tt.expected {
                t.Errorf("got %v, want %v (reason: %s)", result, tt.expected, tt.reason)
            }
        })
    }
}
```

**Pattern 2: testutil Logging** (`prompt_tuner_test.go`):

``` go
func TestPromptTunerSelectExploresVariants(t *testing.T) {
    logger := testutil.NewLogger(t)
    perf := testutil.NewPerformanceTracker(t)
    defer func() { logger.Summary(); perf.Report() }()

    logger.SectionStart("Setup Prompt Tuner")
    // ... test code
    logger.Metric("first_docs", 2, "count")
    logger.Success("Prompt tuner correctly explores all variants")
    logger.SectionEnd("Setup Prompt Tuner")
}
```

**Pattern 3: Shared Infrastructure** (`server_test.go`):

``` go
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
)

func TestMain(m *testing.M) {
    // Setup once for all tests
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()
    // ... run tests ...
    testMiniredis.Close()
}

func cleanRedisForTest(t *testing.T, keys ...string) {
    // Supports glob patterns: "prompt:*"
}
```

# ## Preview Builder Test Coverage Plan

**Unit Tests** (preview_test.go): 1. **TestPreviewBuilder_New** -
Constructor validation 2. **TestPreviewBuilder_BuildLocalPreview** -
Core integration test (table-driven) 3.
**TestPreviewBuilder_AnalyzeOpportunities** - Gap detection (5 types ×
multiple scenarios) 4. **TestPreviewBuilder_CoverageExplanation** -
Human-readable labels 5. **TestPreviewBuilder_RecommendationLogic** -
Coverage threshold + opportunities 6.
**TestPreviewBuilder_PromptGeneration** - Prompt structure validation

**Real-World Scenarios** (from planning docs):

``` go
// Scenario 1: High coverage, poetry query (no web needed)
{
    name:     "Poetry_HighCoverage",
    query:    "what is a poem?",
    docs:     poetryDocs(3), // 3 documents with poetry content
    coverage: 0.72,
    expectPreview: "A poem is a creative...",
    expectOpportunities: []string{"Modern poetry examples (2020-2025)"},
    expectRecommend: true, // coverage < 0.75 threshold
},

// Scenario 2: Low coverage, AI news (web needed)
{
    name:     "AINews_LowCoverage",
    query:    "what happened in AI research this week?",
    docs:     aiNewsDocs(1), // 1 outdated doc from 2023
    coverage: 0.18,
    expectPreview: "Our local docs have limited...",
    expectOpportunities: []string{"Recent information (2024-2025)", "Latest news"},
    expectRecommend: true,
},

// Scenario 3: No documents (fallback)
{
    name:     "NoDocuments_Fallback",
    query:    "random nonsense asdfghjkl",
    docs:     nil,
    coverage: 0.0,
    expectPreview: "No local documents found.",
    expectOpportunities: []string{}, // No opportunities without docs
    expectRecommend: false, // len(opportunities) == 0
},

// Scenario 4: Perfect coverage (no web)
{
    name:     "CompanyHistory_PerfectCoverage",
    query:    "company history and milestones",
    docs:     companyHistoryDocs(5),
    coverage: 0.92,
    expectPreview: "Company was founded...",
    expectOpportunities: []string{}, // No gaps
    expectRecommend: false, // coverage >= 0.75
},
```

**Gap Detection Test Matrix**:

``` go
// TestPreviewBuilder_GapDetection_Recency
queries := []struct{
    query         string
    expectRecency bool
}{
    {"what are recent developments", true},  // explicit keyword
    {"latest AI news", true},                 // latest
    {"current trends in 2025", true},         // current + year
    {"history of computers", false},          // historical
}

// TestPreviewBuilder_GapDetection_Examples
queries := []struct{
    query            string
    expectExamples   bool
}{
    {"give me examples of poems", true},      // explicit
    {"show me case studies", true},           // case study
    {"demonstrate how it works", true},       // demonstrate
    {"what is a poem?", false},               // definition
}

// TestPreviewBuilder_GapDetection_Breadth
coverages := []struct{
    coverage      float32
    expectBreadth bool
}{
    {0.10, true},   // very low
    {0.30, true},   // low
    {0.49, true},   // threshold
    {0.50, false},  // moderate
    {0.80, false},  // high
}

// TestPreviewBuilder_GapDetection_Authority
queries := []struct{
    query             string
    expectAuthority   bool
}{
    {"research on quantum physics", true},    // research
    {"scientific studies", true},             // scientific
    {"peer-reviewed evidence", true},         // peer-reviewed
    {"how to bake a cake", false},            // casual
}

// TestPreviewBuilder_GapDetection_News
queries := []struct{
    query       string
    expectNews  bool
}{
    {"what happened today?", true},           // happened
    {"latest news on AI", true},              // news
    {"breaking announcement", true},          // breaking
    {"explain quantum physics", false},       // academic
}
```

# ## DRY Consolidation Strategy

**1. Shared Test Fixtures** (testdata/):

``` go
// testdata/preview_fixtures.go
package testdata

func PoetryDocs(n int) []*pb.Document {
    // Realistic poetry content
    return []*pb.Document{
        {DocId: "poetry_basics.pdf", Content: "A poem is a piece of writing..."},
        {DocId: "metaphors_guide.txt", Content: "Poetry employs metaphors..."},
        {DocId: "poetic_forms.md", Content: "Poetic forms include sonnets..."},
    }
}

func AINewsDocs(n int) []*pb.Document {
    // Realistic AI content (outdated)
    return []*pb.Document{
        {DocId: "ai_trends_2023.pdf", Content: "Archived AI trends from 2023..."},
    }
}

func CompanyHistoryDocs(n int) []*pb.Document {
    // Comprehensive company docs
}
```

**2. Mock Answer Generator** (shared helper):

``` go
// mockGenerateAnswer validates parameters and returns realistic preview
func mockGenerateAnswer(t *testing.T) func(context.Context, string, int, string) (string, error) {
    return func(ctx context.Context, prompt string, maxTokens int, tier string) (string, error) {
        // Assert micro tier and 200 token limit
        testutil.AssertEqual(t, maxTokens, 200, "preview should use 200 tokens")
        testutil.AssertEqual(t, tier, "micro", "preview should use micro tier")

        // Generate realistic preview based on prompt content
        if strings.Contains(prompt, "poem") {
            return "A poem is a creative writing form using figurative language.", nil
        }
        if strings.Contains(prompt, "AI") {
            return "Our local docs have limited information from 2023.", nil
        }
        return "Preview answer based on local documents.", nil
    }
}
```

**3. Table-Driven Gap Detection** (consolidated):

``` go
func TestPreviewBuilder_GapDetection(t *testing.T) {
    tests := []struct {
        name            string
        gapType         string
        query           string
        coverage        float32
        docs            []*pb.Document
        expectGap       bool
        expectOppSubstr string  // substring to find in opportunity
    }{
        // Recency gaps
        {"Recency_ExplicitRecent", "recency", "recent developments", 0.5, nil, true, "Recent"},
        {"Recency_Latest", "recency", "latest AI news", 0.5, nil, true, "Recent"},
        {"Recency_NoKeyword", "recency", "explain quantum physics", 0.5, nil, false, ""},

        // Example gaps
        {"Examples_Explicit", "examples", "give me examples", 0.5, nil, true, "examples"},
        {"Examples_CaseStudy", "examples", "case studies", 0.5, nil, true, "case"},

        // Breadth gaps (coverage-based)
        {"Breadth_VeryLow", "breadth", "test", 0.10, nil, true, "Additional"},
        {"Breadth_Moderate", "breadth", "test", 0.50, nil, false, ""},

        // Authority gaps
        {"Authority_Research", "authority", "research on quantum", 0.5, nil, true, "Authoritative"},
        {"Authority_Casual", "authority", "how to bake", 0.5, nil, false, ""},

        // News gaps
        {"News_Happened", "news", "what happened today", 0.5, nil, true, "news"},
        {"News_Academic", "news", "explain theory", 0.5, nil, false, ""},
    }

    builder := NewPreviewBuilder(testutil.NewLogger(t))
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel() // TS-003 requirement

            opportunities := builder.analyzeWebOpportunities(tt.query, tt.docs, tt.coverage)
            hasGap := len(opportunities) > 0 && containsSubstring(opportunities, tt.expectOppSubstr)

            if hasGap != tt.expectGap {
                t.Errorf("gap detection failed: got %v, want %v (opportunities: %v)",
                    hasGap, tt.expectGap, opportunities)
            }
        })
    }
}
```

# ## Test Execution Plan

**Phase 1: Unit Tests (Immediate)**

``` bash
# Run isolated preview tests
go test -v -run TestPreviewBuilder ./pkg/orchestrator/preview_test.go ./pkg/orchestrator/preview.go

# Check coverage (80%+ required)
go test -coverprofile=coverage.out ./pkg/orchestrator/preview.go ./pkg/orchestrator/preview_test.go
go tool cover -html=coverage.out

# Parallel execution
go test -v -parallel=8 -run TestPreviewBuilder ./pkg/orchestrator
```

**Phase 2: Integration Tests (Post Unit Tests)**

``` go
// TestPreviewBuilder_Integration_WithRetriever
// - Use real retriever client
// - Real Warp-Core documents
// - Real coverage scores
// - Validate end-to-end flow
```

**Phase 3: Benchmarks (Optional)**

``` go
func BenchmarkBuildLocalPreview(b *testing.B) {
    builder := NewPreviewBuilder(zap.NewNop())
    docs := poetryDocs(3)
    mockGenerate := func(...) (string, error) { return "preview", nil }

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        builder.BuildLocalPreview(context.Background(), docs, "test", 0.72, mockGenerate)
    }
}
```

# ## Success Criteria

**Code Quality** (from .clinerules): - ✅ **TS-001**: 80%+ test coverage
(measured) - ✅ **TS-002**: Table-driven tests for all exported
functions - ✅ **TS-003**: Parallel execution (`t.Parallel()`) - ✅
**EH-001**: Error wrapping tested (`fmt.Errorf("context: %w", err)`) -
✅ **IF-001**: Interface segregation (max 5 methods)

**Functional Requirements**: - ✅ All 5 gap types detected correctly
(recency, examples, breadth, authority, news) - ✅ Coverage explanations
accurate for all ranges (0.0-1.0) - ✅ Recommendation logic matches
threshold (0.75) + opportunities - ✅ Preview generation validates tier
(micro) and tokens (200) - ✅ Real-world scenarios pass (poetry, AI
news, no docs, high coverage)

**Performance Requirements**: - ✅ Preview generation \<2s (from
planning doc) - ✅ No memory leaks (test with -race flag) - ✅ Parallel
tests complete faster than sequential

# ## Test File Structure (KISS)

    pkg/orchestrator/
    ├── preview.go              # Implementation (clean, no tests)
    ├── preview_test.go         # Unit tests (table-driven)
    └── testdata/
        └── preview_fixtures.go # Shared test data (DRY)

**Rationale**: 1. **One test file** - All preview tests in
preview_test.go (KISS) 2. **Shared fixtures** - testdata/ for realistic
documents (DRY) 3. **Table-driven** - All tests use `tests := []struct`
pattern 4. **testutil helpers** - AssertEqual, NewLogger (consistent
with codebase) 5. **No mocks except LLM** - Use real proto structs, only
mock generateAnswerFunc

# ## Next Steps

1.  ✅ **Research complete** - Document patterns from 38 test files
2.  **Create preview_test.go** - 600-800 lines, comprehensive real-world
    tests
3.  **Create testdata/preview_fixtures.go** - Realistic document
    fixtures
4.  **Run tests** - Expect failures initially (TDD)
5.  **Fix preview.go** - Adapt implementation to pass real-world tests
6.  **Verify coverage** - `go test -cover` should show 80%+
7.  **Commit** - Document in CHANGELOG.md and IMPLEMENTATION_PROGRESS
