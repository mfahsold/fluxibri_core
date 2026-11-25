// Package backends provides a unified interface for different LLM inference engines.
// Supports llama.cpp, vLLM, SGLang, PowerInfer, and future backends.
package backends

import (
	"context"
	"time"
)

// InferenceEngine handles model initialization, inference, and shutdown.
type InferenceEngine interface {
	// Initialize sets up the backend with the given configuration
	Initialize(ctx context.Context, config BackendConfig) error

	// Generate produces text from a prompt using the loaded model
	Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)

	// Shutdown gracefully stops the backend and releases resources
	Shutdown(ctx context.Context) error
}

// HealthChecker provides health check functionality.
type HealthChecker interface {
	// Health checks if the backend is ready to serve requests
	Health(ctx context.Context) error
}

// Identifiable provides identity and capability information.
type Identifiable interface {
	// Name returns the backend identifier (e.g., "llama.cpp", "vllm", "sglang")
	Name() string

	// Capabilities returns what features this backend supports
	Capabilities() BackendCapabilities
}

// Backend defines the common interface all inference backends must implement.
type Backend interface {
	InferenceEngine
	HealthChecker
	Identifiable
}

// BackendConfig holds configuration for initializing a backend.
type BackendConfig struct {
	// Type is the backend name: "llama.cpp", "vllm", "sglang", "powerinfer", "bitnet"
	Type string `yaml:"type"`

	// ModelPath is the path or URL to the model
	ModelPath string `yaml:"model_path"`

	// Endpoint is the HTTP/gRPC endpoint for server-based backends (vLLM, SGLang)
	Endpoint string `yaml:"endpoint,omitempty"`

	// DeviceType specifies hardware: "cpu", "cuda", "vulkan", "opencl"
	DeviceType string `yaml:"device_type"`

	// DeviceID is the GPU device index (0, 1, 2...) or -1 for CPU
	DeviceID int `yaml:"device_id"`

	// ContextSize is the maximum context window in tokens
	ContextSize int `yaml:"context_size"`

	// BatchSize for parallel processing
	BatchSize int `yaml:"batch_size"`

	// NumThreads for CPU backends
	NumThreads int `yaml:"num_threads,omitempty"`

	// NumGPULayers for partial GPU offloading (llama.cpp)
	NumGPULayers int `yaml:"num_gpu_layers,omitempty"`

	// TensorParallelSize for multi-GPU (vLLM, SGLang)
	TensorParallelSize int `yaml:"tensor_parallel_size,omitempty"`

	// AdditionalParams for backend-specific options
	AdditionalParams map[string]any `yaml:"additional_params,omitempty"`
}

// GenerateRequest contains parameters for text generation.
type GenerateRequest struct {
	// Prompt is the input text
	Prompt string

	// MaxTokens limits generation length
	MaxTokens int

	// Temperature controls randomness (0.0 = deterministic, 1.0 = creative)
	Temperature float32

	// TopP for nucleus sampling
	TopP float32

	// TopK for top-k sampling
	TopK int

	// StopSequences to halt generation
	StopSequences []string

	// Stream enables token-by-token streaming
	Stream bool

	// StreamCallback receives tokens as they're generated (if Stream=true)
	StreamCallback func(token string) error

	// Structured output schema (for SGLang, vLLM with guidance)
	Schema string

	// Seed for reproducible generation
	Seed int64
}

// GenerateResponse contains the generated text and metadata.
type GenerateResponse struct {
	// Text is the generated output
	Text string

	// Tokens is the number of tokens generated
	Tokens int

	// Duration is the total generation time
	Duration time.Duration

	// TimeToFirstToken is latency until first token (TTFT)
	TimeToFirstToken time.Duration

	// TokensPerSecond is the generation throughput
	TokensPerSecond float64

	// FinishReason indicates why generation stopped ("length", "stop", "error")
	FinishReason string

	// ModelName identifies which model was used
	ModelName string

	// BackendName identifies which backend processed this
	BackendName string
}

// BackendCapabilities describes what features a backend supports.
type BackendCapabilities struct {
	// SupportsStreaming indicates token-by-token output
	SupportsStreaming bool

	// SupportsStructuredOutput indicates JSON schema support
	SupportsStructuredOutput bool

	// SupportsBatching indicates parallel request processing
	SupportsBatching bool

	// SupportsSpeculativeDecoding for faster generation
	SupportsSpeculativeDecoding bool

	// SupportsTensorParallelism for multi-GPU
	SupportsTensorParallelism bool

	// RequiresGPU indicates if GPU is mandatory
	RequiresGPU bool

	// SupportedDevices lists compatible hardware: "cpu", "cuda", "vulkan", "opencl"
	SupportedDevices []string

	// MaxContextSize is the maximum context window this backend can handle
	MaxContextSize int
}

// BackendType defines available backend implementations.
type BackendType string

const (
	// BackendLlamaCpp represents the llama.cpp backend implementation.
	// This backend supports GGUF models with CPU and GPU acceleration.
	BackendLlamaCpp BackendType = "llama.cpp"
	// BackendVLLM represents the vLLM backend for serving models via HTTP API.
	BackendVLLM BackendType = "vllm"
	// BackendSGLang represents the SGLang backend for structured generation.
	BackendSGLang BackendType = "sglang"
	// BackendPowerInfer represents the PowerInfer backend for efficient inference.
	BackendPowerInfer BackendType = "powerinfer"
	// BackendBitnet represents the BitNet backend optimized for 1-bit quantization.
	BackendBitnet BackendType = "bitnet"
)

// BackendFactory creates backend instances.
type BackendFactory func(config BackendConfig) (Backend, error)

// Registry holds available backend factories.
var Registry = make(map[BackendType]BackendFactory)

// Register adds a backend factory to the registry.
func Register(name BackendType, factory BackendFactory) {
	Registry[name] = factory
}

// Create instantiates a backend by name.
func Create(backendType BackendType, config BackendConfig) (Backend, error) {
	factory, ok := Registry[backendType]
	if !ok {
		return nil, &BackendNotFoundError{Name: string(backendType)}
	}
	return factory(config)
}

// BackendNotFoundError indicates an unknown backend type.
type BackendNotFoundError struct {
	Name string
}

func (e *BackendNotFoundError) Error() string {
	return "backend not found: " + e.Name
}
