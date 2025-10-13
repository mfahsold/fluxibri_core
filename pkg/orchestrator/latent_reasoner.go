// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides Latent Space Computing (LSC) integration for Fluxibri.
//
// This file implements the core orchestration logic for latent reasoning as described
// in Meta's Coconut paper (arXiv:2412.06769). Instead of verbose token chains,
// it coordinates reasoning in continuous latent space across multiple services.
//
// Key components:
//   - LatentOrchestrator: Coordinates latent panel operations across services
//   - LatentSession: Manages per-session latent state and reasoning mode
//   - LatentPlanner: Implements latent-space planning and decision making
//   - ReasonMode: Switches between classic CoT and latent reasoning
//
// Integration points:
//   - worker_pico: Panel building and basic latent operations
//   - worker_micro: Perceiver-lite refinement and short decoding
//   - Latent Reasoner service: Advanced latent panel operations
//   - Warp-Core: Compressed vector storage and retrieval
//
// Performance: Designed for 50-80% token reduction while maintaining accuracy.
package orchestrator

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
)

// LatentAdvice represents steering advice from the latent reasoner
type LatentAdvice struct {
	LayerStart int       `json:"layer_start"`
	LayerEnd   int       `json:"layer_end"`
	Gain       float32   `json:"gain"`
	Vec        []float32 `json:"vec"`
	Confidence float32   `json:"confidence"`
	Reason     string    `json:"reason"`
}

// Reasoner implements the latent reasoning policy and steering control
type Reasoner struct {
	// Configuration
	hiddenSize  int
	maxLayers   int
	defaultGain float32
	steeringVec []float32 // Default steering vector

	// Runtime state
	currentAdvice *LatentAdvice
	isEnabled     bool
}

// NewReasoner creates a new latent reasoner instance
func NewReasoner(hiddenSize, maxLayers int) *Reasoner {
	r := &Reasoner{
		hiddenSize:  hiddenSize,
		maxLayers:   maxLayers,
		defaultGain: 0.1,
		isEnabled:   true,
	}

	// Initialize default steering vector (zeros for now)
	// In practice, this would be loaded from a pre-computed CoT vector
	r.steeringVec = make([]float32, hiddenSize)

	logging.Logger.Sugar().Infow("Latent reasoner initialized",
		"hidden_size", hiddenSize,
		"max_layers", maxLayers,
	)

	return r
}

// Advise generates steering advice based on query context
func (r *Reasoner) Advise(queryText string, topK int) (LatentAdvice, error) {
	if !r.isEnabled {
		return LatentAdvice{Gain: 0.0}, nil
	}

	// Analyze query characteristics
	features := r.featurize(queryText, topK)
	advice := r.generateAdvice(queryText, topK, features)

	// Store current advice for external access
	r.currentAdvice = &advice

	logging.Logger.Sugar().Debugw("Generated latent advice",
		"query", queryText,
		"top_k", topK,
		"layer_start", advice.LayerStart,
		"layer_end", advice.LayerEnd,
		"gain", advice.Gain,
		"confidence", advice.Confidence,
		"reason", advice.Reason,
	)

	return advice, nil
}

// featurize extracts features from the request context for reasoning decisions
func (r *Reasoner) featurize(queryText string, topK int) map[string]float32 {
	features := make(map[string]float32, 6)

	// Precompute lowercase once to reduce allocations in feature extractors
	queryLower := strings.ToLower(queryText)

	// Query length features
	queryLen := len(queryText)
	features["query_length"] = float32(queryLen)
	features["query_length_norm"] = float32(queryLen) / 1000.0 // Normalize to ~1000 char scale

	// Complexity indicators
	complexityScore := r.calculateComplexityScore(queryLower)
	features["complexity"] = complexityScore

	// Mathematical indicators (use original query for symbol detection)
	mathScore := r.calculateMathScore(queryText)
	features["math_indicators"] = mathScore

	// Reasoning indicators
	reasoningScore := r.calculateReasoningScore(queryLower)
	features["reasoning_indicators"] = reasoningScore

	// Document count (if available)
	if topK > 0 {
		features["doc_count"] = float32(topK)
	}

	return features
}

// calculateComplexityScore determines query complexity
func (r *Reasoner) calculateComplexityScore(queryLower string) float32 {
	score := 0.0

	// Length-based complexity
	if len(queryLower) > 100 {
		score += 0.3
	}
	if len(queryLower) > 200 {
		score += 0.2
	}

	// Question complexity indicators
	questionWords := []string{"explain", "analyze", "compare", "evaluate", "why", "how"}
	for _, word := range questionWords {
		if strings.Contains(queryLower, word) {
			score += 0.15
		}
	}

	// Technical complexity indicators
	technicalWords := []string{"algorithm", "implementation", "architecture", "system", "process"}
	for _, word := range technicalWords {
		if strings.Contains(queryLower, word) {
			score += 0.1
		}
	}

	return float32(math.Min(score, 1.0))
}

// calculateMathScore detects mathematical content using shared detector
// from pkg/queryanalysis for consistency with query_complexity.go
func (r *Reasoner) calculateMathScore(query string) float32 {
	mathDetector := queryanalysis.NewMathDetector()
	mathAnalysis := mathDetector.Analyze(query)

	// Log detailed breakdown for debugging (at debug level)
	logging.Logger.Sugar().Debugw("Math detection in latent reasoner",
		"query", query,
		"overall_score", mathAnalysis.OverallScore,
		"symbol_score", mathAnalysis.SymbolScore,
		"keyword_score", mathAnalysis.KeywordScore,
		"operations", mathAnalysis.OperationCount,
		"logical_ops", mathAnalysis.LogicalOpCount,
		"matched_symbols", mathAnalysis.MatchedSymbols,
		"matched_keywords", mathAnalysis.MatchedKeywords,
	)

	return mathAnalysis.OverallScore
}

// calculateReasoningScore detects reasoning requirements
func (r *Reasoner) calculateReasoningScore(queryLower string) float32 {
	reasoningIndicators := []string{
		"why", "how", "explain", "analyze", "compare", "contrast", "evaluate",
		"reason", "think", "consider", "approach", "strategy", "method",
		"conclude", "infer", "deduce", "logic", "argument", "evidence",
		"because", "therefore", "consequently", "however", "although",
	}

	score := 0.0
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			score += 0.1
		}
	}

	return float32(math.Min(score, 1.0))
}

// generateAdvice creates steering advice based on features
func (r *Reasoner) generateAdvice(queryText string, topK int, features map[string]float32) LatentAdvice {
	// Default advice
	advice := LatentAdvice{
		LayerStart: r.maxLayers / 2, // Start from middle layers
		LayerEnd:   r.maxLayers - 1, // Apply to later layers
		Gain:       r.defaultGain,
		Vec:        make([]float32, len(r.steeringVec)),
		Confidence: 0.5,
		Reason:     "default_heuristic",
	}

	// Copy default steering vector
	copy(advice.Vec, r.steeringVec)

	// Adjust based on complexity
	complexity, hasComplexity := features["complexity"]
	if hasComplexity {
		if complexity > 0.7 {
			// High complexity: stronger steering, broader layer range
			advice.Gain = r.defaultGain * 1.5
			advice.LayerStart = r.maxLayers / 3
			advice.LayerEnd = r.maxLayers - 1
			advice.Confidence = 0.8
			advice.Reason = "high_complexity"
		} else if complexity < 0.3 {
			// Low complexity: weaker steering, narrower range
			advice.Gain = r.defaultGain * 0.5
			advice.LayerStart = r.maxLayers * 2 / 3
			advice.LayerEnd = r.maxLayers - 1
			advice.Confidence = 0.3
			advice.Reason = "low_complexity"
		}
	}

	// Adjust based on mathematical content
	mathScore, hasMath := features["math_indicators"]
	if hasMath && mathScore > 0.5 {
		// Mathematical queries benefit from steering in calculation layers
		advice.LayerStart = r.maxLayers / 2
		advice.LayerEnd = r.maxLayers - 1
		advice.Gain = r.defaultGain * 1.2
		advice.Confidence = 0.9
		advice.Reason = "mathematical_content"
	}

	// Adjust based on reasoning requirements
	reasoningScore, hasReasoning := features["reasoning_indicators"]
	if hasReasoning && reasoningScore > 0.6 {
		// Strong reasoning requirements: broader steering
		advice.LayerStart = r.maxLayers / 3
		advice.LayerEnd = r.maxLayers - 1
		advice.Gain = r.defaultGain * 1.3
		advice.Confidence = 0.85
		advice.Reason = "strong_reasoning"
	}

	// Ensure layer bounds are valid
	if advice.LayerStart < 0 {
		advice.LayerStart = 0
	}
	if advice.LayerEnd >= r.maxLayers {
		advice.LayerEnd = r.maxLayers - 1
	}
	if advice.LayerStart > advice.LayerEnd {
		advice.LayerStart = advice.LayerEnd
	}

	// Ensure gain is reasonable
	if advice.Gain < 0 {
		advice.Gain = 0
	}
	if advice.Gain > 1.0 {
		advice.Gain = 1.0
	}

	return advice
}

// ApplyAdvice applies the steering advice to the llama.cpp steering system
func (r *Reasoner) ApplyAdvice(advice LatentAdvice) error {
	if len(advice.Vec) == 0 {
		return fmt.Errorf("empty steering vector")
	}

	if len(advice.Vec) != r.hiddenSize {
		return fmt.Errorf("steering vector size mismatch: got %d, expected %d",
			len(advice.Vec), r.hiddenSize)
	}

	// Convert Go slice to C array for the steering system
	// Note: In a full implementation, this would call the C steering functions
	// For now, we'll log the advice that would be applied

	logging.Logger.Sugar().Infow("Applying latent steering advice",
		"layer_start", advice.LayerStart,
		"layer_end", advice.LayerEnd,
		"gain", advice.Gain,
		"confidence", advice.Confidence,
		"reason", advice.Reason,
		"vector_norm", r.calculateVectorNorm(advice.Vec),
	)

	// C steering function integration - placeholder for actual binding calls
	// In production, this would interface with llama.cpp latent steering APIs
	// Expected C API:
	// steer_cfg_t cfg = {
	//     .layer_start = advice.LayerStart,
	//     .layer_end = advice.LayerEnd,
	//     .gain = advice.Gain,
	//     .vec = (*float)(unsafe.Pointer(&advice.Vec[0])),
	//     .vec_dim = len(advice.Vec),
	// };

	// Placeholder: In actual implementation, the following C functions would be called:
	// set_steer_config(&cfg);
	// steer_enable();

	// For now, steering is implemented in prompt_preprocessor.go
	// and applied during inference rather than runtime steering

	return nil
}

// GetCurrentAdvice returns the current steering advice
func (r *Reasoner) GetCurrentAdvice() *LatentAdvice {
	return r.currentAdvice
}

// Enable enables the latent reasoner
func (r *Reasoner) Enable() {
	r.isEnabled = true
	logging.Logger.Sugar().Info("Latent reasoner enabled")
}

// Disable disables the latent reasoner
func (r *Reasoner) Disable() {
	r.isEnabled = false
	logging.Logger.Sugar().Info("Latent reasoner disabled")
}

// SetDefaultGain updates the default steering gain applied when no advice overrides it.
func (r *Reasoner) SetDefaultGain(gain float32) {
	if gain <= 0 {
		return
	}
	r.defaultGain = gain
	logging.Logger.Sugar().Infow("Latent reasoner default gain updated", "gain", gain)
}

// IsEnabled returns whether the latent reasoner is enabled
func (r *Reasoner) IsEnabled() bool {
	return r.isEnabled
}

// SetSteeringVector sets a custom steering vector
func (r *Reasoner) SetSteeringVector(vec []float32) error {
	if len(vec) != r.hiddenSize {
		return fmt.Errorf("steering vector size mismatch: got %d, expected %d",
			len(vec), r.hiddenSize)
	}

	copy(r.steeringVec, vec)
	logging.Logger.Sugar().Infow("Updated steering vector",
		"size", len(vec),
		"norm", r.calculateVectorNorm(vec),
	)

	return nil
}

// calculateVectorNorm computes the L2 norm of a vector
func (r *Reasoner) calculateVectorNorm(vec []float32) float32 {
	var sum float32
	for _, v := range vec {
		sum += v * v
	}
	return float32(math.Sqrt(float64(sum)))
}

// LoadSteeringVectorFromFile loads a steering vector from a file
func (r *Reasoner) LoadSteeringVectorFromFile(filepath string) error {
	logging.Logger.Sugar().Infow("Loading steering vector from file",
		"filepath", filepath,
	)

	// Determine format from file extension
	var vec []float32
	var err error

	switch {
	case strings.HasSuffix(filepath, ".bin"):
		vec, err = r.loadBinaryVector(filepath)
	case strings.HasSuffix(filepath, ".npy"):
		vec, err = r.loadNumpyVector(filepath)
	case strings.HasSuffix(filepath, ".safetensors"):
		vec, err = r.loadSafeTensorsVector(filepath)
	default:
		return fmt.Errorf("unsupported file format: %s (expected .bin, .npy, or .safetensors)", filepath)
	}

	if err != nil {
		return fmt.Errorf("failed to load steering vector: %w", err)
	}

	// Validate size
	if len(vec) != r.hiddenSize {
		return fmt.Errorf("steering vector size mismatch: got %d, expected %d", len(vec), r.hiddenSize)
	}

	// Normalize the vector
	norm := r.calculateVectorNorm(vec)
	if norm == 0 {
		return fmt.Errorf("steering vector has zero norm")
	}
	for i := range vec {
		vec[i] /= norm
	}

	// Copy to internal storage
	copy(r.steeringVec, vec)

	logging.Logger.Sugar().Infow("Steering vector loaded successfully",
		"size", len(r.steeringVec),
		"norm", r.calculateVectorNorm(r.steeringVec),
		"format", filepath[strings.LastIndex(filepath, "."):],
	)

	return nil
}

// loadBinaryVector loads a steering vector from a raw binary file (.bin)
// Format: sequential float32 values
func (r *Reasoner) loadBinaryVector(filepath string) ([]float32, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// Check size
	expectedBytes := r.hiddenSize * 4 // 4 bytes per float32
	if len(data) != expectedBytes {
		return nil, fmt.Errorf("file size mismatch: got %d bytes, expected %d bytes (%d floats)",
			len(data), expectedBytes, r.hiddenSize)
	}

	// Convert bytes to float32 slice
	vec := make([]float32, r.hiddenSize)
	buf := bytes.NewReader(data)
	err = binary.Read(buf, binary.LittleEndian, &vec)
	if err != nil {
		return nil, fmt.Errorf("decode binary data: %w", err)
	}

	return vec, nil
}

// loadNumpyVector loads a steering vector from a NumPy .npy file
// Format: NumPy array saved with np.save()
func (r *Reasoner) loadNumpyVector(filepath string) ([]float32, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// Parse NumPy header
	// Magic bytes: \x93NUMPY
	if len(data) < 10 || !bytes.HasPrefix(data, []byte("\x93NUMPY")) {
		return nil, fmt.Errorf("invalid NumPy file: missing magic bytes")
	}

	// Read version (1 byte major, 1 byte minor)
	majorVersion := data[6]
	minorVersion := data[7]

	if majorVersion != 1 && majorVersion != 2 {
		return nil, fmt.Errorf("unsupported NumPy version: %d.%d", majorVersion, minorVersion)
	}

	// Read header length
	var headerLen int
	if majorVersion == 1 {
		headerLen = int(binary.LittleEndian.Uint16(data[8:10]))
	} else {
		headerLen = int(binary.LittleEndian.Uint32(data[8:12]))
	}

	headerStart := 8
	if majorVersion == 2 {
		headerStart = 12
	}

	// Parse header (Python dict format)
	headerEnd := headerStart + headerLen
	if headerEnd > len(data) {
		return nil, fmt.Errorf("invalid header length: %d", headerLen)
	}

	header := string(data[headerStart:headerEnd])

	// Extract dtype and shape
	// Header format: {'descr': '<f4', 'fortran_order': False, 'shape': (4096,), }
	if !strings.Contains(header, "'<f4'") && !strings.Contains(header, "\"<f4\"") {
		return nil, fmt.Errorf("unsupported dtype (expected float32): %s", header)
	}

	// Extract array data
	arrayData := data[headerEnd:]
	expectedBytes := r.hiddenSize * 4
	if len(arrayData) != expectedBytes {
		return nil, fmt.Errorf("array size mismatch: got %d bytes, expected %d bytes",
			len(arrayData), expectedBytes)
	}

	// Convert to float32 slice
	vec := make([]float32, r.hiddenSize)
	buf := bytes.NewReader(arrayData)
	err = binary.Read(buf, binary.LittleEndian, &vec)
	if err != nil {
		return nil, fmt.Errorf("decode NumPy array: %w", err)
	}

	return vec, nil
}

// loadSafeTensorsVector loads a steering vector from a SafeTensors file
// Format: SafeTensors format (JSON header + tensor data)
func (r *Reasoner) loadSafeTensorsVector(filepath string) ([]float32, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// SafeTensors format:
	// - 8 bytes: header length (uint64, little-endian)
	// - N bytes: JSON header
	// - M bytes: tensor data

	if len(data) < 8 {
		return nil, fmt.Errorf("file too small for SafeTensors format")
	}

	// Read header length
	headerLen := binary.LittleEndian.Uint64(data[0:8])
	if headerLen > uint64(len(data)-8) {
		return nil, fmt.Errorf("invalid header length: %d", headerLen)
	}

	// Parse JSON header
	headerData := data[8 : 8+headerLen]
	var header map[string]interface{}
	if err := json.Unmarshal(headerData, &header); err != nil {
		return nil, fmt.Errorf("parse JSON header: %w", err)
	}

	// Find the tensor (assume first tensor or look for "cot_vector" / "steering_vector")
	var tensorInfo map[string]interface{}
	for key, value := range header {
		if key == "__metadata__" {
			continue
		}
		if info, ok := value.(map[string]interface{}); ok {
			tensorInfo = info
			break
		}
	}

	if tensorInfo == nil {
		return nil, fmt.Errorf("no tensor found in SafeTensors file")
	}

	// Extract tensor metadata
	dtype, ok := tensorInfo["dtype"].(string)
	if !ok || dtype != "F32" {
		return nil, fmt.Errorf("unsupported dtype (expected F32): %v", dtype)
	}

	// Extract data offsets
	dataOffsets, ok := tensorInfo["data_offsets"].([]interface{})
	if !ok || len(dataOffsets) != 2 {
		return nil, fmt.Errorf("invalid data_offsets")
	}

	startOffset := uint64(dataOffsets[0].(float64))
	endOffset := uint64(dataOffsets[1].(float64))

	// Extract tensor data
	tensorStart := 8 + headerLen + startOffset
	tensorEnd := 8 + headerLen + endOffset
	tensorData := data[tensorStart:tensorEnd]

	// Convert to float32 slice
	expectedBytes := r.hiddenSize * 4
	if len(tensorData) != expectedBytes {
		return nil, fmt.Errorf("tensor size mismatch: got %d bytes, expected %d bytes",
			len(tensorData), expectedBytes)
	}

	vec := make([]float32, r.hiddenSize)
	buf := bytes.NewReader(tensorData)
	err = binary.Read(buf, binary.LittleEndian, &vec)
	if err != nil {
		return nil, fmt.Errorf("decode tensor data: %w", err)
	}

	return vec, nil
}

// GetStats returns statistics about the latent reasoner
func (r *Reasoner) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"enabled":       r.isEnabled,
		"hidden_size":   r.hiddenSize,
		"max_layers":    r.maxLayers,
		"default_gain":  r.defaultGain,
		"steering_norm": r.calculateVectorNorm(r.steeringVec),
		"has_advice":    r.currentAdvice != nil,
	}
}
