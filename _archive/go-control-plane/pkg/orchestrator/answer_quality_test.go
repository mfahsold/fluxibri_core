package orchestrator

import (
	"math"
	"testing"
)

func TestAssessAnswerQuality(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		answer     string
		query      string
		queryType  string
		assertions func(t *testing.T, metrics AnswerQualityMetrics)
	}{
		{
			name:      "EmptyAnswerReturnsZeroMultiplier",
			answer:    "",
			query:     "Explain how Redis persistence works",
			queryType: "factual",
			assertions: func(t *testing.T, metrics AnswerQualityMetrics) {
				if metrics.FinalMultiplier != 0 {
					t.Fatalf("expected final multiplier 0 for empty answer, got %.2f", metrics.FinalMultiplier)
				}
			},
		},
		{
			name:      "ShortFactualAnswerIsClampedAtFloor",
			answer:    "Paris.",
			query:     "What is the capital of France?",
			queryType: "factual",
			assertions: func(t *testing.T, metrics AnswerQualityMetrics) {
				if diff := math.Abs(metrics.LengthScore - 0.5); diff > 0.0001 {
					t.Fatalf("expected length score 0.5 for very short answer, got %.2f", metrics.LengthScore)
				}
				if metrics.FinalMultiplier != 0.5 {
					t.Fatalf("expected final multiplier to be clamped at 0.5, got %.2f", metrics.FinalMultiplier)
				}
			},
		},
		{
			name: "StructuredAnswerBoostsQualityScores",
			answer: "Redis persistence combines snapshots and append-only logs to keep data safe.\n\n" +
				"Key characteristics:\n" +
				"- RDB snapshots capture the entire dataset on an interval.\n" +
				"- AOF logs append every write for fine-grained durability.\n" +
				"- Hybrid persistence replays the AOF on top of the latest snapshot for faster restarts.\n\n" +
				"For example, enabling both RDB and AOF gives you fast restarts with minimal data loss.",
			query:     "Explain Redis persistence mechanisms and give an example",
			queryType: "definition",
			assertions: func(t *testing.T, metrics AnswerQualityMetrics) {
				if !metrics.HasMultipleParagraphs {
					t.Fatalf("expected structured answer to have multiple paragraphs")
				}
				if !metrics.HasListStructure {
					t.Fatalf("expected structured answer to detect list structure")
				}
				if !metrics.HasExamples {
					t.Fatalf("expected structured answer to detect example usage")
				}
				if metrics.QueryTermTotal == 0 || metrics.QueryTermMatchCount != metrics.QueryTermTotal {
					t.Fatalf("expected all key query terms to be matched (matched=%d total=%d)", metrics.QueryTermMatchCount, metrics.QueryTermTotal)
				}
				if metrics.FinalMultiplier <= 1.0 || metrics.FinalMultiplier > 1.3 {
					t.Fatalf("expected final multiplier boosted into (1.0, 1.3], got %.2f", metrics.FinalMultiplier)
				}
			},
		},
		{
			name:      "HedgingReducesConfidence",
			answer:    "I'm not sure, but maybe the latency spike came from the networking layer. It's hard to say without logs.",
			query:     "Why did the service experience a latency spike?",
			queryType: "reasoning",
			assertions: func(t *testing.T, metrics AnswerQualityMetrics) {
				if metrics.HedgeWordCount == 0 {
					t.Fatalf("expected hedge words to be detected")
				}
				if metrics.UncertaintyPenalty >= 1.0 {
					t.Fatalf("expected uncertainty penalty to reduce the multiplier, got %.2f", metrics.UncertaintyPenalty)
				}
				if metrics.FinalMultiplier >= 1.0 {
					t.Fatalf("expected final multiplier to stay below 1 due to uncertainty, got %.2f", metrics.FinalMultiplier)
				}
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			metrics := AssessAnswerQuality(tt.answer, tt.query, tt.queryType, len(tt.answer))
			tt.assertions(t, metrics)
		})
	}
}
