package orchestrator

import (
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
)

// INJECTION POINT #1: Query Complexity Analyzer
// Location: pkg/orchestrator/server.go (after NewServer() function)
// Purpose: Determine optimal worker tier based on query complexity
// Complexity Score: 0.0 (simple) → 1.0 (complex)
// Tier Assignment: "micro" (<0.3), "small" (0.3-0.6), "big" (>0.6)

// selectWorkerTier determines the appropriate worker tier based on query complexity.
// This is the first injection point in the LocalAI swarm control pipeline.
//
// Scoring breakdown:
//   - Query length: 0-0.3 points
//   - Word count: 0-0.3 points
//   - Complexity flag: 0-0.4 points
//     Total: 0.0-1.0
//
// Tier mapping:
//   - score < 0.3  → "micro"  (Ollama Pico, ~4-5s latency)
//   - 0.3 ≤ score < 0.6 → "small" (LocalAI Small, ~8-10s latency)
//   - score ≥ 0.6  → "big"    (LocalAI Big, ~15-20s latency)
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
	// Measure query characteristics
	queryLength := len(query)
	wordCount := len(strings.Fields(query))

	// Calculate complexity score
	score := 0.0

	// Factor 1: Query length (max contribution: 0.3)
	// Rationale: Longer queries typically need more reasoning tokens
	if queryLength > 500 {
		score += 0.3
	} else if queryLength > 200 {
		score += 0.15
	}

	// Factor 2: Word count (max contribution: 0.3)
	// Rationale: More words often indicate more complex reasoning needed
	if wordCount > 30 {
		score += 0.3
	} else if wordCount > 15 {
		score += 0.15
	}

	// Factor 3: Explicit complexity flag from analyzer (max contribution: 0.4)
	// Rationale: The parallel orchestrator's analyzeQueryComplexity() already
	// determined if this is a complex decomposable query
	if isComplex {
		score += 0.4
	}

	// Determine tier based on complexity score
	var tier string
	if score < 0.3 {
		tier = "micro"
	} else if score < 0.6 {
		tier = "small"
	} else {
		tier = "big"
	}

	// Record metrics and logging
	tierSelectionCounter.WithLabelValues(tier).Inc()
	tierSelectionHistogram.WithLabelValues(tier).Observe(score)

	s.logger.Debugw("[TIER_SELECTION] Query analyzed",
		zap.String("tier", tier),
		zap.Float64("complexity_score", score),
		zap.Int("query_length", queryLength),
		zap.Int("word_count", wordCount),
		zap.Bool("is_complex", isComplex),
	)

	return tier
}

// Prometheus metrics for tier selection injection point
var (
	// tierSelectionCounter tracks how many queries are routed to each tier
	tierSelectionCounter = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_tier_selections_total",
			Help: "Total number of tier selections by tier",
		},
		[]string{"tier"},
	)

	// tierSelectionHistogram tracks the distribution of complexity scores per tier
	tierSelectionHistogram = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_tier_complexity_score",
			Help:    "Distribution of complexity scores for each tier",
			Buckets: []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0},
		},
		[]string{"tier"},
	)
)

// init registers metrics with Prometheus
func init() {
	prometheus.MustRegister(tierSelectionCounter)
	prometheus.MustRegister(tierSelectionHistogram)
}

// Integration point: Add this to executeParallelOrchestration() after analyzeQueryComplexity()
// ============================================================================
//
// In pkg/orchestrator/parallel_orchestrator.go around line 166:
//
// func (s *Server) executeParallelOrchestration(ctx context.Context, query string,
//     jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
//
//     startTime := time.Now()
//
//     // Existing code: Analyze query
//     isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)
//
//     // *** INJECTION POINT #1: NEW CODE BELOW ***
//     selectedTier := s.selectWorkerTier(query, isComplex)
//     ctx = context.WithValue(ctx, contextKeySelectedTier, selectedTier)
//     // *** INJECTION POINT #1: NEW CODE ABOVE ***
//
//     s.logger.Infow("[PARALLEL_ORCHESTRATION]",
//         zap.String("selected_tier", selectedTier),
//         ...existing fields...
//     )
//
// ============================================================================

// Context key constant for passing tier selection through execution pipeline
const (
	contextKeySelectedTier = "selected_tier"
)

// Example: How to retrieve tier from context downstream
//
// func (s *Server) selectWorkerForQuery(ctx context.Context, query string) (*WorkerInfo, error) {
//     tier := ctx.Value(contextKeySelectedTier).(string)
//
//     // Now use tier to select appropriate worker
//     switch tier {
//     case "micro":
//         return s.selectOllamaMicroWorker()
//     case "small":
//         return s.selectLocalAISmallWorker()
//     case "big":
//         return s.selectLocalAIBigWorker()
//     }
// }

// Testing template: Unit tests for selectWorkerTier()
// ============================================================================
//
// File: pkg/orchestrator/tier_selection_test.go
//
// package orchestrator_test
//
// import (
//     "testing"
//     "github.com/stretchr/testify/assert"
// )
//
// func TestSelectWorkerTier_SimpleQuery(t *testing.T) {
//     server := &Server{logger: zaptest.NewLogger(t).Sugar()}
//     query := "What is 2+2?"
//     tier := server.selectWorkerTier(query, false)
//     assert.Equal(t, "micro", tier)
// }
//
// func TestSelectWorkerTier_MediumQuery(t *testing.T) {
//     server := &Server{logger: zaptest.NewLogger(t).Sugar()}
//     query := "Explain how machine learning transformers work in detail with examples"
//     tier := server.selectWorkerTier(query, false)
//     assert.Equal(t, "small", tier)
// }
//
// func TestSelectWorkerTier_ComplexQuery(t *testing.T) {
//     server := &Server{logger: zaptest.NewLogger(t).Sugar()}
//     query := "Design a comprehensive system for real-time multi-modal sentiment analysis " +
//         "that combines text, audio, and visual inputs, with consideration for edge deployment " +
//         "constraints and privacy requirements."
//     tier := server.selectWorkerTier(query, true) // isComplex=true
//     assert.Equal(t, "big", tier)
// }
//
// func TestSelectWorkerTier_ScoreCalculation(t *testing.T) {
//     server := &Server{logger: zaptest.NewLogger(t).Sugar()}
//
//     testCases := []struct {
//         query      string
//         isComplex  bool
//         expectedTier string
//         description string
//     }{
//         {"Hi", false, "micro", "minimal query"},
//         {"What is AI?", false, "micro", "simple question"},
//         {"Explain AI" + strings.Repeat(" with details", 10), false, "small", "medium length"},
//         {strings.Repeat("word ", 35), true, "big", "long + complex flag"},
//     }
//
//     for _, tc := range testCases {
//         t.Run(tc.description, func(t *testing.T) {
//             tier := server.selectWorkerTier(tc.query, tc.isComplex)
//             assert.Equal(t, tc.expectedTier, tier)
//         })
//     }
// }
//
// ============================================================================

// Configuration template for .env.example
// ============================================================================
//
// Add to .env.example:
//
// # === TIER SELECTION CONFIGURATION ===
//
// # Query complexity thresholds for tier selection
// TIER_MICRO_MAX_LENGTH=200       # Max query length for micro tier (chars)
// TIER_SMALL_MAX_LENGTH=500       # Max query length for small tier (chars)
// TIER_MICRO_MAX_WORDS=15         # Max word count for micro tier
// TIER_SMALL_MAX_WORDS=30         # Max word count for small tier
//
// # Tier performance profiles (SLAs in milliseconds)
// TIER_MICRO_LATENCY_SLA=5000     # Target: 5 seconds
// TIER_SMALL_LATENCY_SLA=10000    # Target: 10 seconds
// TIER_BIG_LATENCY_SLA=20000      # Target: 20 seconds
//
// # Tier backend preferences
// TIER_MICRO_BACKEND=ollama       # Use Ollama for micro queries
// TIER_SMALL_BACKEND=localai      # Use LocalAI for small queries
// TIER_BIG_BACKEND=localai        # Use LocalAI for big queries
//
// ============================================================================

// Integration with pkg/config/config.go - Add these defaults:
// ============================================================================
//
// func init() {
//     // Tier selection thresholds
//     viper.SetDefault("TIER_MICRO_MAX_LENGTH", 200)
//     viper.SetDefault("TIER_SMALL_MAX_LENGTH", 500)
//     viper.SetDefault("TIER_MICRO_MAX_WORDS", 15)
//     viper.SetDefault("TIER_SMALL_MAX_WORDS", 30)
//
//     // Tier latency SLAs
//     viper.SetDefault("TIER_MICRO_LATENCY_SLA", 5000)
//     viper.SetDefault("TIER_SMALL_LATENCY_SLA", 10000)
//     viper.SetDefault("TIER_BIG_LATENCY_SLA", 20000)
//
//     // Tier backend assignments
//     viper.SetDefault("TIER_MICRO_BACKEND", "ollama")
//     viper.SetDefault("TIER_SMALL_BACKEND", "localai")
//     viper.SetDefault("TIER_BIG_BACKEND", "localai")
//
//     // Bind environment variables
//     viper.BindEnv("TIER_MICRO_MAX_LENGTH")
//     viper.BindEnv("TIER_SMALL_MAX_LENGTH")
//     viper.BindEnv("TIER_MICRO_MAX_WORDS")
//     viper.BindEnv("TIER_SMALL_MAX_WORDS")
//     viper.BindEnv("TIER_MICRO_LATENCY_SLA")
//     viper.BindEnv("TIER_SMALL_LATENCY_SLA")
//     viper.BindEnv("TIER_BIG_LATENCY_SLA")
//     viper.BindEnv("TIER_MICRO_BACKEND")
//     viper.BindEnv("TIER_SMALL_BACKEND")
//     viper.BindEnv("TIER_BIG_BACKEND")
// }
//
// // Helper functions in config package
// func TierMicroMaxLength() int { return viper.GetInt("TIER_MICRO_MAX_LENGTH") }
// func TierSmallMaxLength() int { return viper.GetInt("TIER_SMALL_MAX_LENGTH") }
// func TierMicroMaxWords() int { return viper.GetInt("TIER_MICRO_MAX_WORDS") }
// func TierSmallMaxWords() int { return viper.GetInt("TIER_SMALL_MAX_WORDS") }
// func TierMicroLatencySLA() int { return viper.GetInt("TIER_MICRO_LATENCY_SLA") }
// func TierSmallLatencySLA() int { return viper.GetInt("TIER_SMALL_LATENCY_SLA") }
// func TierBigLatencySLA() int { return viper.GetInt("TIER_BIG_LATENCY_SLA") }
// func TierMicroBackend() string { return viper.GetString("TIER_MICRO_BACKEND") }
// func TierSmallBackend() string { return viper.GetString("TIER_SMALL_BACKEND") }
// func TierBigBackend() string { return viper.GetString("TIER_BIG_BACKEND") }
//
// ============================================================================

// How to use configuration in selectWorkerTier():
// ============================================================================
//
// func (s *Server) selectWorkerTier(query string, isComplex bool) string {
//     queryLength := len(query)
//     wordCount := len(strings.Fields(query))
//
//     // Load configuration thresholds
//     microMaxLength := config.TierMicroMaxLength()
//     smallMaxLength := config.TierSmallMaxLength()
//     microMaxWords := config.TierMicroMaxWords()
//     smallMaxWords := config.TierSmallMaxWords()
//
//     score := 0.0
//
//     // Apply dynamic thresholds from configuration
//     if queryLength > smallMaxLength {
//         score += 0.3
//     } else if queryLength > microMaxLength {
//         score += 0.15
//     }
//
//     if wordCount > smallMaxWords {
//         score += 0.3
//     } else if wordCount > microMaxWords {
//         score += 0.15
//     }
//
//     if isComplex {
//         score += 0.4
//     }
//
//     // Rest of tier selection logic...
// }
//
// ============================================================================
