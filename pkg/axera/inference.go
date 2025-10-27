package axera

import (
	"fmt"
	"os"
	"sync"
)

// InferenceRequest represents a single inference request
type InferenceRequest struct {
	// Model identifier
	ModelID string

	// Input tokens (typically from tokenizer)
	InputTokens []int32

	// Generation parameters
	MaxTokens      int32   // Maximum tokens to generate
	Temperature    float32 // Sampling temperature (0.0-2.0)
	TopP           float32 // Nucleus sampling parameter (0.0-1.0)
	TopK           int32   // Top-K sampling parameter
	RepeatPenalty  float32 // Penalty for repeated tokens
	FrequencyBoost float32 // Boost for high-frequency context

	// Context management
	ContextWindowSize int32  // Size of context window
	KVCacheLimit      uint64 // Maximum KV cache size in bytes

	// Streaming configuration
	EnableStreaming  bool // Whether to stream tokens
	StreamBufferSize int  // Size of token stream buffer

	// Sequence tracking
	SequenceID   int32  // Unique sequence identifier
	SystemPrompt string // Optional system prompt
}

// InferenceResponse represents output from a single token generation
type InferenceResponse struct {
	// Generated token ID
	TokenID int32

	// Token text (optional, for display)
	TokenText string

	// Confidence/probability of this token
	Logit       float32 // Raw log-odds
	Probability float32 // Normalized probability (0.0-1.0)

	// Sequence information
	SequenceID    int32 // Which sequence this token belongs to
	Position      int32 // Position in the generated sequence
	TotalGenerated int32 // Total tokens generated so far

	// Metadata
	IsEndOfSequence bool   // Whether this is EOS/EOT token
	FinishReason    string // "length", "stop", "eog", etc.
	Latency         int64  // Time to generate this token in milliseconds
}

// InferenceSession manages state for a single inference session
type InferenceSession struct {
	// Session metadata
	SessionID string
	ModelID   string

	// Inference parameters
	params InferenceRequest

	// State management
	contextHandle *EngineController
	kvCacheAddr   uint64     // NPU memory address for KV cache
	kvCacheSize   uint64     // Size of allocated KV cache
	generatedTokens []int32  // Running buffer of generated tokens
	tokenPositions  []int32  // Track token positions for context

	// KV cache management
	kvCacheMaxPos int32      // Maximum position in KV cache
	cacheMutex    sync.RWMutex

	// Token history for repetition penalty
	tokenFrequency map[int32]int32
	frequencyLock  sync.RWMutex

	// Performance tracking
	totalLatency   int64 // Cumulative latency in ms
	tokensGenerated int32
}

// NewInferenceSession creates a new inference session
func NewInferenceSession(sessionID string, req InferenceRequest, engine *EngineController) (*InferenceSession, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session creation: %w", NewAxeraError("empty session ID"))
	}

	session := &InferenceSession{
		SessionID:       sessionID,
		ModelID:         req.ModelID,
		params:          req,
		contextHandle:   engine,
		generatedTokens: make([]int32, 0, req.MaxTokens),
		tokenPositions:  make([]int32, 0, req.MaxTokens),
		tokenFrequency:  make(map[int32]int32),
	}

	// Allocate KV cache if context window specified
	if req.ContextWindowSize > 0 {
		// Estimate KV cache size: 2 * layers * heads * head_dim * context_size * bytes_per_value
		// For Mistral-7B: 32 layers, 32 heads, 128 head_dim, Q4_K_M ~ 0.625 bytes per value
		// KVCache ≈ 2 * 32 * 32 * 128 * context_size * 0.625 bytes
		estimatedSize := uint64(req.ContextWindowSize) * 262144 // ~256KB per token context

		if req.KVCacheLimit > 0 && estimatedSize > req.KVCacheLimit {
			estimatedSize = req.KVCacheLimit
		}

		// Allocate on NPU
		kvAddr, err := engine.AllocateNPUMemory(int64(estimatedSize))
		if err != nil {
			return nil, fmt.Errorf("session KV cache allocation: %w", err)
		}

		session.kvCacheAddr = kvAddr
		session.kvCacheSize = estimatedSize
	}

	return session, nil
}

// ProcessBatch processes a batch of input tokens through the model
// Returns the logits for the next token prediction
// Supports both mock (NPU) and real (HTTP) inference modes via AXERA_INFERENCE_MODE env var
func (s *InferenceSession) ProcessBatch(tokens []int32) ([]float32, error) {
	if len(tokens) == 0 {
		return nil, fmt.Errorf("process batch: %w", NewAxeraError("empty token batch"))
	}

	s.cacheMutex.Lock()
	defer s.cacheMutex.Unlock()

	// Create batch structure for inference
	batch := &NPUBatch{
		Tokens:     tokens,
		SequenceID: s.params.SequenceID,
		StartPos:   s.kvCacheMaxPos,
	}

	// Select inference mode based on environment variable
	// AXERA_INFERENCE_MODE: MOCK (mock only), REAL (real with mock fallback), AUTO/unset (default: real with fallback)
	inferenceMode := ParseInferenceMode(os.Getenv("AXERA_INFERENCE_MODE"))

	// Attempt real inference if not explicitly disabled
	if inferenceMode != InferenceModeMock {
		serverURL := os.Getenv("AXERA_SERVER_URL")
		if serverURL == "" {
			serverURL = "http://localhost:8080"
		}

		// Try real inference via HTTP
		realLogits, realErr := s.contextHandle.RunInferenceHTTP(batch, serverURL)
		if realErr == nil {
			// Success - update position tracking
			s.kvCacheMaxPos += int32(len(tokens))
			s.tokenPositions = append(s.tokenPositions, s.kvCacheMaxPos)
			return realLogits, nil
		}

		// If REAL mode was explicitly set, return error (don't fallback)
		if inferenceMode == InferenceModeReal {
			return nil, fmt.Errorf("process batch real inference failed: %w", realErr)
		}

		// AUTO mode: log warning and fallback to mock
		if inferenceMode == InferenceModeAuto {
			fmt.Fprintf(os.Stderr, "⚠️  Real inference unavailable, falling back to mock: %v\n", realErr)
		}
	}

	// Fall back to mock inference (NPU)
	// Run inference on NPU (mock)
	mockLogits, mockErr := s.contextHandle.RunInference(batch, s.kvCacheAddr)
	if mockErr != nil {
		return nil, fmt.Errorf("process batch execution: %w", mockErr)
	}

	// Update position tracking
	s.kvCacheMaxPos += int32(len(tokens))
	s.tokenPositions = append(s.tokenPositions, s.kvCacheMaxPos)

	return mockLogits, nil
}

// GenerateNextToken generates a single token using sampling
// Implements temperature, top-k, top-p, and repetition penalty
func (s *InferenceSession) GenerateNextToken(logits []float32) (tokenID int32, err error) {
	if len(logits) == 0 {
		return 0, fmt.Errorf("generate token: %w", NewAxeraError("empty logits"))
	}

	// Apply temperature scaling
	scaledLogits := make([]float32, len(logits))
	if s.params.Temperature > 0 {
		for i, logit := range logits {
			scaledLogits[i] = logit / s.params.Temperature
		}
	} else {
		copy(scaledLogits, logits)
	}

	// Apply repetition penalty
	if s.params.RepeatPenalty > 1.0 {
		s.frequencyLock.RLock()
		for tokenIdx, freq := range s.tokenFrequency {
			if freq > 0 {
				scaledLogits[tokenIdx] -= s.params.RepeatPenalty * float32(freq)
			}
		}
		s.frequencyLock.RUnlock()
	}

	// Apply top-k filtering
	if s.params.TopK > 0 {
		scaledLogits = applyTopK(scaledLogits, s.params.TopK)
	}

	// Apply top-p (nucleus) filtering
	if s.params.TopP > 0 && s.params.TopP < 1.0 {
		scaledLogits = applyTopP(scaledLogits, s.params.TopP)
	}

	// Sample token (for now, greedy sampling - argmax)
	tokenID = argmax(scaledLogits)

	// Update token frequency for next iteration
	s.frequencyLock.Lock()
	s.tokenFrequency[tokenID]++
	s.frequencyLock.Unlock()

	// Track generated token
	s.generatedTokens = append(s.generatedTokens, tokenID)
	s.tokensGenerated++

	return tokenID, nil
}

// GenerateSequence generates a complete sequence of tokens
// Yields tokens via callback for streaming support
func (s *InferenceSession) GenerateSequence(
	initialTokens []int32,
	onToken func(*InferenceResponse) error,
) error {
	if len(initialTokens) == 0 {
		return fmt.Errorf("generate sequence: %w", NewAxeraError("empty initial tokens"))
	}

	// Process initial tokens in batch
	currentTokens := append([]int32{}, initialTokens...)

	for {
		// Stop if we've generated max tokens
		if s.tokensGenerated >= s.params.MaxTokens {
			return onToken(&InferenceResponse{
				SequenceID:      s.params.SequenceID,
				Position:        s.kvCacheMaxPos,
				TotalGenerated:  s.tokensGenerated,
				IsEndOfSequence: true,
				FinishReason:    "length",
			})
		}

		// Process batch to get logits for next token
		logits, err := s.ProcessBatch(currentTokens)
		if err != nil {
			return fmt.Errorf("generate sequence batch: %w", err)
		}

		// Sample next token
		nextToken, err := s.GenerateNextToken(logits)
		if err != nil {
			return fmt.Errorf("generate sequence sampling: %w", err)
		}

		// Prepare response
		resp := &InferenceResponse{
			TokenID:        nextToken,
			SequenceID:     s.params.SequenceID,
			Position:       s.kvCacheMaxPos,
			TotalGenerated: s.tokensGenerated,
		}

		// Calculate probability from logits (softmax approximation)
		resp.Logit = logits[nextToken]
		resp.Probability = softmaxApprox(resp.Logit)

		// Yield token via callback
		if err := onToken(resp); err != nil {
			return fmt.Errorf("generate sequence callback: %w", err)
		}

		// Check for end-of-sequence token
		// TODO: Query model vocabulary for EOG/EOS token IDs
		if isEndOfSequenceToken(nextToken) {
			return onToken(&InferenceResponse{
				SequenceID:      s.params.SequenceID,
				Position:        s.kvCacheMaxPos,
				TotalGenerated:  s.tokensGenerated,
				IsEndOfSequence: true,
				FinishReason:    "eog",
			})
		}

		// Continue with next token for next iteration
		currentTokens = []int32{nextToken}
	}
}

// Close cleans up session resources
func (s *InferenceSession) Close() error {
	s.cacheMutex.Lock()
	defer s.cacheMutex.Unlock()

	// Free KV cache if allocated
	if s.kvCacheAddr != 0 && s.contextHandle != nil {
		if err := s.contextHandle.FreeNPUMemory(s.kvCacheAddr); err != nil {
			return fmt.Errorf("session close KV cache free: %w", err)
		}
	}

	s.generatedTokens = nil
	s.tokenPositions = nil
	s.tokenFrequency = nil

	return nil
}

// NPUBatch represents a batch of tokens for NPU execution
type NPUBatch struct {
	Tokens     []int32 // Token IDs
	SequenceID int32   // Sequence identifier
	StartPos   int32   // Starting position in KV cache
}

// Helper functions

// applyTopK keeps only the top-k highest probability tokens
func applyTopK(logits []float32, k int32) []float32 {
	if int32(len(logits)) <= k {
		return logits
	}

	// Simple approach: find kth largest and mask smaller values
	result := make([]float32, len(logits))
	copy(result, logits)

	// Find kth largest value
	sorted := make([]float32, len(logits))
	copy(sorted, logits)
	// Quick sort (simplified - would use stdlib sort in production)
	for i := 0; i < int(k); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] > sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	threshold := sorted[k-1]
	for i := range result {
		if result[i] < threshold {
			result[i] = -1e9 // Effectively zero probability
		}
	}

	return result
}

// applyTopP keeps tokens in top-p cumulative probability mass
func applyTopP(logits []float32, p float32) []float32 {
	// Apply softmax to get probabilities
	probs := softmax(logits)

	// Sort by probability descending
	type probPair struct {
		idx  int
		prob float32
	}

	pairs := make([]probPair, len(probs))
	for i, prob := range probs {
		pairs[i] = probPair{i, prob}
	}

	// Bubble sort by probability
	for i := 0; i < len(pairs); i++ {
		for j := i + 1; j < len(pairs); j++ {
			if pairs[j].prob > pairs[i].prob {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}

	// Find cutoff for top-p
	cumsum := float32(0)
	cutoff := 0
	for i, pair := range pairs {
		cumsum += pair.prob
		if cumsum >= p {
			cutoff = i + 1
			break
		}
	}

	// Mask out tokens below top-p
	result := make([]float32, len(logits))
	copy(result, logits)
	validIndices := make(map[int]bool)
	for i := 0; i < cutoff; i++ {
		validIndices[pairs[i].idx] = true
	}

	for i := range result {
		if !validIndices[i] {
			result[i] = -1e9
		}
	}

	return result
}

// argmax returns the index of the maximum value
func argmax(values []float32) int32 {
	if len(values) == 0 {
		return 0
	}

	maxIdx := 0
	maxVal := values[0]
	for i, v := range values {
		if v > maxVal {
			maxVal = v
			maxIdx = i
		}
	}

	return int32(maxIdx)
}

// softmax applies softmax normalization
func softmax(logits []float32) []float32 {
	if len(logits) == 0 {
		return nil
	}

	// Find max for numerical stability
	max := logits[0]
	for _, v := range logits {
		if v > max {
			max = v
		}
	}

	// Compute exp and sum
	result := make([]float32, len(logits))
	sum := float32(0)
	for i, logit := range logits {
		exp := float32(float64(logit-max))
		// Approximate exp using Taylor series for stability
		result[i] = expApprox(exp)
		sum += result[i]
	}

	// Normalize
	if sum > 0 {
		for i := range result {
			result[i] /= sum
		}
	}

	return result
}

// softmaxApprox approximates softmax for a single value
// Useful for quick probability estimation
func softmaxApprox(logit float32) float32 {
	// Sigmoid approximation: 1 / (1 + exp(-x))
	if logit > 0 {
		return 1.0 / (1.0 + expApprox(-logit))
	}
	exp := expApprox(logit)
	return exp / (1.0 + exp)
}

// expApprox is a fast approximation of exp(x)
func expApprox(x float32) float32 {
	// Use Taylor series approximation for speed
	// exp(x) ≈ 1 + x + x²/2 + x³/6 + x⁴/24 (for |x| < 1)
	if x < -20 {
		return 0
	}
	if x > 20 {
		return 1e8
	}

	result := float32(1)
	term := float32(1)
	for i := 1; i <= 10; i++ {
		term *= x / float32(i)
		result += term
		if term < 1e-6 {
			break
		}
	}

	return result
}

// isEndOfSequenceToken checks if a token is end-of-generation
// TODO: Load from model vocabulary
func isEndOfSequenceToken(tokenID int32) bool {
	// Common EOS/EOT token IDs for various models
	eosTokens := map[int32]bool{
		2:     true, // LLaMA EOS
		32000: true, // Mistral EOS
		32001: true, // Mistral EOT
	}

	return eosTokens[tokenID]
}

// AxeraError helper - defined in engine_cgo.go
