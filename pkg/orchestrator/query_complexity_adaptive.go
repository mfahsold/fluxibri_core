//go:build deprecated_llmd_api

// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"math"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

// AdaptiveComplexityProcessor implements threshold-based complexity analysis
// Similar to AdaptiveThreshold from Phase 3.3, this uses EMA smoothing for classification decisions
type AdaptiveComplexityProcessor struct {
	// Configuration from archived Phase 3 work
	floor     float32 // Minimum complexity threshold
	scale     float32 // Stddev multiplier for dynamic adjustments
	alpha     float32 // EMA smoothing factor
	current   float32 // Current adaptive threshold
	threshold float32 // Final classification threshold
}

// NewAdaptiveComplexityProcessor creates an adaptive processor with parameters
// inspired by the AdaptiveThreshold pattern from Phase 3.4
func NewAdaptiveComplexityProcessor() *AdaptiveComplexityProcessor {
	return &AdaptiveComplexityProcessor{
		floor:     0.1, // Minimum sensitivity threshold
		scale:     1.5, // Dynamic adjustment multiplier
		alpha:     0.3, // EMA smoothing factor
		current:   config.ComplexityBaseThreshold(),
		threshold: config.ComplexityBaseThreshold(),
	}
}

// ProcessWithHistory adapts complexity classification based on recent patterns
// This implements the "rate limiting" and "EMA smoothing" from archived Phase 3 work
func (a *AdaptiveComplexityProcessor) ProcessWithHistory(
	query string,
	contextCount int,
	recentPatterns []QueryComplexity,
) QueryComplexity {

	// Get base classification (existing logic)
	base := evaluateQueryComplexity(query, contextCount)

	// Apply adaptive adjustments based on recent history
	if len(recentPatterns) > 0 {
		// Compute recent pattern statistics
		confidenceDistribution := a.computePatternConfidence(recentPatterns)

		// Apply smoothing similar to AdaptiveThreshold.Update() from Phase 3.4
		adaptiveFactor := a.updateAdaptiveThreshold(confidenceDistribution)

		// Rate limit changes (from Phase 3.4): max 35% change per update
		maxChange := math.Max(float64(a.current)*0.35, 0.02)
		delta := float64(adaptiveFactor) - float64(a.current)

		if math.Abs(delta) > maxChange {
			if delta > 0 {
				adaptiveFactor = a.current + float32(maxChange)
			} else {
				adaptiveFactor = a.current - float32(maxChange)
			}
		}

		// Apply adaptive adjustment
		if adaptiveFactor > a.threshold {
			// Trend toward higher complexity
			switch base {
			case ComplexitySimple:
				if adaptiveFactor > a.threshold*1.5 {
					return ComplexityMedium
				}
			case ComplexityMedium:
				if adaptiveFactor > a.threshold*1.3 {
					return ComplexityComplex
				}
			default:
				// Stay at Complex
			}
		}
	}

	return base
}

// computePatternConfidence computes distribution metrics from recent patterns
// Similar to statistical computation in Phase 3.4 AdaptiveThreshold.Update()
func (a *AdaptiveComplexityProcessor) computePatternConfidence(patterns []QueryComplexity) []float32 {
	if len(patterns) == 0 {
		return []float32{0.5}
	}

	// Convert to numeric scores (Simple=0.3, Medium=0.6, Complex=0.9)
	scores := make([]float32, len(patterns))
	for i, pattern := range patterns {
		switch pattern {
		case ComplexitySimple:
			scores[i] = 0.3
		case ComplexityMedium:
			scores[i] = 0.6
		case ComplexityComplex:
			scores[i] = 0.9
		}
	}

	// Return as slice for statistical analysis
	return scores
}

// updateAdaptiveThreshold applies EMA smoothing (from Phase 3.4)
func (a *AdaptiveComplexityProcessor) updateAdaptiveThreshold(distribution []float32) float32 {
	if len(distribution) == 0 {
		return a.current
	}

	// Compute mean (similar to Phase 3.4)
	n := float64(len(distribution))
	var sum float64
	for _, v := range distribution {
		sum += float64(v)
	}
	mean := float32(sum / n)

	// Apply EMA smoothing (1-α)×prev + α×mean
	a.current = (1-a.alpha)*a.current + a.alpha*mean

	// Clamp to reasonable range
	if a.current < a.floor {
		a.current = a.floor
	}
	if a.current > 0.95 {
		a.current = 0.95
	}

	return a.current
}

// ComplexityPlanner provides planning decisions for query routing
// This implements the Planner pattern from Phase 3.4 but adapted for complexity analysis
type ComplexityPlanner struct {
	autoEscalate bool
	multiplier   int
	mode         string // "strict", "adaptive", "permissive"
	strict       float32
	permissive   float32
	simple       float32
	medium       float32
	complex      float32
}

// NewComplexityPlanner creates a planner for complexity-based routing decisions
func NewComplexityPlanner() *ComplexityPlanner {
	mode := config.ComplexityPlannerMode()
	return &ComplexityPlanner{
		autoEscalate: true,
		multiplier:   3, // Cascade factor
		mode:         mode,
		strict:       config.ComplexityStrictThreshold(),
		permissive:   config.ComplexityPermissiveThreshold(),
		simple:       config.ComplexityTierThreshold("simple"),
		medium:       config.ComplexityTierThreshold("medium"),
		complex:      config.ComplexityTierThreshold("complex"),
	}
}

// ShouldEscalate determines if complexity warrants escalation
// Similar to Planner.ShouldUseIVF() but for complexity tiers
func (cp *ComplexityPlanner) ShouldEscalate(current QueryComplexity, confidence float32) bool {
	switch cp.mode {
	case "strict":
		return confidence < cp.strict
	case "permissive":
		return confidence < cp.permissive
	default: // "adaptive"
		switch current {
		case ComplexitySimple:
			return confidence < cp.simple
		case ComplexityMedium:
			return confidence < cp.medium
		case ComplexityComplex:
			return confidence < cp.complex
		default:
			return confidence < config.ComplexityBaseThreshold()
		}
	}
}

// CandidateTiers returns possible escalation candidates
// Similar to Planner.CandidateCount() but for tier progression
func (cp *ComplexityPlanner) CandidateTiers(current QueryComplexity) []QueryComplexity {
	switch current {
	case ComplexitySimple:
		return []QueryComplexity{ComplexityMedium, ComplexityComplex}
	case ComplexityMedium:
		return []QueryComplexity{ComplexityComplex}
	default:
		return nil
	}
}

// IdentifyReusableInsights extracts insights for future complexity improvements
// This documents reusable patterns from the Phase 3.3/3.4 work review
func (cp *ComplexityPlanner) IdentifyReusableInsights() []string {
	return []string{
		"Modular design: Extract interfaces (Planner, Refiner, AdaptiveThreshold) for testability",
		"Adaptive algorithms: Use EMA smoothing and rate limiting for stable decisions",
		"Configuration patterns: Auto-selection logic based on data size/characteristics",
		"Fallback strategies: Graceful degradation when advanced features unavailable",
		"Performance metrics: Interface segregation allows efficient Stats() methods",
		"Testing approach: Unit tests first, then integration, with comprehensive benchmarks",
		"Error handling: Consistent error propagation with core.WrapError patterns",
		"API design: Factory functions and clear configuration structs",
	}
}
