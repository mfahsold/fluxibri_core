// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package backend_adapter provides a factory for creating backend adapters.
package backend_adapter

import (
	"fmt"
)

// DefaultFactory is the default backend adapter factory.
var DefaultFactory = &Factory{}

// Factory creates backend adapters based on type.
type Factory struct{}

// CreateAdapter instantiates a backend adapter based on config.
func (f *Factory) CreateAdapter(config BackendConfig) (BackendAdapter, error) {
	switch config.Type {
	case "llama.cpp", "llamacpp":
		// NOTE: llama.cpp adapter has proto dependencies, excluded during integration tests
		// Will be refactored in TODO #10
		return nil, fmt.Errorf("llama.cpp adapter temporarily disabled (needs refactoring)")
	case "vllm":
		return NewVLLMAdapter(config)
	case "sglang":
		return nil, fmt.Errorf("SGLang adapter not yet implemented (Phase 3)")
	case "powerinfer":
		return nil, fmt.Errorf("PowerInfer adapter not yet implemented (Phase 4)")
	case "tokasaurus":
		return nil, fmt.Errorf("Tokasaurus adapter not yet implemented (Phase 4)")
	case "bitnet", "bitnetcpp":
		return nil, fmt.Errorf("Bitnet.cpp adapter not yet implemented (Phase 4)")
	default:
		return nil, fmt.Errorf("unknown backend type: %s", config.Type)
	}
}

// SupportedTypes returns all supported backend types.
func (f *Factory) SupportedTypes() []string {
	return []string{
		"llama.cpp",
		"vllm",
		"sglang",
		"powerinfer",
		"tokasaurus",
		"bitnet",
	}
}

// NewBackendAdapter creates a backend adapter with simple type and endpoint parameters.
// This is a convenience function for testing.
func NewBackendAdapter(backendType, endpoint string) (BackendAdapter, error) {
	config := BackendConfig{
		Type:     backendType,
		Endpoint: endpoint,
	}
	return DefaultFactory.CreateAdapter(config)
}
