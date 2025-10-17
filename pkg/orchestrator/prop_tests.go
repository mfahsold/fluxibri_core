package orchestrator

import (
	"strings"
	"testing"

	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// TestQueryComplexityProperties tests property-based invariants for query complexity evaluation.
// This complements table-driven tests by systematically exploring edge cases and invariants
// that are difficult to cover manually.
//
// Generated properties:
//   - Complexity scores are always bounded [0.0, 1.0]
//   - Increasing complexity characteristics never decrease complexity score
//   - Queries don't have infinite loops or panics
func TestQueryComplexityProperties(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100

	properties := gopter.NewProperties(parameters)

	// Property 1: Complexity score is bounded between 0.0 and 1.0
	properties.Property("complexity score is bounded", prop.ForAll(
		func(query string, contextCount int) bool {
			// Constrain inputs to reasonable ranges
			if len(query) > 1000 {
				query = query[:1000] // limit query length
			}
			if contextCount < 0 {
				contextCount = 0
			}
			if contextCount > 100 {
				contextCount = 100
			}

			score := evaluateQueryComplexity(query, contextCount)
			return score >= 0.0 && score <= 1.0
		},
		gen.AlphaString(),
		gen.IntRange(0, 100),
	))

	// Property 2: Non-empty queries always have some complexity
	properties.Property("non-empty queries have complexity", prop.ForAll(
		func(query string) bool {
			if len(strings.TrimSpace(query)) == 0 {
				return true // skip empty queries
			}
			score := evaluateQueryComplexity(query, 0)
			return score > 0.0
		},
		gen.AlphaString(),
	))

	// Property 3: Adding context never increases complexity
	properties.Property("context never increases complexity", prop.ForAll(
		func(query string) bool {
			score1 := evaluateQueryComplexity(query, 0)
			score2 := evaluateQueryComplexity(query, 5)
			return score1 >= score2 // complexity can only stay the same or decrease
		},
		gen.AlphaString(),
	))

	// Property 4: Special keywords appropriately affect complexity
	properties.Property("special keywords increase complexity", prop.ForAll(
		func(baseQuery string) bool {
			complexKeywords := []string{"explain", "analyze", "compare", "create", "write", "design"}

			// Generate a keyword-augmented query
			if len(baseQuery) < 50 {
				var keywords []string
				for _, kw := range complexKeywords {
					if len(keywords) >= 2 { // limit to 2 keywords
						break
					}
					keywords = append(keywords, kw+" "+baseQuery)
					break // just add one for simplicity
				}
				if len(keywords) > 0 {
					keywordedQuery := keywords[0]
					baseScore := evaluateQueryComplexity(baseQuery, 0)
					keywordedScore := evaluateQueryComplexity(keywordedQuery, 0)
					return keywordedScore >= baseScore // complexity should not decrease with keywords
				}
			}
			return true // skip property if we can't generate suitable data
		},
		gen.AlphaString(),
	))

	// Property 5: Function should not panic on any reasonable inputs
	properties.Property("no panics on reasonable inputs", prop.ForAll(
		func(query string, contextCount int) (result bool) {
			defer func() {
				if r := recover(); r != nil {
					result = false // panic occurred
				} else {
					result = true // no panic
				}
			}()

			// Constrain inputs for safety
			if len(query) > 1000 {
				query = query[:1000]
			}
			if contextCount < -10 || contextCount > 100 {
				contextCount = 0 // reset unreasonable values
			}

			_ = evaluateQueryComplexity(query, contextCount)
			return true // reached here means no panic
		},
		gen.AlphaString(),
		gen.IntRange(-10, 100),
	))

	properties.TestingRun(t)
}
