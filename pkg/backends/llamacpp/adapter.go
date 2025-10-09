// Package llamacpp provides a backend adapter for llama.cpp inference engine.
package llamacpp

import (
	"context"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backends"
)

func init() {
	backends.Register(backends.BackendLlamaCpp, NewLlamaCppBackend)
}

// LlamaCppBackend wraps the existing llama.cpp integration.
type LlamaCppBackend struct {
	config backends.BackendConfig
	// TODO: Add fields for actual llama.cpp bindings
	// model  *llama.Model
	// ctx    *llama.Context
}

// NewLlamaCppBackend creates a new llama.cpp backend instance.
func NewLlamaCppBackend(config backends.BackendConfig) (backends.Backend, error) {
	return &LlamaCppBackend{
		config: config,
	}, nil
}

// Initialize sets up the llama.cpp model.
func (b *LlamaCppBackend) Initialize(ctx context.Context, config backends.BackendConfig) error {
	b.config = config

	// TODO: Initialize llama.cpp model
	// Example:
	// model, err := llama.LoadModel(config.ModelPath, llama.ModelOptions{
	//     ContextSize:   config.ContextSize,
	//     NumGPULayers:  config.NumGPULayers,
	//     DeviceType:    config.DeviceType,
	// })
	// if err != nil {
	//     return fmt.Errorf("failed to load llama.cpp model: %w", err)
	// }
	// b.model = model

	return nil
}

// Generate produces text using llama.cpp.
func (b *LlamaCppBackend) Generate(ctx context.Context, req backends.GenerateRequest) (*backends.GenerateResponse, error) {
	startTime := time.Now()
	var firstTokenTime time.Time

	// TODO: Implement actual generation using llama.cpp bindings
	// This is a placeholder showing the expected interface

	// Example streaming loop:
	// tokens := 0
	// for token := range b.ctx.Generate(req.Prompt, opts) {
	//     if tokens == 0 {
	//         firstTokenTime = time.Now()
	//     }
	//     tokens++
	//
	//     if req.Stream && req.StreamCallback != nil {
	//         if err := req.StreamCallback(token); err != nil {
	//             return nil, err
	//         }
	//     }
	// }

	// Placeholder response
	duration := time.Since(startTime)
	ttft := firstTokenTime.Sub(startTime)
	if ttft == 0 {
		ttft = duration // If no streaming, TTFT = total time
	}

	return &backends.GenerateResponse{
		Text:             "Generated text from llama.cpp (placeholder)",
		Tokens:           100,
		Duration:         duration,
		TimeToFirstToken: ttft,
		TokensPerSecond:  float64(100) / duration.Seconds(),
		FinishReason:     "length",
		ModelName:        b.config.ModelPath,
		BackendName:      b.Name(),
	}, nil
}

// Health checks if llama.cpp is ready.
func (b *LlamaCppBackend) Health(ctx context.Context) error {
	// TODO: Check if model is loaded and context is valid
	return nil
}

// Shutdown releases llama.cpp resources.
func (b *LlamaCppBackend) Shutdown(ctx context.Context) error {
	// TODO: Free model and context
	// if b.model != nil {
	//     b.model.Free()
	// }
	return nil
}

// Name returns the backend identifier.
func (b *LlamaCppBackend) Name() string {
	return string(backends.BackendLlamaCpp)
}

// Capabilities returns llama.cpp features.
func (b *LlamaCppBackend) Capabilities() backends.BackendCapabilities {
	return backends.BackendCapabilities{
		SupportsStreaming:           true,
		SupportsStructuredOutput:    false, // Grammar support exists but not full schema
		SupportsBatching:            true,
		SupportsSpeculativeDecoding: true, // Draft model support
		SupportsTensorParallelism:   false,
		RequiresGPU:                 false,
		SupportedDevices:            []string{"cpu", "cuda", "vulkan", "opencl", "metal"},
		MaxContextSize:              128000, // Depends on model but llama.cpp supports large contexts
	}
}
