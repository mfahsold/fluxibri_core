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
	BackendName     string  // "ollama-micro", "llmd-vllm", "axera-npu", etc.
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
//   Power = PromptPower + GenerationPower + LatencyOverhead
//   PromptPower = promptTokens × PerPromptTokenW
//   GenerationPower = maxTokens × PerTokenPowerW
//   LatencyOverhead = (BaseLatencyMs / 1000) × IdlePowerW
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

// DefaultPowerProfiles contains measured/estimated power characteristics
// Values are based on:
//   - Ollama: i7-7500U CPU measurements (2 cores, 15W TDP)
//   - llm-d vLLM: NVIDIA A100 80GB GPU (400W TDP, ~30% utilization)
//   - llm-d TensorRT: NVIDIA RTX 4090 (450W TDP, optimized inference)
//   - Axera NPU: AX650A NPU measurements (8 TOPS, 10W TDP)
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

	// Eco Tier: Ollama on CPU (small models)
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

	// Performance Tier: llm-d + vLLM on GPU
	"llmd-vllm-gpu": {
		BackendName:     "llmd-vllm-gpu",
		HardwareType:    "gpu",
		IdlePowerW:      120.0, // GPU idle power (A100 at ~30% util)
		PerTokenPowerW:  0.5,   // 500mW per token (high throughput)
		PerPromptTokenW: 0.3,   // 300mW per prompt token (fast prefill)
		BaseLatencyMs:   80,    // 80ms TTFT (GPU optimized)
		ThroughputTPS:   150,   // 150 tokens/sec (vLLM batching)
		MaxConcurrent:   8,     // Parallel batch processing
	},

	// Balanced Tier: llm-d + TensorRT-LLM on GPU
	"llmd-tensorrt": {
		BackendName:     "llmd-tensorrt",
		HardwareType:    "gpu",
		IdlePowerW:      40.0, // Lower idle (TensorRT optimizations)
		PerTokenPowerW:  0.2,  // 200mW per token (efficient)
		PerPromptTokenW: 0.15, // 150mW per prompt token
		BaseLatencyMs:   120,  // 120ms TTFT (compile overhead)
		ThroughputTPS:   100,  // 100 tokens/sec (optimized kernels)
		MaxConcurrent:   4,    // TensorRT engine limitations
	},

	// Balanced Tier: Axera NPU (edge deployment)
	"axera-npu": {
		BackendName:     "axera",
		HardwareType:    "npu",
		IdlePowerW:      10.0, // Low power NPU idle
		PerTokenPowerW:  0.1,  // 100mW per token (edge-optimized)
		PerPromptTokenW: 0.05, // 50mW per prompt token
		BaseLatencyMs:   250,  // 250ms TTFT (NPU init overhead)
		ThroughputTPS:   60,   // 60 tokens/sec (int8 quantization)
		MaxConcurrent:   2,    // NPU parallel execution units
	},

	// Specialized: Coding models (higher power for accuracy)
	"ollama-coding": {
		BackendName:     "ollama-coding",
		HardwareType:    "cpu",
		IdlePowerW:      20.0, // Higher for 7B model
		PerTokenPowerW:  0.12, // 120mW per token
		PerPromptTokenW: 0.06, // 60mW per prompt token
		BaseLatencyMs:   800,  // Slower TTFT (larger model)
		ThroughputTPS:   15,   // 15 tokens/sec (precision mode)
		MaxConcurrent:   1,
	},

	// Specialized: OCR/multimodal (llava:7b)
	"ollama-ocr": {
		BackendName:     "ollama-ocr",
		HardwareType:    "cpu",
		IdlePowerW:      25.0,  // Image processing overhead
		PerTokenPowerW:  0.15,  // 150mW per token
		PerPromptTokenW: 0.08,  // 80mW per prompt token
		BaseLatencyMs:   1200,  // Slow TTFT (vision encoder)
		ThroughputTPS:   10,    // 10 tokens/sec (multimodal)
		MaxConcurrent:   1,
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
