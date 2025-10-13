// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"testing"
)

// TestAdaptiveComplexityProcessor_ProcessWithHistory tests the adaptive processor
func TestAdaptiveComplexityProcessor_ProcessWithHistory(t *testing.T) {
	processor := NewAdaptiveComplexityProcessor()

	tests := []struct {
		name           string
		query          string
		contextCount   int
		recentPatterns []QueryComplexity
		expected       QueryComplexity
	}{
		{
			name:           "Simple with confident simple pattern history",
			query:          "What is 2+2?",
			contextCount:   5,
			recentPatterns: []QueryComplexity{ComplexitySimple, ComplexitySimple, ComplexitySimple},
			expected:       ComplexitySimple,
		},
		{
			name:           "Simple trending toward medium with mixed history",
			query:          "How tall is the Eiffel Tower?",
			contextCount:   3,
			recentPatterns: []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex},
			expected:       ComplexityMedium,
		},
		{
			name:           "Medium with consistent medium pattern history",
			query:          "Summarize the key points of the article",
			contextCount:   10,
			recentPatterns: []QueryComplexity{ComplexityMedium, ComplexityMedium, ComplexityMedium},
			expected:       ComplexityMedium,
		},
		{
			name:           "First query with no history",
			query:          "Write a story about AI",
			contextCount:   0,
			recentPatterns: []QueryComplexity{},
			expected:       ComplexityComplex,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := processor.ProcessWithHistory(tt.query, tt.contextCount, tt.recentPatterns)
			if result != tt.expected {
				t.Errorf("ProcessWithHistory() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestComplexityPlanner_ShouldEscalate tests escalation logic
func TestComplexityPlanner_ShouldEscalate(t *testing.T) {
	planner := NewComplexityPlanner()

	tests := []struct {
		name       string
		current    QueryComplexity
		confidence float32
		expected   bool
	}{
		{"Simple with high confidence", ComplexitySimple, 0.9, false},
		{"Simple with low confidence", ComplexitySimple, 0.65, true},
		{"Medium with borderline confidence", ComplexityMedium, 0.7, false},
		{"Medium with low confidence", ComplexityMedium, 0.65, true},
		{"Complex with moderate confidence", ComplexityComplex, 0.6, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := planner.ShouldEscalate(tt.current, tt.confidence)
			if result != tt.expected {
				t.Errorf("ShouldEscalate() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestComplexityPlanner_CandidateTiers tests tier progression
func TestComplexityPlanner_CandidateTiers(t *testing.T) {
	planner := NewComplexityPlanner()

	tests := []struct {
		name     string
		current  QueryComplexity
		expected []QueryComplexity
	}{
		{
			name:     "Simple can escalate to medium or complex",
			current:  ComplexitySimple,
			expected: []QueryComplexity{ComplexityMedium, ComplexityComplex},
		},
		{
			name:     "Medium can escalate to complex",
			current:  ComplexityMedium,
			expected: []QueryComplexity{ComplexityComplex},
		},
		{
			name:     "Complex cannot escalate further",
			current:  ComplexityComplex,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := planner.CandidateTiers(tt.current)
			if len(result) != len(tt.expected) {
				t.Errorf("CandidateTiers() length = %v, want %v", len(result), len(tt.expected))
				continue
			}
			for i, tier := range result {
				if tier != tt.expected[i] {
					t.Errorf("CandidateTiers()[%d] = %v, want %v", i, tier, tt.expected[i])
				}
			}
		})
	}
}

// TestAdaptiveComplexityProcessor_EMASmoothing tests EMA smoothing behavior
func TestAdaptiveComplexityProcessor_EMASmoothing(t *testing.T) {
	processor := &AdaptiveComplexityProcessor{
		floor:     0.1,
		scale:     1.5,
		alpha:     0.3, // 30% weighting on new values
		current:   0.5,
		threshold: 0.7,
	}

	// Test EMA smoothing with consistent input
	patterns := []QueryComplexity{ComplexityMedium, ComplexityMedium, ComplexityMedium} // scores = 0.6
	result := processor.updateAdaptiveThreshold(processor.computePatternConfidence(patterns))

	// EMA: (1-α)×prev + α×mean = 0.7×0.5 + 0.3×0.6 = 0.35 + 0.18 = 0.53
	expected := float32(0.53)
	if result != expected {
		t.Errorf("EMA smoothing failed: got %v, want %v", result, expected)
	}
}

// BenchmarkComplexityPlanner_ShouldEscalate benchmarks the escalation logic
func BenchmarkComplexityPlanner_ShouldEscalate(b *testing.B) {
	planner := NewComplexityPlanner()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = planner.ShouldEscalate(ComplexityMedium, 0.75)
	}
}

// BenchmarkAdaptiveComplexityProcessor_Process benchmarks the adaptive processor
func BenchmarkAdaptiveComplexityProcessor_Process(b *testing.B) {
	processor := NewAdaptiveComplexityProcessor()
	patterns := []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = processor.ProcessWithHistory("Test query for benchmarking", 5, patterns)
	}
}</content>
