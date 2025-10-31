// Copyright © 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import (
	"context"
	"strings"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.uber.org/zap"
)

// ============================================================================
// Test Fixtures - Real-World Documents (DRY)
// ============================================================================

// poetryDocs returns realistic poetry documents for testing high coverage scenarios
func poetryDocs() []*pb.Document {
	return []*pb.Document{
		{
			DocId:   "poetry_basics.pdf",
			Content: "A poem is a piece of writing that uses creative language, rhythm, and often rhyme to express ideas and emotions. Poetry employs various literary devices such as metaphors, similes, and personification to create vivid imagery.",
		},
		{
			DocId:   "metaphors_guide.txt",
			Content: "Poetry employs metaphors and similes for expression. A metaphor directly compares two things (\"life is a journey\"), while a simile uses 'like' or 'as' (\"brave as a lion\"). These devices make abstract concepts tangible.",
		},
		{
			DocId:   "poetic_forms.md",
			Content: "Poetic forms include sonnets (14 lines with specific rhyme schemes), haikus (three lines, 5-7-5 syllables), free verse (no fixed structure), limericks (humorous 5-line poems), and odes (elaborate lyrical poems). Each form serves different expressive purposes.",
		},
	}
}

// aiNewsDocs returns outdated AI documents for testing low coverage + recency gap
func aiNewsDocs() []*pb.Document {
	return []*pb.Document{
		{
			DocId:   "ai_trends_2023.pdf",
			Content: "Archived AI trends from 2023: GPT-4 was released in March 2023, Midjourney v5 introduced photorealistic images, and LLaMA models were open-sourced by Meta. These developments marked significant progress in generative AI capabilities.",
		},
	}
}

// companyHistoryDocs returns comprehensive company documents for testing perfect coverage
func companyHistoryDocs() []*pb.Document {
	return []*pb.Document{
		{
			DocId:   "founding_story.md",
			Content: "Fluxibri was founded in 2024 to make AI accessible through energy-efficient local inference. The company pioneered the Warp-Core compression technology, enabling 50-80% token reduction while maintaining quality.",
		},
		{
			DocId:   "milestones.txt",
			Content: "Key milestones: Q1 2024 - Initial prototype, Q2 2024 - Warp-Core launch, Q3 2024 - Multi-tier system, Q4 2024 - Interactive UX. Each milestone represented significant technical achievements.",
		},
		{
			DocId:   "team_info.pdf",
			Content: "The founding team consists of ML researchers and distributed systems engineers. The company culture emphasizes open source contributions and transparent development practices.",
		},
		{
			DocId:   "technology_stack.md",
			Content: "Technology stack: llama.cpp for inference, Redis for state, gRPC for service communication, Go for backends. The architecture supports offline-first operation and privacy-preserving design.",
		},
		{
			DocId:   "future_roadmap.txt",
			Content: "Future roadmap includes voice interfaces, structured output support, multi-backend optimization, and enhanced retrieval techniques. The vision is to build the world's most energy-efficient AI platform.",
		},
	}
}

// examplesQueryDocs returns limited theoretical documents (needs real-world examples)
func examplesQueryDocs() []*pb.Document {
	return []*pb.Document{
		{
			DocId:   "ml_theory.pdf",
			Content: "Machine learning algorithms learn patterns from data. Supervised learning uses labeled data, unsupervised learning finds hidden structure, and reinforcement learning optimizes through rewards.",
		},
	}
}

// mockGenerateAnswer creates a test answer generator that validates parameters
func mockGenerateAnswer(t *testing.T, expectedAnswer string) func(context.Context, string, int, string) (string, error) {
	return func(ctx context.Context, prompt string, maxTokens int, tier string) (string, error) {
		t.Helper()

		// Validate preview generation parameters (from requirements)
		testutil.AssertEqual(t, maxTokens, 200, "preview should use 200 tokens max")
		testutil.AssertEqual(t, tier, "micro", "preview should use micro tier")

		// Verify prompt structure
		if !strings.Contains(prompt, "BRIEF preview") {
			t.Errorf("prompt should contain 'BRIEF preview', got: %s", prompt)
		}

		return expectedAnswer, nil
	}
}

// ============================================================================
// Unit Tests - Table-Driven (KISS)
// ============================================================================

func TestPreviewBuilder_New(t *testing.T) {
	t.Parallel()

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	logger.Step("Testing PreviewBuilder constructor")

	builder := NewPreviewBuilder(zap.NewNop())
	testutil.AssertNotNil(t, builder, "builder should not be nil")
	testutil.AssertNotNil(t, builder.logger, "logger should be set")

	logger.Success("PreviewBuilder constructed successfully")
}

func TestPreviewBuilder_BuildLocalPreview(t *testing.T) {
	tests := []struct {
		name                   string
		query                  string
		docs                   []*pb.Document
		coverage               float32
		expectedAnswer         string
		expectRecommend        bool
		expectMinOpportunities int
		expectMaxOpportunities int
		expectCoverageSubstr   string
	}{
		// Scenario 1: High coverage, poetry query (no recommendation - no recency keywords)
		{
			name:                   "Poetry_HighCoverage_NoGap",
			query:                  "what is a poem?",
			docs:                   poetryDocs(),
			coverage:               0.72,
			expectedAnswer:         "A poem is a creative writing form using figurative language.",
			expectRecommend:        false, // no opportunities (query has no recency/example/authority/news keywords)
			expectMinOpportunities: 0,
			expectMaxOpportunities: 0,
			expectCoverageSubstr:   "Moderate",
		},

		// Scenario 2: Low coverage, AI news (needs web research)
		{
			name:                   "AINews_LowCoverage_RecencyGap",
			query:                  "what happened in AI research this week?",
			docs:                   aiNewsDocs(),
			coverage:               0.18,
			expectedAnswer:         "Our local docs have limited information from 2023.",
			expectRecommend:        true,
			expectMinOpportunities: 2, // recency + news + breadth
			expectMaxOpportunities: 4,
			expectCoverageSubstr:   "Minimal",
		},

		// Scenario 3: No documents (fallback)
		{
			name:                   "NoDocuments_Fallback",
			query:                  "random nonsense asdfghjkl",
			docs:                   nil,
			coverage:               0.0,
			expectedAnswer:         "No local documents found.",
			expectRecommend:        false, // no opportunities without context
			expectMinOpportunities: 0,
			expectMaxOpportunities: 1, // might have breadth opportunity
			expectCoverageSubstr:   "No local documents",
		},

		// Scenario 4: Perfect coverage (no web needed)
		{
			name:                   "CompanyHistory_PerfectCoverage",
			query:                  "company history and milestones",
			docs:                   companyHistoryDocs(),
			coverage:               0.92,
			expectedAnswer:         "Fluxibri was founded in 2024 to make AI accessible.",
			expectRecommend:        false, // coverage >= 0.75
			expectMinOpportunities: 0,
			expectMaxOpportunities: 0,
			expectCoverageSubstr:   "Comprehensive",
		},

		// Scenario 5: Example gap (theory only, needs real-world)
		{
			name:                   "MLExamples_TheoryOnly_ExampleGap",
			query:                  "give me examples of machine learning applications",
			docs:                   examplesQueryDocs(),
			coverage:               0.45,
			expectedAnswer:         "Machine learning algorithms learn patterns from data.",
			expectRecommend:        true,
			expectMinOpportunities: 2, // examples + breadth
			expectMaxOpportunities: 3,
			expectCoverageSubstr:   "Limited",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel() // TS-003 requirement

			logger := testutil.NewLogger(t)
			perf := testutil.NewPerformanceTracker(t)
			defer func() {
				logger.Summary()
				perf.Report()
			}()

			logger.SectionStart("Setup Preview Builder")
			builder := NewPreviewBuilder(zap.NewNop())
			mockGenerate := mockGenerateAnswer(t, tt.expectedAnswer)
			logger.SectionEnd("Setup Preview Builder")

			logger.SectionStart("Build Local Preview")
			logger.Metric("query", tt.query, "string")
			logger.Metric("num_docs", len(tt.docs), "count")
			logger.Metric("coverage", tt.coverage, "float32")

			preview, err := builder.BuildLocalPreview(
				context.Background(),
				tt.docs,
				tt.query,
				tt.coverage,
				mockGenerate,
			)

			testutil.AssertNoError(t, err, "BuildLocalPreview should not error")
			testutil.AssertNotNil(t, preview, "preview should not be nil")
			logger.SectionEnd("Build Local Preview")

			logger.SectionStart("Validate Preview Response")

			// Validate preview answer
			testutil.AssertEqual(t, preview.PreviewAnswer, tt.expectedAnswer,
				"preview answer should match expected")
			logger.Metric("preview_answer", preview.PreviewAnswer, "string")

			// Validate coverage
			testutil.AssertEqual(t, preview.Coverage, tt.coverage,
				"coverage should be preserved")

			// Validate local docs
			testutil.AssertEqual(t, len(preview.LocalDocs), len(tt.docs),
				"local docs should be preserved")

			// Validate recommendation
			testutil.AssertEqual(t, preview.RecommendWebResearch, tt.expectRecommend,
				"recommendation should match expected")
			logger.Metric("recommend_web", preview.RecommendWebResearch, "bool")

			// Validate opportunities count
			numOpps := len(preview.WebOpportunities)
			if numOpps < tt.expectMinOpportunities || numOpps > tt.expectMaxOpportunities {
				t.Errorf("expected %d-%d opportunities, got %d: %v",
					tt.expectMinOpportunities, tt.expectMaxOpportunities,
					numOpps, preview.WebOpportunities)
			}
			logger.Metric("num_opportunities", numOpps, "count")
			logger.Metric("opportunities", strings.Join(preview.WebOpportunities, ", "), "list")

			// Validate coverage explanation
			if !strings.Contains(preview.CoverageExplanation, tt.expectCoverageSubstr) {
				t.Errorf("expected '%s' in explanation, got: %s",
					tt.expectCoverageSubstr, preview.CoverageExplanation)
			}
			logger.Metric("coverage_explanation", preview.CoverageExplanation, "string")

			logger.Success("Preview validation complete")
			logger.SectionEnd("Validate Preview Response")
		})
	}
}

func TestPreviewBuilder_GapDetection(t *testing.T) {
	tests := []struct {
		name            string
		gapType         string
		query           string
		coverage        float32
		docs            []*pb.Document
		expectGap       bool
		expectOppSubstr string
	}{
		// Recency gaps
		{"Recency_ExplicitRecent", "recency", "what are recent developments?", 0.5, nil, true, "Recent"},
		{"Recency_Latest", "recency", "latest AI news", 0.5, nil, true, "Recent"},
		{"Recency_Current", "recency", "current trends in technology", 0.5, nil, true, "Recent"},
		{"Recency_ThisWeek", "recency", "what happened this week?", 0.5, nil, true, "Recent"},
		{"Recency_2025", "recency", "AI developments in 2025", 0.5, nil, true, "Recent"},
		{"Recency_NoKeyword", "recency", "explain quantum physics", 0.5, nil, false, ""},
		{"Recency_Historical", "recency", "history of computers", 0.5, nil, false, ""},

		// Example gaps
		{"Examples_Explicit", "examples", "give me examples of poems", 0.5, nil, true, "example"},
		{"Examples_CaseStudy", "examples", "show me case studies", 0.5, nil, true, "case"},
		{"Examples_Demonstrate", "examples", "demonstrate how it works", 0.5, nil, true, "example"},
		{"Examples_RealWorld", "examples", "real-world applications", 0.5, nil, true, "example"},
		{"Examples_NoKeyword", "examples", "what is a poem?", 0.5, nil, false, ""},

		// Breadth gaps (coverage-based) - need at least 1 doc for breadth gap to trigger
		{"Breadth_VeryLow", "breadth", "test query", 0.10, examplesQueryDocs(), true, "Additional"},
		{"Breadth_Low", "breadth", "test query", 0.30, examplesQueryDocs(), true, "Additional"},
		{"Breadth_Threshold", "breadth", "test query", 0.49, examplesQueryDocs(), true, "Additional"},
		{"Breadth_Moderate", "breadth", "test query", 0.50, examplesQueryDocs(), false, ""}, // >= 0.50 threshold
		{"Breadth_High", "breadth", "test query", 0.80, examplesQueryDocs(), false, ""},

		// Authority gaps
		{"Authority_Research", "authority", "research on quantum physics", 0.5, nil, true, "Authoritative"},
		{"Authority_Scientific", "authority", "scientific studies on climate", 0.5, nil, true, "Authoritative"},
		{"Authority_Academic", "authority", "academic papers on AI", 0.5, nil, true, "Authoritative"},
		{"Authority_PeerReviewed", "authority", "peer-reviewed evidence", 0.5, nil, true, "Authoritative"},
		{"Authority_Casual", "authority", "how to bake a cake", 0.5, nil, false, ""},
		{"Authority_HowTo", "authority", "what is a poem?", 0.5, nil, false, ""},

		// News gaps
		{"News_Happened", "news", "what happened today?", 0.5, nil, true, "news"},
		{"News_LatestNews", "news", "latest news on AI", 0.5, nil, true, "news"},
		{"News_Breaking", "news", "breaking announcement from OpenAI", 0.5, nil, true, "news"},
		{"News_Update", "news", "updates on quantum computing", 0.5, nil, true, "news"},
		{"News_NoKeyword", "news", "explain quantum physics", 0.5, nil, false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := testutil.NewLogger(t)
			defer logger.Summary()

			builder := NewPreviewBuilder(zap.NewNop())

			logger.Step("Analyzing opportunities for gap type: %s", tt.gapType)
			opportunities := builder.analyzeWebOpportunities(tt.query, tt.docs, tt.coverage)

			// Check if expected gap is detected
			hasGap := false
			if tt.expectOppSubstr != "" {
				for _, opp := range opportunities {
					if strings.Contains(strings.ToLower(opp), strings.ToLower(tt.expectOppSubstr)) {
						hasGap = true
						break
					}
				}
			}

			if hasGap != tt.expectGap {
				t.Errorf("gap detection failed for '%s': got %v, want %v (opportunities: %v)",
					tt.query, hasGap, tt.expectGap, opportunities)
			}

			logger.Metric("query", tt.query, "string")
			logger.Metric("has_gap", hasGap, "bool")
			logger.Metric("opportunities", strings.Join(opportunities, ", "), "list")

			if hasGap == tt.expectGap {
				logger.Success("Gap detection correct for %s", tt.gapType)
			}
		})
	}
}

func TestPreviewBuilder_CoverageExplanation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		coverage     float32
		numDocs      int
		expectSubstr string
	}{
		{"Comprehensive_5Docs", 0.92, 5, "Comprehensive"},
		{"Comprehensive_3Docs", 0.85, 3, "Comprehensive"},
		{"Moderate_3Docs", 0.65, 3, "Moderate"},
		{"Moderate_2Docs", 0.55, 2, "Moderate"},
		{"Limited_2Docs", 0.35, 2, "Limited"},
		{"Limited_1Doc", 0.30, 1, "Limited"},
		{"Minimal_1Doc", 0.15, 1, "Minimal"},
		{"Minimal_1Doc_VeryLow", 0.05, 1, "Minimal"},
		{"NoDocs_Zero", 0.00, 0, "No local documents"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := testutil.NewLogger(t)
			defer logger.Summary()

			builder := NewPreviewBuilder(zap.NewNop())
			explanation := builder.buildCoverageExplanation(tt.coverage, tt.numDocs)

			if !strings.Contains(explanation, tt.expectSubstr) {
				t.Errorf("expected '%s' in explanation, got: %s",
					tt.expectSubstr, explanation)
			}

			logger.Metric("coverage", tt.coverage, "float32")
			logger.Metric("num_docs", tt.numDocs, "count")
			logger.Metric("explanation", explanation, "string")
			logger.Success("Coverage explanation correct")
		})
	}
}

func TestPreviewBuilder_RecommendationLogic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		coverage          float32
		numOpportunities  int
		expectRecommended bool
		reason            string
	}{
		{"LowCoverage_WithOpps", 0.50, 3, true, "coverage < 0.75 AND opportunities exist"},
		{"LowCoverage_NoOpps", 0.50, 0, false, "coverage < 0.75 BUT no opportunities"},
		{"HighCoverage_WithOpps", 0.85, 2, false, "coverage >= 0.75 (ignore opportunities)"},
		{"HighCoverage_NoOpps", 0.85, 0, false, "coverage >= 0.75"},
		{"Threshold_WithOpps", 0.74, 1, true, "just below threshold with opportunities"},
		{"Threshold_NoOpps", 0.74, 0, false, "just below threshold, no opportunities"},
		{"ExactThreshold_WithOpps", 0.75, 1, false, "at threshold (no recommendation)"},
		{"VeryLow_WithOpps", 0.18, 4, true, "very low coverage with many opportunities"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := testutil.NewLogger(t)
			defer logger.Summary()

			builder := NewPreviewBuilder(zap.NewNop())

			// Create dummy opportunities
			opportunities := make([]string, tt.numOpportunities)
			for i := 0; i < tt.numOpportunities; i++ {
				opportunities[i] = "test opportunity"
			}

			recommended := builder.shouldRecommendWebResearch(tt.coverage, opportunities)

			testutil.AssertEqual(t, recommended, tt.expectRecommended,
				"recommendation should match expected (%s)", tt.reason)

			logger.Metric("coverage", tt.coverage, "float32")
			logger.Metric("num_opportunities", tt.numOpportunities, "count")
			logger.Metric("recommended", recommended, "bool")
			logger.Metric("reason", tt.reason, "string")
			logger.Success("Recommendation logic correct")
		})
	}
}

func TestGetCoverageLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		coverage      float32
		expectedLabel string
	}{
		{0.95, "high"},
		{0.80, "high"},
		{0.75, "moderate"},
		{0.50, "moderate"},
		{0.40, "low"},
		{0.25, "low"},
		{0.15, "minimal"},
		{0.00, "minimal"},
	}

	for _, tt := range tests {
		t.Run(tt.expectedLabel, func(t *testing.T) {
			t.Parallel()

			label := GetCoverageLabel(tt.coverage)
			testutil.AssertEqual(t, label, tt.expectedLabel,
				"coverage %.2f should map to '%s'", tt.coverage, tt.expectedLabel)
		})
	}
}

func TestPreviewBuilder_PromptGeneration(t *testing.T) {
	t.Parallel()

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	builder := NewPreviewBuilder(zap.NewNop())

	docs := []*pb.Document{
		{DocId: "test.pdf", Content: "Test content for preview prompt"},
	}

	prompt := builder.buildPreviewPrompt("test query", docs)

	logger.Metric("prompt_length", len(prompt), "chars")

	// Verify prompt structure
	tests := []struct {
		name         string
		expectSubstr string
	}{
		{"BriefInstruction", "BRIEF preview"},
		{"LocalDocsOnly", "local documents only"},
		{"ConciseGuidance", "concise"},
		{"Query", "test query"},
		{"DocID", "test.pdf"},
		{"DocContent", "Test content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(prompt, tt.expectSubstr) {
				t.Errorf("prompt should contain '%s', got: %s", tt.expectSubstr, prompt)
			}
		})
	}

	logger.Success("Prompt generation structure validated")
}

// ============================================================================
// Edge Cases and Error Handling
// ============================================================================

func TestPreviewBuilder_EmptyQuery(t *testing.T) {
	t.Parallel()

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	builder := NewPreviewBuilder(zap.NewNop())
	mockGenerate := mockGenerateAnswer(t, "Preview for empty query")

	preview, err := builder.BuildLocalPreview(
		context.Background(),
		poetryDocs(),
		"", // empty query
		0.5,
		mockGenerate,
	)

	testutil.AssertNoError(t, err, "empty query should not error")
	testutil.AssertNotNil(t, preview, "preview should be generated")
	logger.Success("Empty query handled gracefully")
}

func TestPreviewBuilder_VeryLongContent(t *testing.T) {
	t.Parallel()

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	builder := NewPreviewBuilder(zap.NewNop())

	// Create document with >200 char content
	longContent := strings.Repeat("word ", 100) // ~500 chars
	docs := []*pb.Document{
		{DocId: "long.txt", Content: longContent},
	}

	prompt := builder.buildPreviewPrompt("test", docs)

	// Verify content is truncated in prompt (should have "...")
	if !strings.Contains(prompt, "...") {
		t.Error("long content should be truncated with '...'")
	}

	logger.Metric("original_length", len(longContent), "chars")
	logger.Metric("prompt_length", len(prompt), "chars")
	logger.Success("Long content truncated correctly")
}

func TestPreviewBuilder_ManyDocuments(t *testing.T) {
	t.Parallel()

	logger := testutil.NewLogger(t)
	defer logger.Summary()

	builder := NewPreviewBuilder(zap.NewNop())

	// Create 10 documents (should use only top 3)
	docs := make([]*pb.Document, 10)
	for i := 0; i < 10; i++ {
		docs[i] = &pb.Document{
			DocId:   "doc" + string(rune('0'+i)) + ".txt",
			Content: "Content " + string(rune('0'+i)),
		}
	}

	prompt := builder.buildPreviewPrompt("test", docs)

	// Count document references in prompt (should be max 3)
	docCount := 0
	for i := 0; i < 10; i++ {
		if strings.Contains(prompt, "doc"+string(rune('0'+i))) {
			docCount++
		}
	}

	if docCount > 3 {
		t.Errorf("expected max 3 docs in prompt, got %d", docCount)
	}

	logger.Metric("total_docs", 10, "count")
	logger.Metric("docs_in_prompt", docCount, "count")
	logger.Success("Document limit enforced in prompt")
}
