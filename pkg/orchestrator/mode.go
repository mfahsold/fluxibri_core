// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import "github.com/spf13/viper"

// InferenceMode determines which backend to use for LLM inference
type InferenceMode int

const (
	// ModeHTTPBackend uses direct HTTP calls to Ollama/vLLM backends
	// This is the legacy mode for backward compatibility
	ModeHTTPBackend InferenceMode = iota

	// ModeLLMD uses llm-d Gateway API with tier-based routing
	// This is the production mode with intelligent model selection
	ModeLLMD
)

// String returns the string representation of the InferenceMode
func (m InferenceMode) String() string {
	switch m {
	case ModeHTTPBackend:
		return "http-backend"
	case ModeLLMD:
		return "llm-d"
	default:
		return "unknown"
	}
}

// SelectMode determines which inference mode to use based on configuration
//
// Priority:
//  1. LLMD_ENABLED=true → ModeLLMD
//  2. LLMD_ENABLED=false → ModeHTTPBackend
//  3. LLMD_GATEWAY_URL set → ModeLLMD (auto-enable)
//  4. Default → ModeHTTPBackend (backward compatibility)
//
// Example:
//
//	mode := SelectMode()
//	if mode == ModeLLMD {
//	    // Use llm-d Gateway
//	}
func SelectMode() InferenceMode {
	// Explicit enable flag takes precedence
	if viper.GetBool("LLMD_ENABLED") {
		return ModeLLMD
	}

	// Auto-enable if Gateway URL is configured
	if viper.GetString("LLMD_GATEWAY_URL") != "" {
		return ModeLLMD
	}

	// Default to HTTP backends for backward compatibility
	return ModeHTTPBackend
}
