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
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
)

var (
	ErrEmptySteeringVector       = errors.New("empty steering vector")
	ErrSteeringVectorSize        = errors.New("steering vector size mismatch")
	ErrUnsupportedFileFormat     = errors.New("unsupported file format")
	ErrFileSizeMismatch          = errors.New("file size mismatch")
	ErrInvalidNumPyFile          = errors.New("invalid NumPy file")
	ErrUnsupportedNumPyVersion   = errors.New("unsupported NumPy version")
	ErrInvalidHeaderLength       = errors.New("invalid header length")
	ErrUnsupportedDType          = errors.New("unsupported dtype")
	ErrArraySizeMismatch         = errors.New("array size mismatch")
	ErrFileTooSmallForSafeTensor = errors.New("file too small for SafeTensors format")
	ErrNoTensorFound             = errors.New("no tensor found in SafeTensors file")
	ErrInvalidDataOffsets        = errors.New("invalid data_offsets")
	ErrTensorSizeMismatch        = errors.New("tensor size mismatch")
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

// FeatureHistory tracks temporal evolution of features for a session
type FeatureHistory struct {
	Features []map[string]float32 // Circular buffer of recent feature vectors
	MaxSize  int                  // Maximum history size
	Current  int                  // Current write position
}

// NewFeatureHistory creates a new feature history tracker
func NewFeatureHistory(maxSize int) *FeatureHistory {
	return &FeatureHistory{
		Features: make([]map[string]float32, 0, maxSize),
		MaxSize:  maxSize,
		Current:  0,
	}
}

// Add adds a feature vector to the history
func (fh *FeatureHistory) Add(features map[string]float32) {
	// Copy features to avoid mutation
	featureCopy := make(map[string]float32, len(features))
	for k, v := range features {
		featureCopy[k] = v
	}

	if len(fh.Features) < fh.MaxSize {
		// Still growing
		fh.Features = append(fh.Features, featureCopy)
	} else {
		// Overwrite oldest
		fh.Features[fh.Current] = featureCopy
	}

	fh.Current = (fh.Current + 1) % fh.MaxSize
}

// GetStability computes temporal stability metrics
func (fh *FeatureHistory) GetStability() map[string]float64 {
	metrics := make(map[string]float64)

	if len(fh.Features) < 2 {
		return metrics // Not enough history
	}

	// Compute per-feature standard deviation
	featureStats := make(map[string]*runningStats)
	for _, featureVec := range fh.Features {
		for fname, fval := range featureVec {
			if _, exists := featureStats[fname]; !exists {
				featureStats[fname] = &runningStats{}
			}
			featureStats[fname].add(float64(fval))
		}
	}

	// Compute overall drift: average standard deviation across features
	totalStdDev := 0.0
	featureCount := 0
	for fname, stats := range featureStats {
		stddev := stats.stdDev()
		metrics[fname+"_drift"] = stddev
		totalStdDev += stddev
		featureCount++
	}

	if featureCount > 0 {
		metrics["overall_drift"] = totalStdDev / float64(featureCount)
	}

	return metrics
}

// runningStats tracks mean and variance for incremental computation
type runningStats struct {
	count int
	mean  float64
	m2    float64 // Sum of squared differences from mean
}

func (rs *runningStats) add(value float64) {
	rs.count++
	delta := value - rs.mean
	rs.mean += delta / float64(rs.count)
	delta2 := value - rs.mean
	rs.m2 += delta * delta2
}

func (rs *runningStats) stdDev() float64 {
	if rs.count < 2 {
		return 0.0
	}
	variance := rs.m2 / float64(rs.count-1)
	return math.Sqrt(variance)
}

// Reasoner implements the latent reasoning policy and steering control
type Reasoner struct {
	// Configuration
	hiddenSize  int
	maxLayers   int
	defaultGain float32
	gain        gainScheduler
	steeringVec []float32 // Default steering vector

	// Runtime state
	currentAdvice *LatentAdvice
	isEnabled     bool
	lastFeatures  map[string]float32

	// Temporal tracking (for session-level stability)
	sessionFeatures map[string]*FeatureHistory // sessionID -> feature history
}

type gainScheduler struct {
	baseGain float32
}

func newGainScheduler(baseGain float32) gainScheduler {
	return gainScheduler{baseGain: baseGain}
}

func (g gainScheduler) applyFeatureRules(advice *LatentAdvice, features map[string]float32, maxLayers int) {
	if advice == nil || features == nil {
		return
	}

	if complexity, ok := features["complexity"]; ok {
		if complexity > 0.7 {
			advice.Gain = g.baseGain * 1.5
			advice.LayerStart = maxLayers / 3
			advice.LayerEnd = maxLayers - 1
			advice.Confidence = 0.8
			advice.Reason = "high_complexity"
		} else if complexity < 0.3 {
			advice.Gain = g.baseGain * 0.5
			advice.LayerStart = maxLayers * 2 / 3
			advice.LayerEnd = maxLayers - 1
			advice.Confidence = 0.3
			advice.Reason = "low_complexity"
		}
	}

	if mathScore, ok := features["math_indicators"]; ok && mathScore > 0.5 {
		advice.LayerStart = maxLayers / 2
		advice.LayerEnd = maxLayers - 1
		advice.Gain = g.baseGain * 1.2
		advice.Confidence = 0.9
		advice.Reason = "mathematical_content"
	}

	if reasoningScore, ok := features["reasoning_indicators"]; ok && reasoningScore > 0.6 {
		advice.LayerStart = maxLayers / 3
		advice.LayerEnd = maxLayers - 1
		advice.Gain = g.baseGain * 1.3
		advice.Confidence = 0.85
		advice.Reason = "strong_reasoning"
	}
}

func (g gainScheduler) applyQueryTypeRules(advice *LatentAdvice, queryType QueryType, maxLayers int) {
	if advice == nil {
		return
	}

	switch queryType {
	case QueryTypeMath:
		advice.Gain = float32(math.Max(float64(g.baseGain*0.4), 0.02))
		advice.LayerStart = maxLayers * 3 / 4
		advice.LayerEnd = maxLayers - 1
		advice.Confidence *= 0.9
	case QueryTypeFactual:
		advice.Gain = float32(math.Max(float64(g.baseGain*0.6), 0.03))
		advice.LayerStart = maxLayers * 2 / 3
		advice.LayerEnd = maxLayers - 1
	case QueryTypeDefinition:
		advice.Gain = float32(math.Min(float64(g.baseGain*1.2), 0.4))
		advice.LayerStart = maxLayers / 2
		advice.LayerEnd = maxLayers - 1
	case QueryTypeReasoning:
		advice.Gain = float32(math.Min(float64(g.baseGain*1.6), 0.6))
		advice.LayerStart = maxLayers / 4
		advice.LayerEnd = maxLayers - 1
		advice.Confidence = float32(math.Min(float64(advice.Confidence*1.1), 0.95))
	case QueryTypeCreative:
		advice.Gain = float32(math.Min(float64(g.baseGain*1.1), 0.45))
		advice.LayerStart = maxLayers / 2
		advice.LayerEnd = maxLayers - 1
	}
}

// NewReasoner creates a new latent reasoner instance
func NewReasoner(hiddenSize, maxLayers int) *Reasoner {
	r := &Reasoner{
		hiddenSize:      hiddenSize,
		maxLayers:       maxLayers,
		defaultGain:     0.1,
		gain:            newGainScheduler(0.1),
		isEnabled:       true,
		sessionFeatures: make(map[string]*FeatureHistory),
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

// Advise generates steering advice based on query context and task type
func (r *Reasoner) Advise(queryText string, topK int, queryType QueryType) (LatentAdvice, error) {
	if !r.isEnabled {
		return LatentAdvice{Gain: 0.0}, nil
	}

	// Analyze query characteristics
	features := r.featurize(queryText, topK)
	r.lastFeatures = copyFeatureMap(features)
	advice := r.generateAdvice(queryText, topK, features)
	advice.Reason = advice.Reason + "_" + queryType.String()

	r.gain.applyQueryTypeRules(&advice, queryType, r.maxLayers)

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

// LastFeatures returns a copy of the most recent feature vector used for advice.
func (r *Reasoner) LastFeatures() map[string]float32 {
	if r == nil || r.lastFeatures == nil {
		return nil
	}
	return copyFeatureMap(r.lastFeatures)
}

// TrackFeatureStability tracks features for temporal stability analysis
// Call this after generating advice to build session history
func (r *Reasoner) TrackFeatureStability(sessionID string, features map[string]float32) {
	if sessionID == "" {
		return // No session tracking for empty IDs
	}

	// Get or create feature history for this session
	history, exists := r.sessionFeatures[sessionID]
	if !exists {
		history = NewFeatureHistory(10) // Keep last 10 queries
		r.sessionFeatures[sessionID] = history
	}

	// Add features to history
	history.Add(features)

	// Log stability metrics if we have enough history
	if len(history.Features) >= 2 {
		stability := history.GetStability()
		if overallDrift, ok := stability["overall_drift"]; ok {
			logging.Logger.Sugar().Debugw("Session feature stability",
				"session_id", sessionID,
				"overall_drift", overallDrift,
				"history_size", len(history.Features),
			)

			// Warn if drift is high (unstable features)
			if overallDrift > 0.5 {
				logging.Logger.Sugar().Warnw("High feature drift detected in session",
					"session_id", sessionID,
					"overall_drift", overallDrift,
					"recommendation", "Query characteristics varying significantly; consider session-level smoothing",
				)
			}
		}
	}
}

// GetSessionStability returns temporal stability metrics for a session
func (r *Reasoner) GetSessionStability(sessionID string) map[string]float64 {
	history, exists := r.sessionFeatures[sessionID]
	if !exists {
		return nil
	}
	return history.GetStability()
}

// ClearSessionHistory clears feature history for a session
func (r *Reasoner) ClearSessionHistory(sessionID string) {
	delete(r.sessionFeatures, sessionID)
}

func copyFeatureMap(src map[string]float32) map[string]float32 {
	if src == nil {
		return nil
	}
	dest := make(map[string]float32, len(src))
	for k, v := range src {
		dest[k] = v
	}
	return dest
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

	// Keep scheduler aligned with the latest default gain.
	r.gain.baseGain = r.defaultGain

	// Copy default steering vector
	copy(advice.Vec, r.steeringVec)

	r.gain.applyFeatureRules(&advice, features, r.maxLayers)

	r.finalizeAdvice(&advice)

	return advice
}

// finalizeAdvice enforces safe bounds on layer indices and gain.
func (r *Reasoner) finalizeAdvice(advice *LatentAdvice) {
	if advice == nil {
		return
	}

	if advice.LayerStart < 0 {
		advice.LayerStart = 0
	}
	if advice.LayerEnd >= r.maxLayers {
		advice.LayerEnd = r.maxLayers - 1
	}
	if advice.LayerStart > advice.LayerEnd {
		advice.LayerStart = advice.LayerEnd
	}
	advice.Gain = clampFloat32(advice.Gain, 0, 1)
}

// ApplyAdvice applies the steering advice to the llama.cpp steering system
func (r *Reasoner) ApplyAdvice(advice LatentAdvice) error {
	if len(advice.Vec) == 0 {
		return ErrEmptySteeringVector
	}

	if len(advice.Vec) != r.hiddenSize {
		return fmt.Errorf("%w: got %d, expected %d",
			ErrSteeringVectorSize, len(advice.Vec), r.hiddenSize)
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
	r.gain = newGainScheduler(r.defaultGain)
	logging.Logger.Sugar().Infow("Latent reasoner default gain updated", "gain", gain)
}

// IsEnabled returns whether the latent reasoner is enabled
func (r *Reasoner) IsEnabled() bool {
	return r.isEnabled
}

// SetSteeringVector sets a custom steering vector
func (r *Reasoner) SetSteeringVector(vec []float32) error {
	if len(vec) != r.hiddenSize {
		return fmt.Errorf("%w: got %d, expected %d",
			ErrSteeringVectorSize, len(vec), r.hiddenSize)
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

// normalizeInPlace scales vec to unit norm and returns the original norm.
func normalizeInPlace(vec []float32) (float32, error) {
	var sum float64
	for _, v := range vec {
		sum += float64(v * v)
	}

	norm := float32(math.Sqrt(sum))
	if norm == 0 {
		return 0, ErrZeroNormVector
	}

	inv := 1 / norm
	for i := range vec {
		vec[i] *= inv
	}

	return norm, nil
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
		return fmt.Errorf("%w: %s (expected .bin, .npy, or .safetensors)", ErrUnsupportedFileFormat, filepath)
	}

	if err != nil {
		return fmt.Errorf("failed to load steering vector: %w", err)
	}

	// Validate size
	if len(vec) != r.hiddenSize {
		return fmt.Errorf("%w: got %d, expected %d", ErrSteeringVectorSize, len(vec), r.hiddenSize)
	}

	// Normalize the vector
	if _, err := normalizeInPlace(vec); err != nil {
		return err
	}

	// Copy to internal storage
	copy(r.steeringVec, vec)

	// Compute efficiency metrics
	efficiency, effMetrics := r.ComputeSteeringEfficiency(r.steeringVec)

	logging.Logger.Sugar().Infow("Steering vector loaded successfully",
		"size", len(r.steeringVec),
		"norm", r.calculateVectorNorm(r.steeringVec),
		"format", filepath[strings.LastIndex(filepath, "."):],
		"efficiency_score", efficiency,
		"sparsity", effMetrics["sparsity"],
		"norm_stability", effMetrics["norm_stability"],
		"effective_rank", effMetrics["effective_rank"],
		"max_magnitude", effMetrics["max_magnitude"],
	)

	// Warn if efficiency is low
	if efficiency < 0.3 {
		logging.Logger.Sugar().Warnw("Loaded steering vector has low efficiency",
			"efficiency", efficiency,
			"filepath", filepath,
			"recommendation", "Consider using a sparser vector for better interpretability and stability",
		)
	}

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
		return nil, fmt.Errorf("%w: got %d bytes, expected %d bytes (%d floats)",
			ErrFileSizeMismatch, len(data), expectedBytes, r.hiddenSize)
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
		return nil, ErrInvalidNumPyFile
	}

	// Read version (1 byte major, 1 byte minor)
	majorVersion := data[6]
	minorVersion := data[7]

	if majorVersion != 1 && majorVersion != 2 {
		return nil, fmt.Errorf("%w: %d.%d", ErrUnsupportedNumPyVersion, majorVersion, minorVersion)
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
		return nil, fmt.Errorf("%w: %d", ErrInvalidHeaderLength, headerLen)
	}

	header := string(data[headerStart:headerEnd])

	// Extract dtype and shape
	// Header format: {'descr': '<f4', 'fortran_order': False, 'shape': (4096,), }
	if !strings.Contains(header, "'<f4'") && !strings.Contains(header, "\"<f4\"") {
		return nil, fmt.Errorf("%w (expected float32): %s", ErrUnsupportedDType, header)
	}

	// Extract array data
	arrayData := data[headerEnd:]
	expectedBytes := r.hiddenSize * 4
	if len(arrayData) != expectedBytes {
		return nil, fmt.Errorf("%w: got %d bytes, expected %d bytes",
			ErrArraySizeMismatch, len(arrayData), expectedBytes)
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
		return nil, ErrFileTooSmallForSafeTensor
	}

	// Read header length
	headerLen := binary.LittleEndian.Uint64(data[0:8])
	if headerLen > uint64(len(data)-8) {
		return nil, fmt.Errorf("%w: %d", ErrInvalidHeaderLength, headerLen)
	}

	// Parse JSON header
	headerData := data[8 : 8+headerLen]
	var header map[string]any
	if err := json.Unmarshal(headerData, &header); err != nil {
		return nil, fmt.Errorf("parse JSON header: %w", err)
	}

	// Find the tensor (assume first tensor or look for "cot_vector" / "steering_vector")
	var tensorInfo map[string]any
	for key, value := range header {
		if key == "__metadata__" {
			continue
		}
		if info, ok := value.(map[string]any); ok {
			tensorInfo = info
			break
		}
	}

	if tensorInfo == nil {
		return nil, ErrNoTensorFound
	}

	// Extract tensor metadata
	dtype, ok := tensorInfo["dtype"].(string)
	if !ok || dtype != "F32" {
		return nil, fmt.Errorf("%w (expected F32): %v", ErrUnsupportedDType, dtype)
	}

	// Extract data offsets
	dataOffsets, ok := tensorInfo["data_offsets"].([]any)
	if !ok || len(dataOffsets) != 2 {
		return nil, ErrInvalidDataOffsets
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
		return nil, fmt.Errorf("%w: got %d bytes, expected %d bytes",
			ErrTensorSizeMismatch, len(tensorData), expectedBytes)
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
func (r *Reasoner) GetStats() map[string]any {
	stats := map[string]any{
		"enabled":       r.isEnabled,
		"hidden_size":   r.hiddenSize,
		"max_layers":    r.maxLayers,
		"default_gain":  r.defaultGain,
		"steering_norm": r.calculateVectorNorm(r.steeringVec),
		"has_advice":    r.currentAdvice != nil,
	}

	// Add efficiency metrics if steering vector is loaded
	if len(r.steeringVec) > 0 && r.calculateVectorNorm(r.steeringVec) > 0 {
		efficiency, metrics := r.ComputeSteeringEfficiency(r.steeringVec)
		stats["steering_efficiency"] = efficiency
		stats["efficiency_metrics"] = metrics
	}

	return stats
}

// ComputeSteeringEfficiency computes quality metrics for a steering vector
// Returns overall efficiency score (0-1) and detailed metrics
//
// Based on "Evaluating Latent Space Efficiency via Coupling-Matrix" (arXiv:2509.06314)
// and sparse autoencoder literature from 2025 research.
//
// Metrics computed:
// - sparsity: Fraction of near-zero elements (higher is better for interpretability)
// - norm_stability: Variance of element magnitudes (lower is better for stability)
// - max_magnitude: Largest element value (bounded check for safety)
// - effective_rank: Approximate rank via singular value distribution
func (r *Reasoner) ComputeSteeringEfficiency(vec []float32) (score float64, metrics map[string]float64) {
	metrics = make(map[string]float64)

	if len(vec) == 0 {
		return 0.0, metrics
	}

	// 1. Sparsity: What fraction of elements are effectively zero?
	// Threshold at 1% of max magnitude
	maxMag := float32(0.0)
	for _, v := range vec {
		if absVal := abs32(v); absVal > maxMag {
			maxMag = absVal
		}
	}
	metrics["max_magnitude"] = float64(maxMag)

	threshold := maxMag * 0.01
	zeroCount := 0
	for _, v := range vec {
		if abs32(v) < threshold {
			zeroCount++
		}
	}
	sparsity := float64(zeroCount) / float64(len(vec))
	metrics["sparsity"] = sparsity

	// 2. Norm stability: How uniform are the non-zero magnitudes?
	// Lower variance = more stable, less prone to dominance by single features
	nonZeroVals := make([]float32, 0, len(vec)-zeroCount)
	for _, v := range vec {
		if abs32(v) >= threshold {
			nonZeroVals = append(nonZeroVals, abs32(v))
		}
	}

	if len(nonZeroVals) > 0 {
		mean := float32(0.0)
		for _, v := range nonZeroVals {
			mean += v
		}
		mean /= float32(len(nonZeroVals))

		variance := float32(0.0)
		for _, v := range nonZeroVals {
			diff := v - mean
			variance += diff * diff
		}
		variance /= float32(len(nonZeroVals))

		// Normalize by mean to get coefficient of variation
		cv := variance / (mean * mean)
		metrics["norm_stability"] = 1.0 / (1.0 + float64(cv)) // Invert so higher is better
	} else {
		metrics["norm_stability"] = 0.0
	}

	// 3. Effective rank: Approximate via normalized magnitudes
	// Higher effective rank = more distributed information
	if len(nonZeroVals) > 0 {
		// Normalize non-zero values to sum to 1 (like singular value distribution)
		totalMag := float32(0.0)
		for _, v := range nonZeroVals {
			totalMag += v
		}

		entropy := float64(0.0)
		for _, v := range nonZeroVals {
			p := float64(v / totalMag)
			if p > 0 {
				entropy -= p * math.Log2(p)
			}
		}

		// Effective rank = 2^entropy / len(vec)
		// Normalize to 0-1 range
		maxEntropy := math.Log2(float64(len(vec)))
		metrics["effective_rank"] = entropy / maxEntropy
	} else {
		metrics["effective_rank"] = 0.0
	}

	// 4. Overall efficiency score: weighted combination
	// Weights based on empirical importance from SAE literature
	// - Sparsity: 0.4 (most important for interpretability)
	// - Stability: 0.3 (important for robustness)
	// - Effective rank: 0.3 (important for information content)
	score = 0.4*sparsity + 0.3*metrics["norm_stability"] + 0.3*metrics["effective_rank"]

	// Safety penalty: if max magnitude is extreme (>10.0), reduce score
	if maxMag > 10.0 {
		penalty := math.Min(1.0, float64(maxMag)/100.0)
		score *= (1.0 - penalty)
		metrics["safety_penalty"] = penalty
	}

	return score, metrics
}

// abs32 returns the absolute value of a float32
func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func clampFloat32(value, minVal, maxVal float32) float32 {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}
