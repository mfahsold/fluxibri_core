// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package queryanalysis provides shared query analysis utilities for consistent
// behavior across orchestrator components (complexity classification, latent reasoning, etc.)
package queryanalysis

import (
	"regexp"
	"strings"
)

// MathAnalysis contains the results of mathematical content detection
type MathAnalysis struct {
	// Detection flags
	HasSymbols   bool `json:"has_symbols"`
	HasNumbers   bool `json:"has_numbers"`
	HasVariables bool `json:"has_variables"`
	HasKeywords  bool `json:"has_keywords"`

	// Quantitative measures
	SymbolCount    int `json:"symbol_count"`
	OperationCount int `json:"operation_count"`
	LogicalOpCount int `json:"logical_op_count"`

	// Matched patterns
	MatchedSymbols  []string `json:"matched_symbols"`
	MatchedKeywords []string `json:"matched_keywords"`

	// Scores (0.0-1.0)
	SymbolScore  float32 `json:"symbol_score"`
	KeywordScore float32 `json:"keyword_score"`
	OverallScore float32 `json:"overall_score"`
}

// MathDetector detects and analyzes mathematical content in queries
type MathDetector struct {
	// Math symbols for detection
	mathSymbols string

	// Math keywords
	mathKeywords []string

	// Compiled regexes
	numberPattern      *regexp.Regexp
	variablePattern    *regexp.Regexp
	impliedMultPattern *regexp.Regexp
}

// NewMathDetector creates a new math detector with default patterns
func NewMathDetector() *MathDetector {
	return &MathDetector{
		mathSymbols: "+-*/=<>²³⁴√∑∫∏∂≠≤≥±×÷∞",
		mathKeywords: []string{
			// Operations
			"solve", "calculate", "compute", "evaluate", "simplify",
			"derive", "integrate", "differentiate", "factor", "expand",

			// Structures
			"equation", "formula", "expression", "inequality", "system",
			"matrix", "vector", "polynomial", "function", "theorem",

			// Math domains
			"algebra", "calculus", "geometry", "trigonometry", "statistics",
			"probability", "logarithm", "exponential", "complex", "rational",

			// Problem types
			"proof", "verify", "show that", "find x", "find y", "find the value",
			"what is", "how much", "how many",
		},
		numberPattern:      regexp.MustCompile(`\d+`),
		variablePattern:    regexp.MustCompile(`\b[a-z]\b|(?:\d+\s*[xyz])|(?:[xyz]\s*\d+)|(?:[xyz][²³⁴])`),
		impliedMultPattern: regexp.MustCompile(`\d+\s*[xyz]`),
	}
}

// Analyze performs comprehensive math detection on a query
func (d *MathDetector) Analyze(query string) MathAnalysis {
	queryLower := strings.ToLower(query)

	analysis := MathAnalysis{
		MatchedSymbols:  []string{},
		MatchedKeywords: []string{},
	}

	// 1. Symbol Detection
	symbolCount := 0
	matchedSymbols := make(map[string]bool)
	for _, r := range d.mathSymbols {
		symbol := string(r)
		if strings.ContainsRune(query, r) {
			symbolCount++
			matchedSymbols[symbol] = true
		}
	}
	analysis.HasSymbols = symbolCount > 0
	analysis.SymbolCount = symbolCount
	for symbol := range matchedSymbols {
		analysis.MatchedSymbols = append(analysis.MatchedSymbols, symbol)
	}

	// 2. Number Detection
	analysis.HasNumbers = d.numberPattern.MatchString(query)

	// 3. Variable Detection (x, y, z, x², etc.)
	analysis.HasVariables = d.variablePattern.MatchString(queryLower)

	// 4. Keyword Detection
	keywordCount := 0
	for _, keyword := range d.mathKeywords {
		if strings.Contains(queryLower, keyword) {
			keywordCount++
			analysis.MatchedKeywords = append(analysis.MatchedKeywords, keyword)
		}
	}
	analysis.HasKeywords = keywordCount > 0

	// 5. Operation Counting (for complexity)
	analysis.OperationCount = strings.Count(query, "+") +
		strings.Count(query, "-") +
		strings.Count(query, "*") +
		strings.Count(query, "/") +
		strings.Count(query, "=") +
		strings.Count(query, "²") +
		strings.Count(query, "³") +
		strings.Count(query, "√") +
		strings.Count(query, "∫")
	if d.impliedMultPattern != nil {
		analysis.OperationCount += len(d.impliedMultPattern.FindAllString(queryLower, -1))
	}

	// 6. Logical Operation Counting
	analysis.LogicalOpCount = strings.Count(queryLower, " and ") +
		strings.Count(queryLower, " or ") +
		strings.Count(queryLower, " then ") +
		strings.Count(queryLower, " if ")

	// 7. Calculate Scores (0.0-1.0)

	// Symbol score: Based on density and diversity
	symbolDensity := float32(symbolCount) / float32(max(len(query), 1))
	symbolDiversity := float32(len(matchedSymbols)) / float32(max(len(d.mathSymbols), 1))
	analysis.SymbolScore = min(symbolDensity*10+symbolDiversity*0.5, 1.0)

	// Keyword score: Based on matches
	analysis.KeywordScore = min(float32(keywordCount)*0.3, 1.0)

	// Overall score: Weighted combination
	// Symbols are strong indicators (weight 0.6), keywords moderate (0.3), structure (0.1)
	structureScore := float32(0.0)
	if analysis.HasNumbers && analysis.HasVariables {
		structureScore = 0.3
	} else if analysis.HasNumbers || analysis.HasVariables {
		structureScore = 0.15
	}

	overall := analysis.SymbolScore*0.6 +
		analysis.KeywordScore*0.3 +
		structureScore*0.1

	// Heuristic boost: keyword + variable queries without numeric symbols are still math
	if analysis.HasKeywords && analysis.HasVariables && !analysis.HasNumbers && !analysis.HasSymbols {
		overall += 0.15
	}

	analysis.OverallScore = min(overall, 1.0)

	return analysis
}

// IsMathQuery returns true if the query is likely mathematical
// Uses a threshold of 0.3 for overall score (tunable)
func (d *MathDetector) IsMathQuery(query string, threshold float32) bool {
	analysis := d.Analyze(query)
	return analysis.OverallScore >= threshold
}

// Helper functions
func min(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
