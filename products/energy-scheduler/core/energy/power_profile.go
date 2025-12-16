
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"fmt"
	"sync"
)

// PowerProfile defines power consumption characteristics of a backend
type PowerProfile struct {
	BackendName     string  // "ollama-micro", "ollama-gpu", etc.
	HardwareType    string  // "cpu", "gpu", "npu"
	IdlePowerW      float64 // Watts when idle (baseline power draw)
	PerTokenPowerW  float64 // Watts per output token generated
	PerPromptTokenW float64 // Watts per input prompt token processed
	BaseLatencyMs   int64   // Base latency in milliseconds (TTFT - Time To First Token)
	ThroughputTPS   float64 // Tokens per second (generation speed)
	MaxConcurrent   int     // Maximum concurrent requests supported
}

// EstimatePowerConsumption calculates estimated Watt-seconds for a query
//
// Formula:
//
//	Power = PromptPower + GenerationPower + LatencyOverhead
//	PromptPower = promptTokens × PerPromptTokenW
//	GenerationPower = maxTokens × PerTokenPowerW
//	LatencyOverhead = (BaseLatencyMs / 1000) × IdlePowerW
//
// Returns: Total Watt-seconds (energy consumed)
func (p *PowerProfile) EstimatePowerConsumption(promptTokens, maxTokens int) float64 {
	// Power for processing prompt (prefill phase)
	promptPower := float64(promptTokens) * p.PerPromptTokenW

	// Power for generating tokens (decode phase)
	generationPower := float64(maxTokens) * p.PerTokenPowerW

	// Overhead: idle power during initial latency
	latencyOverheadSeconds := float64(p.BaseLatencyMs) / 1000.0
	latencyPower := latencyOverheadSeconds * p.IdlePowerW

	totalWattSeconds := promptPower + generationPower + latencyPower
	return totalWattSeconds
}

// EstimateLatencyMs estimates total latency for a query
func (p *PowerProfile) EstimateLatencyMs(promptTokens, maxTokens int) int64 {
	// TTFT (Time To First Token) - prompt processing
	ttft := p.BaseLatencyMs

	// Decode time: maxTokens / throughput
	decodeTimeMs := int64(float64(maxTokens) / p.ThroughputTPS * 1000.0)

	return ttft + decodeTimeMs
}

// PowerProfileRegistry manages backend power profiles
type PowerProfileRegistry struct {
	mu       sync.RWMutex
	profiles map[string]PowerProfile
}

// NewPowerProfileRegistry creates a new registry with default profiles
func NewPowerProfileRegistry() *PowerProfileRegistry {
	registry := &PowerProfileRegistry{
		profiles: make(map[string]PowerProfile),
	}

	// Load default profiles
	for name, profile := range DefaultPowerProfiles {
		registry.profiles[name] = profile
	}

	return registry
}

// GetProfile retrieves a power profile by name
func (r *PowerProfileRegistry) GetProfile(name string) (PowerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	profile, exists := r.profiles[name]
	if !exists {
		return PowerProfile{}, fmt.Errorf("power profile %q not found", name)
	}

	return profile, nil
}

// RegisterProfile adds or updates a power profile
func (r *PowerProfileRegistry) RegisterProfile(profile PowerProfile) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.profiles[profile.BackendName] = profile
}

// ListProfiles returns all registered profiles
func (r *PowerProfileRegistry) ListProfiles() []PowerProfile {
	r.mu.RLock()
	defer r.mu.RUnlock()

	profiles := make([]PowerProfile, 0, len(r.profiles))
	for _, p := range r.profiles {
		profiles = append(profiles, p)
	}

	return profiles
}

// DefaultPowerProfiles contains measured/estimated power characteristics for the
// currently supported backends (Ollama CPU/GPU tiers).
// Values are based on:
//   - Ollama CPU: i7-7500U measurements (2 cores, 15W TDP) for tiny/small models
//   - Ollama GPU: mid-range RTX class (250W TDP) for larger models
var DefaultPowerProfiles = map[string]PowerProfile{
	// Eco Tier: Ollama on CPU (micro models)
	"ollama-micro": {
		BackendName:     "ollama-micro",
		HardwareType:    "cpu",
		IdlePowerW:      8.0,  // Low power CPU idle
		PerTokenPowerW:  0.05, // 50mW per token (very efficient)
		PerPromptTokenW: 0.02, // 20mW per prompt token
		BaseLatencyMs:   300,  // 300ms TTFT for tiny models
		ThroughputTPS:   30,   // 30 tokens/sec (qwen2.5:0.5b on CPU)
		MaxConcurrent:   1,    // Single-threaded CPU inference
	},

	// Balanced Tier: Ollama on CPU (small models)
	"ollama-small": {
		BackendName:     "ollama-small",
		HardwareType:    "cpu",
		IdlePowerW:      15.0, // Higher CPU utilization
		PerTokenPowerW:  0.08, // 80mW per token
		PerPromptTokenW: 0.03, // 30mW per prompt token
		BaseLatencyMs:   600,  // 600ms TTFT for 7B Q4 models
		ThroughputTPS:   20,   // 20 tokens/sec (slower but accurate)
		MaxConcurrent:   1,    // CPU limitation
	},

	// Performance Tier: Ollama on GPU (larger models)
	"ollama-gpu": {
		BackendName:     "ollama-gpu",
		HardwareType:    "gpu",
		IdlePowerW:      90.0, // GPU idle power (mid-range RTX at ~25% util)
		PerTokenPowerW:  0.35, // 350mW per token (high throughput)
		PerPromptTokenW: 0.20, // 200mW per prompt token
		BaseLatencyMs:   120,  // 120ms TTFT (GPU initialization/batching)
		ThroughputTPS:   120,  // 120 tokens/sec (GPU batching)
		MaxConcurrent:   6,    // Parallel batch processing
	},
}

// GlobalPowerProfileRegistry is the singleton registry
var GlobalPowerProfileRegistry *PowerProfileRegistry

// InitGlobalPowerProfileRegistry initializes the global registry
func InitGlobalPowerProfileRegistry() {
	if GlobalPowerProfileRegistry == nil {
		GlobalPowerProfileRegistry = NewPowerProfileRegistry()
	}
}
