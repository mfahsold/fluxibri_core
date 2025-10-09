// Package backends provides backend selection logic.
package backends

import (
	"context"
	"fmt"
	"strings"
)

// BackendSelector chooses the optimal backend for a given request.
type BackendSelector struct {
	availableBackends map[BackendType]BackendProfile
	defaultBackend    BackendType
}

// BackendProfile describes backend performance and requirements.
type BackendProfile struct {
	Name         BackendType
	Priority     int // Higher = preferred (if requirements met)
	MinGPUMemory int // GB required
	Devices      []string
	Features     BackendCapabilities

	// Performance metrics (from benchmarks)
	AvgLatencyMS     float64
	AvgThroughputTPS float64
	EnergyEfficiency float64 // Tokens per joule
}

// SelectionCriteria defines what to optimize for.
type SelectionCriteria struct {
	// QueryComplexity: 0.0-1.0 scale (simple prompt vs complex reasoning)
	QueryComplexity float64

	// RequiredFeatures lists needed capabilities
	RequiredFeatures []string // "streaming", "structured_output", "speculative_decoding"

	// HardwareConstraints
	AvailableDevices []string // "cpu", "cuda", "vulkan"
	MaxGPUMemoryGB   int

	// Performance constraints
	MaxLatencyMS   int     // Maximum acceptable latency
	MinThroughput  float64 // Minimum tokens/sec
	EnergyBudgetMJ float64 // Maximum energy in millijoules

	// Special requirements
	RequiresAirGap bool // Must use local-only backend
	VoiceMode      bool // Optimizes for low latency over throughput
}

// NewBackendSelector creates a selector with available backends.
func NewBackendSelector(profiles []BackendProfile, defaultBackend BackendType) *BackendSelector {
	available := make(map[BackendType]BackendProfile)
	for _, profile := range profiles {
		available[profile.Name] = profile
	}

	return &BackendSelector{
		availableBackends: available,
		defaultBackend:    defaultBackend,
	}
}

// SelectBackend chooses the optimal backend based on criteria.
func (s *BackendSelector) SelectBackend(ctx context.Context, criteria SelectionCriteria) (BackendType, error) {
	candidates := s.filterCandidates(criteria)

	if len(candidates) == 0 {
		return "", fmt.Errorf("no backend meets requirements: %+v", criteria)
	}

	// Score each candidate
	best := candidates[0]
	bestScore := s.scoreBackend(best, criteria)

	for _, candidate := range candidates[1:] {
		score := s.scoreBackend(candidate, criteria)
		if score > bestScore {
			best = candidate
			bestScore = score
		}
	}

	return best.Name, nil
}

// filterCandidates removes backends that don't meet hard requirements.
func (s *BackendSelector) filterCandidates(criteria SelectionCriteria) []BackendProfile {
	var candidates []BackendProfile

	for _, profile := range s.availableBackends {
		// Check hardware compatibility
		if !s.hasCompatibleDevice(profile, criteria) {
			continue
		}

		// Check GPU memory
		if profile.MinGPUMemory > criteria.MaxGPUMemoryGB {
			continue
		}

		// Check required features
		if !s.hasRequiredFeatures(profile, criteria) {
			continue
		}

		// Check air-gap requirement (only local backends)
		if criteria.RequiresAirGap && profile.Features.RequiresGPU {
			// Allow GPU backends if they're local (llama.cpp with Vulkan)
			// Exclude remote-only backends (vLLM, SGLang typically run as services)
			if profile.Name == BackendVLLM || profile.Name == BackendSGLang {
				continue
			}
		}

		// Check latency constraint
		if criteria.MaxLatencyMS > 0 && profile.AvgLatencyMS > float64(criteria.MaxLatencyMS) {
			continue
		}

		// Check throughput constraint
		if criteria.MinThroughput > 0 && profile.AvgThroughputTPS < criteria.MinThroughput {
			continue
		}

		candidates = append(candidates, profile)
	}

	return candidates
}

// hasCompatibleDevice checks if backend supports any available device.
func (s *BackendSelector) hasCompatibleDevice(profile BackendProfile, criteria SelectionCriteria) bool {
	for _, available := range criteria.AvailableDevices {
		for _, supported := range profile.Devices {
			if strings.EqualFold(available, supported) {
				return true
			}
		}
	}
	return false
}

// hasRequiredFeatures checks if backend supports all required features.
func (s *BackendSelector) hasRequiredFeatures(profile BackendProfile, criteria SelectionCriteria) bool {
	for _, required := range criteria.RequiredFeatures {
		switch required {
		case "streaming":
			if !profile.Features.SupportsStreaming {
				return false
			}
		case "structured_output":
			if !profile.Features.SupportsStructuredOutput {
				return false
			}
		case "batching":
			if !profile.Features.SupportsBatching {
				return false
			}
		case "speculative_decoding":
			if !profile.Features.SupportsSpeculativeDecoding {
				return false
			}
		case "tensor_parallel":
			if !profile.Features.SupportsTensorParallelism {
				return false
			}
		}
	}
	return true
}

// scoreBackend calculates a score for ranking backends.
func (s *BackendSelector) scoreBackend(profile BackendProfile, criteria SelectionCriteria) float64 {
	score := float64(profile.Priority) * 10.0 // Base priority

	// Optimize for voice mode (latency > throughput)
	if criteria.VoiceMode {
		// Lower latency = higher score
		if profile.AvgLatencyMS > 0 {
			score += 100.0 / profile.AvgLatencyMS
		}
	} else {
		// Higher throughput = higher score
		score += profile.AvgThroughputTPS / 10.0
	}

	// Energy efficiency bonus
	if criteria.EnergyBudgetMJ > 0 && profile.EnergyEfficiency > 0 {
		score += profile.EnergyEfficiency * 5.0
	}

	// Complexity matching: complex queries benefit from advanced backends
	if criteria.QueryComplexity > 0.7 {
		// Favor vLLM/SGLang for complex queries
		if profile.Name == BackendVLLM || profile.Name == BackendSGLang {
			score += 20.0
		}
	} else if criteria.QueryComplexity < 0.3 {
		// Favor lightweight backends for simple queries
		if profile.Name == BackendLlamaCpp || profile.Name == BackendBitnet {
			score += 15.0
		}
	}

	return score
}

// DefaultProfiles returns standard backend profiles with benchmarked metrics.
func DefaultProfiles() []BackendProfile {
	return []BackendProfile{
		{
			Name:             BackendLlamaCpp,
			Priority:         5, // Medium priority (baseline)
			MinGPUMemory:     0, // Can run CPU-only
			Devices:          []string{"cpu", "cuda", "vulkan", "opencl", "metal"},
			AvgLatencyMS:     50,
			AvgThroughputTPS: 35, // RTX 4090 baseline from benchmarks
			EnergyEfficiency: 7.0,
			Features: BackendCapabilities{
				SupportsStreaming:           true,
				SupportsStructuredOutput:    false,
				SupportsBatching:            true,
				SupportsSpeculativeDecoding: true,
				SupportsTensorParallelism:   false,
				RequiresGPU:                 false,
				SupportedDevices:            []string{"cpu", "cuda", "vulkan", "opencl", "metal"},
				MaxContextSize:              128000,
			},
		},
		{
			Name:             BackendVLLM,
			Priority:         10, // High priority (best performance)
			MinGPUMemory:     8,  // Requires decent GPU
			Devices:          []string{"cuda"},
			AvgLatencyMS:     35,  // 29-69% faster per research
			AvgThroughputTPS: 60,  // RTX 4090 from benchmarks
			EnergyEfficiency: 5.5, // Slightly less efficient due to GPU overhead
			Features: BackendCapabilities{
				SupportsStreaming:           true,
				SupportsStructuredOutput:    true,
				SupportsBatching:            true,
				SupportsSpeculativeDecoding: true,
				SupportsTensorParallelism:   true,
				RequiresGPU:                 true,
				SupportedDevices:            []string{"cuda"},
				MaxContextSize:              128000,
			},
		},
		{
			Name:             BackendSGLang,
			Priority:         9, // High priority for structured outputs
			MinGPUMemory:     8,
			Devices:          []string{"cuda"},
			AvgLatencyMS:     30,  // 3.7× latency reduction per research
			AvgThroughputTPS: 224, // 6.4× throughput from research
			EnergyEfficiency: 6.0,
			Features: BackendCapabilities{
				SupportsStreaming:           true,
				SupportsStructuredOutput:    true, // Best in class
				SupportsBatching:            true,
				SupportsSpeculativeDecoding: false,
				SupportsTensorParallelism:   true,
				RequiresGPU:                 true,
				SupportedDevices:            []string{"cuda"},
				MaxContextSize:              128000,
			},
		},
		{
			Name:             BackendPowerInfer,
			Priority:         7, // Good for consumer GPUs
			MinGPUMemory:     4, // Hybrid CPU-GPU
			Devices:          []string{"cuda", "vulkan"},
			AvgLatencyMS:     45,
			AvgThroughputTPS: 75,  // 11.69× vs llama.cpp baseline
			EnergyEfficiency: 8.0, // Good hybrid efficiency
			Features: BackendCapabilities{
				SupportsStreaming:           true,
				SupportsStructuredOutput:    false,
				SupportsBatching:            false,
				SupportsSpeculativeDecoding: false,
				SupportsTensorParallelism:   false,
				RequiresGPU:                 false,
				SupportedDevices:            []string{"cuda", "vulkan"},
				MaxContextSize:              32000,
			},
		},
		{
			Name:             BackendBitnet,
			Priority:         6, // Niche use case
			MinGPUMemory:     0, // CPU-only
			Devices:          []string{"cpu"},
			AvgLatencyMS:     80,
			AvgThroughputTPS: 25,   // 6.25× vs full precision
			EnergyEfficiency: 12.0, // Best energy efficiency
			Features: BackendCapabilities{
				SupportsStreaming:           true,
				SupportsStructuredOutput:    false,
				SupportsBatching:            false,
				SupportsSpeculativeDecoding: false,
				SupportsTensorParallelism:   false,
				RequiresGPU:                 false,
				SupportedDevices:            []string{"cpu"},
				MaxContextSize:              8000, // Limited to Bitnet models
			},
		},
	}
}
