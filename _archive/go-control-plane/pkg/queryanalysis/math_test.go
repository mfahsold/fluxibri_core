// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package queryanalysis

import (
	"testing"
)

func TestMathDetector_Analyze(t *testing.T) {
	detector := NewMathDetector()

	tests := []struct {
		name              string
		query             string
		expectSymbols     bool
		expectNumbers     bool
		expectVariables   bool
		expectKeywords    bool
		minOperationCount int
		minOverallScore   float32
		maxOverallScore   float32
	}{
		{
			name:              "Simple arithmetic",
			query:             "What is 2 + 2?",
			expectSymbols:     true,
			expectNumbers:     true,
			expectVariables:   false,
			expectKeywords:    true, // "what is"
			minOperationCount: 1,
			minOverallScore:   0.3,
			maxOverallScore:   1.0,
		},
		{
			name:              "Algebraic equation",
			query:             "If x² = 16 and x > 0, what is x + 5?",
			expectSymbols:     true,
			expectNumbers:     true,
			expectVariables:   true,
			expectKeywords:    true, // "what is"
			minOperationCount: 3,    // =, >, + (² counted as symbol but not operation)
			minOverallScore:   0.5,
			maxOverallScore:   1.0,
		},
		{
			name:              "Complex math with keywords",
			query:             "Solve the equation 2x + 3y = 7",
			expectSymbols:     true,
			expectNumbers:     true,
			expectVariables:   true,
			expectKeywords:    true, // "solve", "equation"
			minOperationCount: 3,    // +, =
			minOverallScore:   0.6,
			maxOverallScore:   1.0,
		},
		{
			name:              "Pure keyword math",
			query:             "Calculate the derivative of x squared",
			expectSymbols:     false,
			expectNumbers:     false,
			expectVariables:   true,
			expectKeywords:    true, // "calculate", "derivative"
			minOperationCount: 0,
			minOverallScore:   0.25,
			maxOverallScore:   0.6,
		},
		{
			name:              "Non-math query",
			query:             "What is the capital of France?",
			expectSymbols:     false,
			expectNumbers:     false,
			expectVariables:   false,
			expectKeywords:    true, // "what is" matches
			minOperationCount: 0,
			minOverallScore:   0.0,
			maxOverallScore:   0.35, // Slight score from "what is"
		},
		{
			name:              "System of equations",
			query:             "Solve system: 2x+3y=7, 4x-y=5, find x²+y²",
			expectSymbols:     true,
			expectNumbers:     true,
			expectVariables:   true,
			expectKeywords:    true, // "solve", "system", "find"
			minOperationCount: 8,    // +, =, +, -, =, +, ²
			minOverallScore:   0.7,
			maxOverallScore:   1.0,
		},
		{
			name:              "Calculus",
			query:             "Integrate ∫x²dx from 0 to 5",
			expectSymbols:     true,
			expectNumbers:     true,
			expectVariables:   true,
			expectKeywords:    true, // "integrate"
			minOperationCount: 2,    // ∫, ²
			minOverallScore:   0.5,
			maxOverallScore:   1.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := detector.Analyze(tt.query)

			if analysis.HasSymbols != tt.expectSymbols {
				t.Errorf("HasSymbols = %v, want %v", analysis.HasSymbols, tt.expectSymbols)
			}
			if analysis.HasNumbers != tt.expectNumbers {
				t.Errorf("HasNumbers = %v, want %v", analysis.HasNumbers, tt.expectNumbers)
			}
			if analysis.HasVariables != tt.expectVariables {
				t.Errorf("HasVariables = %v, want %v", analysis.HasVariables, tt.expectVariables)
			}
			if analysis.HasKeywords != tt.expectKeywords {
				t.Errorf("HasKeywords = %v, want %v (matched: %v)",
					analysis.HasKeywords, tt.expectKeywords, analysis.MatchedKeywords)
			}
			if analysis.OperationCount < tt.minOperationCount {
				t.Errorf("OperationCount = %d, want >= %d",
					analysis.OperationCount, tt.minOperationCount)
			}
			if analysis.OverallScore < tt.minOverallScore || analysis.OverallScore > tt.maxOverallScore {
				t.Errorf("OverallScore = %.3f, want between %.3f and %.3f",
					analysis.OverallScore, tt.minOverallScore, tt.maxOverallScore)
			}

			t.Logf("Analysis for '%s':", tt.query)
			t.Logf("  Symbols: %v (count=%d, matched=%v)",
				analysis.HasSymbols, analysis.SymbolCount, analysis.MatchedSymbols)
			t.Logf("  Keywords: %v (matched=%v)",
				analysis.HasKeywords, analysis.MatchedKeywords)
			t.Logf("  Operations: %d, Logical: %d",
				analysis.OperationCount, analysis.LogicalOpCount)
			t.Logf("  Scores: symbol=%.3f, keyword=%.3f, overall=%.3f",
				analysis.SymbolScore, analysis.KeywordScore, analysis.OverallScore)
		})
	}
}

func TestMathDetector_IsMathQuery(t *testing.T) {
	detector := NewMathDetector()
	threshold := float32(0.3)

	tests := []struct {
		name     string
		query    string
		expected bool
	}{
		{"Simple math", "What is 2 + 2?", true},
		{"Algebraic", "If x² = 16 and x > 0, what is x + 5?", true},
		{"System", "Solve: 2x+3y=7, 4x-y=5", true},
		{"Calculus", "Integrate x²dx", true},
		{"Non-math", "What is the capital of France?", false},
		{"Non-math factual", "Who invented the telephone?", false},
		{"Ambiguous", "Calculate the total revenue", false}, // "calculate" alone not enough
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detector.IsMathQuery(tt.query, threshold)
			if result != tt.expected {
				analysis := detector.Analyze(tt.query)
				t.Errorf("IsMathQuery(%q, %.2f) = %v, want %v (score=%.3f)",
					tt.query, threshold, result, tt.expected, analysis.OverallScore)
			}
		})
	}
}

func TestMathDetector_ConsistencyWithComplexityGo(t *testing.T) {
	// This test ensures the math detector matches the behavior expected
	// by query_complexity.go's PRIORITY 1 logic

	detector := NewMathDetector()

	// Test query from the original issue
	query := "If x² = 16 and x > 0, what is x + 5?"
	analysis := detector.Analyze(query)

	// Should detect all the same things query_complexity.go detects
	if !analysis.HasSymbols {
		t.Error("Expected HasSymbols=true (contains ², =, >, +)")
	}
	if !analysis.HasNumbers {
		t.Error("Expected HasNumbers=true (contains 16, 0, 5)")
	}
	if !analysis.HasVariables {
		t.Error("Expected HasVariables=true (contains x)")
	}

	// Operation count should match or exceed query_complexity.go's count
	// query_complexity.go counts: +, =, (and doesn't count ² or >)
	// We count: ², =, >, + = 4 operations
	if analysis.OperationCount < 2 {
		t.Errorf("OperationCount = %d, expected >= 2", analysis.OperationCount)
	}

	// Logical operations
	if analysis.LogicalOpCount != 1 {
		t.Errorf("LogicalOpCount = %d, expected 1 (' and ')", analysis.LogicalOpCount)
	}

	// Overall score should be high enough to trigger latent reasoner
	if analysis.OverallScore < 0.3 {
		t.Errorf("OverallScore = %.3f, expected >= 0.3 for latent reasoner activation",
			analysis.OverallScore)
	}

	t.Logf("Consistency check passed:")
	t.Logf("  OverallScore: %.3f", analysis.OverallScore)
	t.Logf("  Operations: %d", analysis.OperationCount)
	t.Logf("  Logical Ops: %d", analysis.LogicalOpCount)
	t.Logf("  Matched symbols: %v", analysis.MatchedSymbols)
}
