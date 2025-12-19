// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backends

import (
	"context"
	"strings"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

// ServiceAdapter wraps a Backend to implement the legacy llm_service.Service interface.
// This allows gradual migration from the old llm_service.Service to the new backends.Backend.
type ServiceAdapter struct {
	backend Backend
	ctx     context.Context
}

// NewServiceAdapter creates a ServiceAdapter that wraps a Backend.
func NewServiceAdapter(ctx context.Context, backend Backend) llmservice.Service {
	return &ServiceAdapter{
		backend: backend,
		ctx:     ctx,
	}
}

// Generate implements llm_service.Service.Generate by delegating to Backend.Generate.
func (s *ServiceAdapter) Generate(ctx context.Context, prompt string, opts llmservice.GenerateOptions, cb func(string) bool) error {
	req := GenerateRequest{
		Prompt:        prompt,
		MaxTokens:     opts.MaxTokens,
		Temperature:   opts.Temperature,
		StopSequences: opts.StopSequences,
		Stream:        true, // Always stream for callback support
	}

	resp, err := s.backend.Generate(ctx, req)
	if err != nil {
		return err
	}

	// For non-streaming backends, just call the callback once with full text
	if !cb(resp.Text) {
		return nil
	}

	return nil
}

// Embed implements llm_service.Service.Embed.
// Currently returns nil as embedding support varies by backend.
func (s *ServiceAdapter) Embed(input string) ([]float64, error) {
	// TODO: Add embedding support to backends.Backend interface
	return nil, nil
}

// Close implements llm_service.Service.Close by shutting down the backend.
func (s *ServiceAdapter) Close() error {
	return s.backend.Shutdown(s.ctx)
}

// GetLastMetrics implements llm_service.Service.GetLastMetrics.
// Returns nil as the new backend interface uses different metrics.
func (s *ServiceAdapter) GetLastMetrics() *llmservice.TokenMetrics {
	// TODO: Map backend metrics to TokenMetrics
	return nil
}

// CreateServiceFromBackend creates an llm_service.Service from a backend type and config.
// This is the recommended way to create services using the new backend system.
func CreateServiceFromBackend(ctx context.Context, backendType BackendType, config BackendConfig) (llmservice.Service, error) {
	backend, err := Create(backendType, config)
	if err != nil {
		return nil, err
	}

	if err := backend.Initialize(ctx, config); err != nil {
		return nil, err
	}

	return NewServiceAdapter(ctx, backend), nil
}

// SelectAndCreateService uses the backend selector to choose an optimal backend and create a service.
func SelectAndCreateService(ctx context.Context, selector *BackendSelector, criteria SelectionCriteria, config BackendConfig) (llmservice.Service, error) {
	backendType, err := selector.SelectBackend(ctx, criteria)
	if err != nil {
		return nil, err
	}

	// Update config with selected backend type
	config.Type = string(backendType)

	return CreateServiceFromBackend(ctx, backendType, config)
}

// ParseBackendTypeFromString converts a backend preference string to BackendType.
// This supports legacy prefer_backend values like "llama", "bitnet", "vllm", "sglang".
func ParseBackendTypeFromString(pref string) (BackendType, bool) {
	norm := strings.ToLower(strings.TrimSpace(pref))

	switch norm {
	case "", "llama", "llama.cpp", "llamacpp":
		return BackendLlamaCpp, true
	case "vllm":
		return BackendVLLM, true
	case "sglang":
		return BackendSGLang, true
	case "powerinfer":
		return BackendPowerInfer, true
	case "bitnet", "bitnet.cpp":
		return BackendBitnet, true
	default:
		return BackendLlamaCpp, false // fallback to llama.cpp
	}
}
