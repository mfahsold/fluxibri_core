//go:build axera_npu

package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

// InferenceRequest represents an HTTP-like inference request
type InferenceRequest struct {
	Messages     []Message `json:"messages"`
	Model        string    `json:"model"`
	MaxTokens    int32     `json:"max_tokens"`
	Temperature  float32   `json:"temperature"`
	TopP         float32   `json:"top_p"`
	TopK         int32     `json:"top_k"`
	Stream       bool      `json:"stream"`
	SystemPrompt string    `json:"system_prompt"`
}

// Message represents a single message in conversation
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// InferenceResponse represents output for a single token
type InferenceResponse struct {
	TokenID      int32   `json:"token_id"`
	TokenText    string  `json:"token_text"`
	Probability  float32 `json:"probability"`
	Position     int32   `json:"position"`
	IsEnd        bool    `json:"is_end"`
	FinishReason string  `json:"finish_reason,omitempty"`
}

// AxeraBackend manages NPU inference
type AxeraBackend struct {
	engine   *axera.EngineController
	sessions map[string]*axera.InferenceSession
	mu       sync.RWMutex
	config   *Config
}

// Config holds backend configuration
type Config struct {
	ModelPath          string
	Port               int
	MaxContextSize     int32
	KVCacheLimit       uint64
	EnableStreaming    bool
	DefaultTemperature float32
	DefaultTopP        float32
	DefaultTopK        int32
	MaxBatchSize       int32
}

func main() {
	// Parse command-line flags
	config := parseFlags()

	// Initialize logger
	logger := log.New(os.Stdout, "[axera_backend] ", log.LstdFlags|log.Lshortfile)

	// Initialize backend
	backend, err := NewAxeraBackend(config, logger)
	if err != nil {
		logger.Fatalf("Failed to initialize backend: %v", err)
	}

	defer backend.Close()

	// Handle signals for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	logger.Printf("✓ Axera NPU Backend initialized")
	logger.Printf("  Model: %s", config.ModelPath)
	logger.Printf("  Context size: %d tokens", config.MaxContextSize)
	logger.Printf("  KV cache limit: %d bytes", config.KVCacheLimit)
	logger.Printf("  Streaming enabled: %v", config.EnableStreaming)

	// Start reading requests from stdin (interactive mode for testing)
	go backend.HandleStdinRequests(logger)

	// Wait for shutdown signal
	<-sigChan
	logger.Println("Shutting down...")
}

// NewAxeraBackend initializes the backend
func NewAxeraBackend(config *Config, logger *log.Logger) (*AxeraBackend, error) {
	// Initialize NPU engine
	engine, err := axera.NewEngineController()
	if err != nil {
		return nil, fmt.Errorf("NPU initialization: %w", err)
	}

	// Load model using GGUFLoader (for validation, won't hold in memory)
	loader := axera.NewGGUFLoader(config.ModelPath)
	if err := loader.Load(); err != nil {
		engine.Shutdown()
		return nil, fmt.Errorf("model loading: %w", err)
	}

	logger.Printf("✓ Model loaded: %s", config.ModelPath)
	logger.Printf("  Tensors: %d", loader.TensorCount())

	defer loader.Close()

	return &AxeraBackend{
		engine:   engine,
		sessions: make(map[string]*axera.InferenceSession),
		config:   config,
	}, nil
}

// HandleStdinRequests reads JSON requests from stdin and processes them
func (b *AxeraBackend) HandleStdinRequests(logger *log.Logger) {
	scanner := bufio.NewScanner(os.Stdin)

	for {
		// Prompt for input
		fmt.Fprint(os.Stderr, "\n> Enter JSON request (or 'quit' to exit):\n")

		if !scanner.Scan() {
			break
		}

		input := scanner.Text()
		if input == "quit" || input == "exit" {
			break
		}

		// Parse request
		var req InferenceRequest
		if err := json.Unmarshal([]byte(input), &req); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Invalid JSON: %v\n", err)
			continue
		}

		// Validate request
		if err := req.Validate(); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Invalid request: %v\n", err)
			continue
		}

		// Process inference
		fmt.Fprintf(os.Stderr, "⏳ Processing inference...\n")
		if err := b.Infer(&req, logger); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Inference failed: %v\n", err)
			continue
		}
	}
}

// Infer runs inference on the model
func (b *AxeraBackend) Infer(req *InferenceRequest, logger *log.Logger) error {
	// Set defaults
	if req.MaxTokens <= 0 {
		req.MaxTokens = 100
	}
	if req.Temperature <= 0 {
		req.Temperature = b.config.DefaultTemperature
	}
	if req.TopP <= 0 {
		req.TopP = b.config.DefaultTopP
	}
	if req.TopK <= 0 {
		req.TopK = b.config.DefaultTopK
	}

	// Create inference request
	sessionID := fmt.Sprintf("session_%d", time.Now().UnixNano())
	axeraReq := axera.InferenceRequest{
		ModelID:           req.Model,
		MaxTokens:         req.MaxTokens,
		Temperature:       req.Temperature,
		TopP:              req.TopP,
		TopK:              req.TopK,
		ContextWindowSize: b.config.MaxContextSize,
		KVCacheLimit:      b.config.KVCacheLimit,
		EnableStreaming:   b.config.EnableStreaming || req.Stream,
		SequenceID:        1,
		SystemPrompt:      req.SystemPrompt,
	}

	// Create session
	session, err := axera.NewInferenceSession(sessionID, axeraReq, b.engine)
	if err != nil {
		return fmt.Errorf("session creation: %w", err)
	}

	b.mu.Lock()
	b.sessions[sessionID] = session
	b.mu.Unlock()

	defer func() {
		session.Close()
		b.mu.Lock()
		delete(b.sessions, sessionID)
		b.mu.Unlock()
	}()

	// Tokenize input
	inputText := ""
	for _, msg := range req.Messages {
		inputText += fmt.Sprintf("[%s]: %s\n", msg.Role, msg.Content)
	}

	// Mock tokenization (in production, use model's tokenizer)
	inputTokens := tokenizeText(inputText)
	logger.Printf("Input tokens: %d", len(inputTokens))

	// Generate sequence with streaming
	fmt.Fprintf(os.Stderr, "🚀 Generating tokens:\n")
	startTime := time.Now()
	tokenCount := 0

	err = session.GenerateSequence(inputTokens, func(resp *axera.InferenceResponse) error {
		if resp.IsEndOfSequence {
			duration := time.Since(startTime)
			tokensPerSec := float64(tokenCount) / duration.Seconds()
			fmt.Fprintf(os.Stderr, "\n✓ Generation complete\n")
			fmt.Fprintf(os.Stderr, "  Tokens: %d\n", tokenCount)
			fmt.Fprintf(os.Stderr, "  Duration: %.2fs\n", duration.Seconds())
			fmt.Fprintf(os.Stderr, "  Speed: %.2f tokens/s\n", tokensPerSec)
			return nil
		}

		// Output token
		tokenText := tokenToText(resp.TokenID)
		fmt.Print(tokenText)
		tokenCount++

		// Optionally output structured response (for streaming)
		if req.Stream {
			respJSON := InferenceResponse{
				TokenID:     resp.TokenID,
				TokenText:   tokenText,
				Probability: resp.Probability,
				Position:    resp.Position,
				IsEnd:       resp.IsEndOfSequence,
			}
			data, _ := json.Marshal(respJSON)
			fmt.Printf("\nDATA: %s\n", string(data))
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("sequence generation: %w", err)
	}

	fmt.Println()
	return nil
}

// Close releases backend resources
func (b *AxeraBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Close all sessions
	for _, session := range b.sessions {
		session.Close()
	}
	b.sessions = nil

	// Shutdown engine
	if b.engine != nil {
		return b.engine.Shutdown()
	}

	return nil
}

// Validate checks if request is valid
func (req *InferenceRequest) Validate() error {
	if len(req.Messages) == 0 {
		return fmt.Errorf("empty messages")
	}
	if req.Model == "" {
		req.Model = "mistral-7b"
	}
	return nil
}

// Helper functions

// parseFlags parses command-line arguments
func parseFlags() *Config {
	config := &Config{
		MaxContextSize:     4096,
		KVCacheLimit:       1 << 30, // 1GB
		EnableStreaming:    true,
		DefaultTemperature: 0.7,
		DefaultTopP:        0.95,
		DefaultTopK:        50,
	}

	flag.StringVar(&config.ModelPath, "model", "/home/codeai/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf", "Path to GGUF model")

	// Use int64 for large values
	maxCtx := flag.Int64("context-size", int64(config.MaxContextSize), "Maximum context window size")
	kvCache := flag.Uint64("kv-cache", config.KVCacheLimit, "Maximum KV cache size in bytes")
	flag.BoolVar(&config.EnableStreaming, "stream", config.EnableStreaming, "Enable token streaming")

	// Use float64 for floats, then convert
	tempVal := flag.Float64("temperature", float64(config.DefaultTemperature), "Default sampling temperature")
	topPVal := flag.Float64("top-p", float64(config.DefaultTopP), "Default nucleus sampling parameter")
	topKVal := flag.Int64("top-k", int64(config.DefaultTopK), "Default top-K parameter")

	flag.Parse()

	// Convert back to 32-bit types
	config.MaxContextSize = int32(*maxCtx)
	config.KVCacheLimit = *kvCache
	config.DefaultTemperature = float32(*tempVal)
	config.DefaultTopP = float32(*topPVal)
	config.DefaultTopK = int32(*topKVal)

	return config
}

// tokenizeText tokenizes input text (mock implementation)
func tokenizeText(text string) []int32 {
	// Simple byte-level tokenization for demo
	tokens := make([]int32, len(text))
	for i, c := range text {
		tokens[i] = int32(c)
	}
	return tokens
}

// tokenToText converts token ID to text (mock implementation)
func tokenToText(tokenID int32) string {
	// Simple reverse of tokenization
	if tokenID >= 32 && tokenID < 127 {
		return string(rune(tokenID))
	}
	if tokenID == 10 {
		return "\n"
	}
	if tokenID == 9 {
		return "\t"
	}
	return fmt.Sprintf("<tok_%d>", tokenID)
}
