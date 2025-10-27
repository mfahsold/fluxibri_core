package orchestrator

import (
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestEvaluateQueryComplexity(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Preparing complexity evaluation test cases")

	tests := []struct {
		name         string
		query        string
		contextCount int
		expected     QueryComplexity
		reason       string
	}{
		// Simple queries (micro worker)
		{
			name:         "FAQ what is",
			query:        "What is Redis?",
			contextCount: 3,
			expected:     ComplexitySimple,
			reason:       "Short FAQ-style query with context available",
		},
		{
			name:         "FAQ German opening hours",
			query:        "Öffnungszeiten TransLog",
			contextCount: 2,
			expected:     ComplexitySimple,
			reason:       "Simple lookup pattern (opening hours) with context",
		},
		{
			name:         "Definition request",
			query:        "Define microservices",
			contextCount: 5,
			expected:     ComplexitySimple,
			reason:       "Definition keyword pattern",
		},
		{
			name:         "Who is query",
			query:        "Who is the CEO of TransLog?",
			contextCount: 1,
			expected:     ComplexitySimple,
			reason:       "Simple who-is pattern",
		},

		// Medium queries (small worker)
		{
			name:         "Summary request",
			query:        "Summarize the main features of TransLog",
			contextCount: 4,
			expected:     ComplexityMedium,
			reason:       "Summary task requires RAG + reasoning",
		},
		{
			name:         "Multi-sentence question",
			query:        "What is Fluxibri? How does it work? What are the benefits?",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Multiple questions (latent reasoner decomposes into atomic tasks)",
		},
		{
			name:         "No context retrieval",
			query:        "What is the capital of France?",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "No context available, needs retrieval",
		},
		{
			name:         "Medium length analysis",
			query:        "How does the Warp-Core retrieval system improve performance compared to traditional vector databases?",
			contextCount: 2,
			expected:     ComplexityMedium,
			reason:       "Analysis question, medium length, some context",
		},

		// Complex queries (big worker)
		{
			name:         "Write request",
			query:        "Write a comprehensive API integration guide for microservices using Fluxibri",
			contextCount: 5,
			expected:     ComplexityComplex,
			reason:       "Generation task with 'write' keyword",
		},
		{
			name:         "Detailed explanation",
			query:        "Explain in detail how latent space reasoning works in the orchestrator, including step-by-step activation steering",
			contextCount: 3,
			expected:     ComplexityComplex,
			reason:       "Detailed + step-by-step patterns indicate complex reasoning",
		},
		{
			name:         "Create comprehensive docs",
			query:        "Create a comprehensive troubleshooting guide covering all common deployment issues and their solutions",
			contextCount: 10,
			expected:     ComplexityComplex,
			reason:       "Create + comprehensive keywords",
		},
		{
			name:         "Compare and analyze",
			query:        "Compare Vulkan and OpenCL backends and analyze which is better for ARM64 Snapdragon processors",
			contextCount: 2,
			expected:     ComplexityComplex,
			reason:       "Compare + analyze patterns",
		},
		{
			name:         "Long query multi-clause",
			query:        "I need to understand the entire pipeline from query ingestion to response generation, including how the micro worker searches the Warp store, how the latent reasoner evaluates complexity, and when escalation to bigger workers happens",
			contextCount: 1,
			expected:     ComplexityMedium,
			reason:       "Long query but latent reasoner can decompose into atomic subtasks",
		},
		{
			name:         "Code with special chars",
			query:        "Implement a function: func processQuery(ctx context.Context, q *Query) (*Result, error) { /* TODO */ }",
			contextCount: 2,
			expected:     ComplexityComplex,
			reason:       "High special character density (code)",
		},

		// Edge cases
		{
			name:         "Empty query",
			query:        "",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Empty defaults to medium",
		},
		{
			name:         "Short query no context",
			query:        "Help",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Short but no context needs retrieval",
		},
		{
			name:         "Borderline medium/complex",
			query:        "What are the performance characteristics of the worker escalation system?",
			contextCount: 3,
			expected:     ComplexityMedium,
			reason:       "Medium length, some context, no complex patterns",
		},

		// Math queries (CoT integration tests - LLM-26 + Latent Reasoner)
		{
			name:         "Simple arithmetic",
			query:        "2 + 2",
			contextCount: 0,
			expected:     ComplexitySimple,
			reason:       "Single operation, direct answer (micro tier)",
		},
		{
			name:         "Simple equation",
			query:        "x = 5",
			contextCount: 0,
			expected:     ComplexitySimple,
			reason:       "Single variable assignment (micro tier)",
		},
		{
			name:         "Square root function",
			query:        "sqrt(16)",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Math function without operators (medium tier safe default)",
		},
		{
			name:         "Medium math with CoT",
			query:        "If x² = 16, what is x?",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "2-step problem: solve equation, extract answer (small tier + CoT)",
		},
		{
			name:         "Medium math multi-step",
			query:        "If x² = 16 and x > 0, what is x + 5?",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Multi-step: solve, filter, add (small tier + CoT decomposition)",
		},
		{
			name:         "Calculate with reasoning",
			query:        "Calculate the area of a circle with radius 5",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "CoT keyword 'calculate' + formula application (medium tier)",
		},
		{
			name:         "Explain math reasoning",
			query:        "Explain why x = 4 when x² = 16",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "CoT keyword 'explain' triggers reasoning enhancement (medium tier)",
		},
		{
			name:         "Complex system of equations",
			query:        "Solve the system: 2x + 3y = 7 and 4x - y = 5",
			contextCount: 0,
			expected:     ComplexityComplex,
			reason:       "System of equations requires multi-step elimination (big tier)",
		},
		{
			name:         "Calculus integration",
			query:        "Integrate x² from 0 to 5",
			contextCount: 0,
			expected:     ComplexityComplex,
			reason:       "Calculus keyword 'integrate' (big tier)",
		},
		{
			name:         "Geometry proof request",
			query:        "Prove that the sum of angles in a triangle is 180 degrees",
			contextCount: 0,
			expected:     ComplexityMedium,
			reason:       "Geometry proof without math symbols (medium tier, CoT can help)",
		},
	}

	logger.Success("Prepared 28 complexity test cases (10 math queries added)")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.TableRow(t, "Test Parameters", map[string]any{
				"query":        tt.query,
				"contextCount": tt.contextCount,
				"expected":     tt.expected.String(),
				"reason":       tt.reason,
			})

			got := evaluateQueryComplexity(tt.query, tt.contextCount)
			testutil.AssertEqual(t, got, tt.expected,
				"Query: %q\nContext: %d\nReason: %s",
				tt.query, tt.contextCount, tt.reason)

			logger.Success("Complexity evaluated correctly: %s", got.String())
		})
	}
}

func TestClassifyQueryTier(t *testing.T) {
	t.Parallel()

	t.Run("simple", func(t *testing.T) {
		decision := classifyQueryTier("Hello there", false)
		if decision.Tier != TierMicro {
			t.Fatalf("expected TierMicro, got %s", decision.Tier.String())
		}
		if decision.Score >= 0.3 {
			t.Fatalf("expected score < 0.3, got %f", decision.Score)
		}
	})

	t.Run("medium", func(t *testing.T) {
		query := strings.Repeat("summarize the key findings from the document. ", 6)
		decision := classifyQueryTier(query, false)
		if decision.Tier != TierSmall {
			t.Fatalf("expected TierSmall, got %s", decision.Tier.String())
		}
		if decision.Score <= 0.3 || decision.Score >= 0.6 {
			t.Fatalf("expected score between 0.3 and 0.6, got %f", decision.Score)
		}
	})

	t.Run("complex", func(t *testing.T) {
		query := strings.Repeat("explain the process of quantum annealing in detail ", 8)
		decision := classifyQueryTier(query, true)
		if decision.Tier != TierBig {
			t.Fatalf("expected TierBig, got %s", decision.Tier.String())
		}
		if decision.Score < 0.6 {
			t.Fatalf("expected score >= 0.6, got %f", decision.Score)
		}
		if !decision.IsComplex {
			t.Fatalf("expected complexity flag to propagate")
		}
		if len(decision.Reasons) == 0 {
			t.Fatalf("expected reasons to be populated")
		}
	})
}

func TestQueryComplexity_WorkerTier(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing worker tier mapping")

	tests := []struct {
		complexity QueryComplexity
		expected   string
	}{
		{ComplexitySimple, "micro"},
		{ComplexityMedium, "small"},
		{ComplexityComplex, "big"},
	}

	for _, tt := range tests {
		t.Run(tt.complexity.String(), func(t *testing.T) {
			got := tt.complexity.WorkerTier()
			testutil.AssertEqual(t, got, tt.expected,
				"Complexity %s should map to tier %s", tt.complexity.String(), tt.expected)
			logger.Metric("complexity_to_tier", map[string]string{
				tt.complexity.String(): got,
			}, "mapping")
		})
	}

	logger.Success("All worker tier mappings validated")
}

func TestQueryComplexity_ConfidenceThreshold(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing confidence threshold policies")

	tests := []struct {
		complexity QueryComplexity
		expected   float64
		reason     string
	}{
		{ComplexitySimple, 0.7, "Micro→Small: lower threshold (cheap escalation)"},
		{ComplexityMedium, 0.85, "Small→Big: high precision (expensive escalation)"},
		{ComplexityComplex, 1.0, "Big: terminal tier, never escalates"},
	}

	for _, tt := range tests {
		t.Run(tt.complexity.String(), func(t *testing.T) {
			testutil.TableRow(t, "Confidence Policy", map[string]any{
				"complexity": tt.complexity.String(),
				"threshold":  tt.expected,
				"reason":     tt.reason,
			})

			got := tt.complexity.ConfidenceThreshold()
			testutil.AssertEqual(t, got, tt.expected,
				"Complexity %s should have threshold %.2f (%s)",
				tt.complexity.String(), tt.expected, tt.reason)

			logger.Metric("confidence_threshold", got, "probability")
			logger.Success("Threshold validated: %.2f (%s)", got, tt.reason)
		})
	}
}

func TestQueryComplexity_TimeoutSeconds(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing timeout calculation across backends")
	logger.Debug("NOTE: TimeoutSeconds() delegates to GetTimeoutConfig() with backend-aware values")
	logger.Debug("Values depend on FLUXIBRI_BACKEND env var (llama-server vs vulkan)")

	// NOTE: TimeoutSeconds() now delegates to GetTimeoutConfig() which provides
	// backend-aware timeouts. The values depend on FLUXIBRI_BACKEND env var:
	// - llama-server (1.25 tps): simple=24s, medium=72s, complex=432s
	// - vulkan (2.34 tps): simple=13s, medium=39s, complex=231s
	// This test verifies the method works (doesn't panic), not hardcoded values.
	// For exact timeout validation, see timeout_config_test.go

	tests := []struct {
		complexity QueryComplexity
		minSeconds int // minimum acceptable timeout
		maxSeconds int // maximum acceptable timeout
		reason     string
	}{
		{ComplexitySimple, 10, 30, "Simple queries: 10-30s range across backends"},
		{ComplexityMedium, 30, 80, "Medium queries: 30-80s range across backends"},
		{ComplexityComplex, 180, 450, "Complex queries: 180-450s range across backends"},
	}

	for _, tt := range tests {
		t.Run(tt.complexity.String(), func(t *testing.T) {
			testutil.TableRow(t, "Timeout Range", map[string]any{
				"complexity": tt.complexity.String(),
				"min":        tt.minSeconds,
				"max":        tt.maxSeconds,
				"reason":     tt.reason,
			})

			got := tt.complexity.TimeoutSeconds()
			logger.Metric("timeout_seconds", got, "seconds")

			if got < tt.minSeconds || got > tt.maxSeconds {
				testutil.AssertTrue(t, false,
					"TimeoutSeconds() = %v, want %v-%vs (%s)",
					got, tt.minSeconds, tt.maxSeconds, tt.reason)
			} else {
				logger.Success("Timeout in valid range: %ds (%d-%ds allowed)", got, tt.minSeconds, tt.maxSeconds)
			}
		})
	}
}

// Benchmark complexity evaluation
func BenchmarkEvaluateQueryComplexity(b *testing.B) {
	queries := []string{
		"What is Redis?",
		"Summarize the main features of TransLog",
		"Write a comprehensive API integration guide for microservices",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = evaluateQueryComplexity(queries[i%len(queries)], 3)
	}
}
