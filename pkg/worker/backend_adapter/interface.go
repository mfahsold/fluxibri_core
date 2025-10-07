// Package backend_adapter provides a unified interface for all inference backends.package backendadapter

// This allows the orchestrator to treat llama.cpp, vLLM, SGLang, PowerInfer, etc.
// as interchangeable components with consistent APIs.
package backend_adapter

import (
	"context"
	"io"
)

// BackendAdapter is the unified interface all inference backends must implement.
// This abstraction allows seamless switching between llama.cpp, vLLM, SGLang, etc.
type BackendAdapter interface {
	// Initialize connects to the backend and loads the specified model.
	// Returns error if backend is unavailable or model loading fails.
	Initialize(ctx context.Context, config BackendConfig) error

	// GenerateStream performs streaming text generation.
	// Sends tokens incrementally via the returned channel.
	// The channel is closed when generation completes or context is cancelled.
	GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamToken, error)

	// Generate performs non-streaming generation (blocks until complete).
	Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)

	// Tokenize converts text to tokens using the backend's tokenizer.
	Tokenize(ctx context.Context, text string) ([]int, error)

	// GetMetrics returns current backend performance metrics.
	GetMetrics(ctx context.Context) (*BackendMetrics, error)

	// Health checks if the backend is responsive.
	Health(ctx context.Context) error

	// Close shuts down the backend connection gracefully.
	Close() error

	// Name returns the backend identifier (e.g., "vllm_gpu", "llama_cpp_small").
	Name() string

	// Type returns the backend engine type (e.g., "vllm", "llama.cpp", "sglang").
	Type() string
}

// BackendConfig holds initialization parameters for a backend.
type BackendConfig struct {
	// Name is the backend identifier from backends.yaml
	Name string

	// Type is the engine type (vllm, llama.cpp, sglang, powerinfer, etc.)
	Type string

	// Endpoint is the gRPC or HTTP address (e.g., "localhost:8080")
	Endpoint string

	// Model is the model name/path to load
	Model string

	// MaxTokens is the context window size
	MaxTokens int

	// Timeout for initialization and requests
	TimeoutSeconds int

	// TLS configuration (optional)
	UseTLS     bool
	CertFile   string
	KeyFile    string
	CAFile     string
	SkipVerify bool

	// Backend-specific options (JSON-encoded)
	Options map[string]interface{}
}

// GenerateRequest is the unified request format for all backends.
type GenerateRequest struct {
	// Prompt is the input text
	Prompt string

	// SystemPrompt is optional system message (if supported)
	SystemPrompt string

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

	// RepetitionPenalty to reduce repeats
	RepetitionPenalty float32

	// FrequencyPenalty (OpenAI-style)
	FrequencyPenalty float32

	// PresencePenalty (OpenAI-style)
	PresencePenalty float32

	// Seed for reproducibility (if supported)
	Seed int64

	// Stream enables token-by-token output
	Stream bool

	// Grammar for structured output (if supported by backend)
	Grammar string

	// JSONSchema for structured JSON output (SGLang, vLLM with guided decoding)
	JSONSchema string

	// SessionID for caching/tracking
	SessionID string

	// Metadata for logging/monitoring
	Metadata map[string]string
}

// GenerateResponse is the complete generation result.
type GenerateResponse struct {
	// Text is the generated output
	Text string

	// Tokens is the token count
	Tokens int

	// FinishReason indicates why generation stopped
	FinishReason FinishReason

	// Metrics for this generation
	Latency         float64 // milliseconds
	TokensPerSec    float64
	EnergyMWs       float64 // milliwatt-seconds
	PromptTokens    int
	GeneratedTokens int

	// Backend metadata
	Backend string
	Model   string

	// Error if generation failed
	Error error
}

// StreamToken represents a single token in streaming generation.
type StreamToken struct {
	// Token is the decoded text
	Token string

	// TokenID is the vocabulary index
	TokenID int

	// IsFirst indicates the first token
	IsFirst bool

	// IsLast indicates the final token
	IsLast bool

	// FinishReason if this is the last token
	FinishReason FinishReason

	// Error if streaming failed
	Error error
}

// FinishReason indicates why generation completed.
type FinishReason string

const (
	FinishReasonStop         FinishReason = "stop"          // Natural completion
	FinishReasonLength       FinishReason = "length"        // Max tokens reached
	FinishReasonStopSequence FinishReason = "stop_sequence" // Stop sequence matched
	FinishReasonError        FinishReason = "error"         // Error occurred
	FinishReasonCancelled    FinishReason = "cancelled"     // Context cancelled
	FinishReasonTimeout      FinishReason = "timeout"       // Request timeout
)

// BackendMetrics contains performance metrics from the backend.
type BackendMetrics struct {
	// Current metrics
	TokensPerSec     float64
	AvgLatencyMS     float64
	EnergyPerTokenMW float64

	// Queue status
	ActiveRequests int
	QueuedRequests int

	// Resource utilization
	GPUMemoryUsedMB  int64
	GPUMemoryTotalMB int64
	CPUPercent       float64
	MemoryUsedMB     int64

	// Cumulative stats
	TotalRequests uint64
	TotalTokens   uint64
	TotalErrors   uint64

	// Availability
	Healthy     bool
	LastError   string
	LastErrorAt int64 // Unix timestamp
}

// BackendFactory creates adapters for different backend types.
type BackendFactory interface {
	// CreateAdapter instantiates a backend adapter based on config.
	CreateAdapter(config BackendConfig) (BackendAdapter, error)

	// SupportedTypes returns the list of backend types this factory supports.
	SupportedTypes() []string
}

// StreamReader provides a convenient interface for reading streaming tokens.
type StreamReader struct {
	ch     <-chan StreamToken
	buffer []StreamToken
}

// NewStreamReader creates a reader for streaming tokens.
func NewStreamReader(ch <-chan StreamToken) *StreamReader {
	return &StreamReader{ch: ch}
}

// Read returns the next token, blocking until available.
// Returns io.EOF when the stream is complete.
func (r *StreamReader) Read() (StreamToken, error) {
	token, ok := <-r.ch
	if !ok {
		return StreamToken{}, io.EOF
	}
	if token.Error != nil {
		return token, token.Error
	}
	return token, nil
}

// ReadAll reads all tokens from the stream and concatenates them.
func (r *StreamReader) ReadAll() (string, error) {
	var text string
	for {
		token, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return text, err
		}
		text += token.Token
	}
	return text, nil
}
