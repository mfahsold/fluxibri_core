package orchestrator

import (
	"testing"
)

func TestEvaluateQueryComplexity(t *testing.T) {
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
			expected:     ComplexityComplex,
			reason:       "Multiple questions (3) indicates complex inquiry",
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
			name:         "Long query complex",
			query:        "I need to understand the entire pipeline from query ingestion to response generation, including how the micro worker searches the Warp store, how the latent reasoner evaluates complexity, and when escalation to bigger workers happens",
			contextCount: 1,
			expected:     ComplexityComplex,
			reason:       "Very long query (>30 words) with multiple clauses",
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evaluateQueryComplexity(tt.query, tt.contextCount)
			if got != tt.expected {
				t.Errorf("evaluateQueryComplexity() = %v, want %v\nQuery: %q\nContext: %d\nReason: %s",
					got.String(), tt.expected.String(), tt.query, tt.contextCount, tt.reason)
			}
		})
	}
}

func TestQueryComplexity_WorkerTier(t *testing.T) {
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
			if got := tt.complexity.WorkerTier(); got != tt.expected {
				t.Errorf("WorkerTier() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestQueryComplexity_ConfidenceThreshold(t *testing.T) {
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
			if got := tt.complexity.ConfidenceThreshold(); got != tt.expected {
				t.Errorf("ConfidenceThreshold() = %v, want %v (%s)", got, tt.expected, tt.reason)
			}
		})
	}
}

func TestQueryComplexity_TimeoutSeconds(t *testing.T) {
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
			got := tt.complexity.TimeoutSeconds()
			if got < tt.minSeconds || got > tt.maxSeconds {
				t.Errorf("TimeoutSeconds() = %v, want %v-%vs (%s)",
					got, tt.minSeconds, tt.maxSeconds, tt.reason)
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
