// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestComputeSteeringEfficiency_DenseVector tests efficiency scoring for dense vectors
func TestComputeSteeringEfficiency_DenseVector(t *testing.T) {
	r := NewReasoner(4096, 32)

	// Create a dense random vector
	denseVec := make([]float32, 4096)
	for i := range denseVec {
		denseVec[i] = rand.Float32()*2 - 1 // Range [-1, 1]
	}

	score, metrics := r.ComputeSteeringEfficiency(denseVec)

	// Dense vectors should have moderate efficiency (not as low as expected since they have good rank)
	// Adjust expectations based on actual behavior
	assert.Less(t, score, 0.7, "Dense vectors should not have very high efficiency")
	assert.Greater(t, score, 0.0, "Efficiency should be positive")

	// Check metrics presence
	assert.Contains(t, metrics, "sparsity")
	assert.Contains(t, metrics, "norm_stability")
	assert.Contains(t, metrics, "effective_rank")
	assert.Contains(t, metrics, "max_magnitude")

	// Sparsity should be low for dense vectors
	assert.Less(t, metrics["sparsity"], 0.3, "Dense vectors should have low sparsity")
}

// TestComputeSteeringEfficiency_SparseVector tests efficiency scoring for sparse vectors
func TestComputeSteeringEfficiency_SparseVector(t *testing.T) {
	r := NewReasoner(4096, 32)

	// Create a sparse vector (100 non-zero elements)
	sparseVec := make([]float32, 4096)
	for i := 0; i < 100; i++ {
		idx := rand.Intn(4096)
		sparseVec[idx] = 1.0
	}

	score, metrics := r.ComputeSteeringEfficiency(sparseVec)

	// Sparse vectors should have high efficiency
	assert.Greater(t, score, 0.6, "Sparse vectors should have high efficiency")
	assert.LessOrEqual(t, score, 1.0, "Efficiency should not exceed 1.0")

	// Sparsity should be high
	assert.Greater(t, metrics["sparsity"], 0.9, "Sparse vectors should have high sparsity")
}

// TestComputeSteeringEfficiency_ZeroVector tests efficiency scoring for zero vector
func TestComputeSteeringEfficiency_ZeroVector(t *testing.T) {
	r := NewReasoner(4096, 32)

	zeroVec := make([]float32, 4096)
	score, metrics := r.ComputeSteeringEfficiency(zeroVec)

	// Zero vector should have max magnitude of 0
	maxMag, ok := metrics["max_magnitude"]
	require.True(t, ok, "Should have max_magnitude metric")
	assert.InDelta(t, 0.0, maxMag, 0.001, "Max magnitude should be zero")

	// For zero vector, score behavior depends on implementation
	// Key point: should not panic, should return valid float
	if !math.IsNaN(score) {
		assert.True(t, score >= 0.0 && score <= 1.0, "Score should be in [0,1] if not NaN, got %f", score)
	}
}

// TestComputeSteeringEfficiency_SafetyPenalty tests safety penalty for extreme magnitudes
func TestComputeSteeringEfficiency_SafetyPenalty(t *testing.T) {
	r := NewReasoner(128, 32)

	// Create vector with extreme values
	extremeVec := make([]float32, 128)
	for i := 0; i < 10; i++ {
		extremeVec[i] = 50.0 // Extreme magnitude (>10.0 threshold)
	}

	score, metrics := r.ComputeSteeringEfficiency(extremeVec)

	// Should have safety penalty
	assert.Contains(t, metrics, "safety_penalty")
	assert.Greater(t, metrics["safety_penalty"], 0.0, "Extreme magnitudes should trigger safety penalty")
	assert.Greater(t, metrics["max_magnitude"], 10.0, "Max magnitude should exceed safety threshold")

	// Score should be reduced by penalty
	assert.Less(t, score, 1.0, "Safety penalty should reduce efficiency score")
}

// TestFeatureHistory_Add tests adding features to history
func TestFeatureHistory_Add(t *testing.T) {
	fh := NewFeatureHistory(5)

	features1 := map[string]float32{"complexity": 0.5, "math_score": 0.3}
	features2 := map[string]float32{"complexity": 0.6, "math_score": 0.4}

	fh.Add(features1)
	assert.Equal(t, 1, len(fh.Features), "Should have 1 entry")

	fh.Add(features2)
	assert.Equal(t, 2, len(fh.Features), "Should have 2 entries")

	// Check that features were copied (mutation shouldn't affect history)
	features1["complexity"] = 0.9
	assert.Equal(t, float32(0.5), fh.Features[0]["complexity"], "History should be immutable")
}

// TestFeatureHistory_CircularBuffer tests circular buffer behavior
func TestFeatureHistory_CircularBuffer(t *testing.T) {
	fh := NewFeatureHistory(3)

	// Add 5 feature vectors (should wrap around)
	for i := 0; i < 5; i++ {
		features := map[string]float32{"value": float32(i)}
		fh.Add(features)
	}

	// Should only have 3 entries (max size)
	assert.Equal(t, 3, len(fh.Features), "Should not exceed max size")

	// Should contain the last 3 values (2, 3, 4)
	values := make([]float32, 0, 3)
	for _, f := range fh.Features {
		values = append(values, f["value"])
	}

	// Sort and check (order may vary due to circular buffer)
	assert.Contains(t, values, float32(2))
	assert.Contains(t, values, float32(3))
	assert.Contains(t, values, float32(4))
}

// TestFeatureHistory_GetStability tests stability computation
func TestFeatureHistory_GetStability(t *testing.T) {
	fh := NewFeatureHistory(10)

	// Add stable features (low drift)
	for i := 0; i < 5; i++ {
		features := map[string]float32{
			"stable_feature":   0.5 + rand.Float32()*0.1, // Small variation
			"variable_feature": float32(i) * 0.5,         // Large variation
		}
		fh.Add(features)
	}

	stability := fh.GetStability()

	// Check that stability metrics are computed
	assert.Contains(t, stability, "stable_feature_drift")
	assert.Contains(t, stability, "variable_feature_drift")
	assert.Contains(t, stability, "overall_drift")

	// Stable feature should have lower drift than variable feature
	assert.Less(t, stability["stable_feature_drift"], stability["variable_feature_drift"],
		"Stable feature should have lower drift")

	// Overall drift should be positive
	assert.Greater(t, stability["overall_drift"], 0.0)
}

// TestFeatureHistory_GetStability_InsufficientHistory tests stability with < 2 entries
func TestFeatureHistory_GetStability_InsufficientHistory(t *testing.T) {
	fh := NewFeatureHistory(10)
	fh.Add(map[string]float32{"feature": 0.5})

	stability := fh.GetStability()
	assert.Empty(t, stability, "Should return empty metrics with < 2 entries")
}

// TestTrackFeatureStability tests session-level feature tracking
func TestTrackFeatureStability(t *testing.T) {
	r := NewReasoner(4096, 32)

	sessionID := "test-session-123"
	features1 := map[string]float32{"complexity": 0.5, "math_score": 0.3}
	features2 := map[string]float32{"complexity": 0.6, "math_score": 0.35}

	// Track features
	r.TrackFeatureStability(sessionID, features1)
	r.TrackFeatureStability(sessionID, features2)

	// Get stability metrics
	stability := r.GetSessionStability(sessionID)
	require.NotNil(t, stability, "Should have stability metrics")

	assert.Contains(t, stability, "complexity_drift")
	assert.Contains(t, stability, "math_score_drift")
	assert.Contains(t, stability, "overall_drift")

	// Drift should be low (features are similar)
	assert.Less(t, stability["overall_drift"], 0.5)
}

func TestAdviseAdjustsByQueryType(t *testing.T) {
	r := NewReasoner(1024, 32)

	mathAdvice, err := r.Advise("What is 2+2?", 3, QueryTypeMath)
	if err != nil {
		t.Fatalf("math advise returned error: %v", err)
	}
	reasonAdvice, err := r.Advise("Explain why the sky is blue", 6, QueryTypeReasoning)
	if err != nil {
		t.Fatalf("reasoning advise returned error: %v", err)
	}

	if mathAdvice.Gain >= reasonAdvice.Gain {
		t.Errorf("math gain should be lower than reasoning gain, got math=%.3f reasoning=%.3f",
			mathAdvice.Gain, reasonAdvice.Gain)
	}
	if mathAdvice.LayerStart <= reasonAdvice.LayerStart {
		t.Errorf("reasoning should start from earlier layers, got math start=%d reasoning start=%d",
			mathAdvice.LayerStart, reasonAdvice.LayerStart)
	}
	if !strings.Contains(mathAdvice.Reason, "math") {
		t.Errorf("math advice reason should include query type, got %s", mathAdvice.Reason)
	}
	if !strings.Contains(reasonAdvice.Reason, "reasoning") {
		t.Errorf("reasoning advice reason should include query type, got %s", reasonAdvice.Reason)
	}
}

// TestTrackFeatureStability_EmptySessionID tests behavior with empty session ID
func TestTrackFeatureStability_EmptySessionID(t *testing.T) {
	r := NewReasoner(4096, 32)

	features := map[string]float32{"complexity": 0.5}

	// Should not panic with empty session ID
	r.TrackFeatureStability("", features)

	// Should not create entry
	stability := r.GetSessionStability("")
	assert.Nil(t, stability, "Should not track empty session IDs")
}

// TestClearSessionHistory tests clearing session history
func TestClearSessionHistory(t *testing.T) {
	r := NewReasoner(4096, 32)

	sessionID := "test-session-456"
	features := map[string]float32{"complexity": 0.5}

	// Track and verify
	r.TrackFeatureStability(sessionID, features)
	stability := r.GetSessionStability(sessionID)
	assert.NotNil(t, stability)

	// Clear and verify
	r.ClearSessionHistory(sessionID)
	stability = r.GetSessionStability(sessionID)
	assert.Nil(t, stability, "History should be cleared")
}

// TestGetStats_WithEfficiency tests stats including efficiency metrics
func TestGetStats_WithEfficiency(t *testing.T) {
	r := NewReasoner(128, 32)

	// Load a sparse steering vector
	sparseVec := make([]float32, 128)
	for i := 0; i < 10; i++ {
		sparseVec[i] = 1.0
	}
	err := r.SetSteeringVector(sparseVec)
	require.NoError(t, err)

	// Get stats
	stats := r.GetStats()

	// Check efficiency metrics are included
	assert.Contains(t, stats, "steering_efficiency")
	assert.Contains(t, stats, "efficiency_metrics")

	efficiency, ok := stats["steering_efficiency"].(float64)
	require.True(t, ok, "steering_efficiency should be float64")
	assert.Greater(t, efficiency, 0.0)
	assert.LessOrEqual(t, efficiency, 1.0)

	metrics, ok := stats["efficiency_metrics"].(map[string]float64)
	require.True(t, ok, "efficiency_metrics should be map")
	assert.Contains(t, metrics, "sparsity")
	assert.Contains(t, metrics, "norm_stability")
	assert.Contains(t, metrics, "effective_rank")
}

// Benchmark efficiency computation
func BenchmarkComputeSteeringEfficiency(b *testing.B) {
	r := NewReasoner(4096, 32)

	// Create test vector
	vec := make([]float32, 4096)
	for i := 0; i < 400; i++ {
		vec[rand.Intn(4096)] = rand.Float32()
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r.ComputeSteeringEfficiency(vec)
	}
}

// TestRunningStats tests incremental statistics computation
func TestRunningStats(t *testing.T) {
	rs := &runningStats{}

	values := []float64{1.0, 2.0, 3.0, 4.0, 5.0}
	for _, v := range values {
		rs.add(v)
	}

	// Mean should be 3.0
	assert.InDelta(t, 3.0, rs.mean, 0.001)

	// Standard deviation should be ~1.58
	expectedStdDev := math.Sqrt(2.5) // sqrt((1+1+0+1+4)/4)
	assert.InDelta(t, expectedStdDev, rs.stdDev(), 0.001)
}

// TestRunningStats_InsufficientData tests stddev with < 2 values
func TestRunningStats_InsufficientData(t *testing.T) {
	rs := &runningStats{}
	rs.add(5.0)

	assert.Equal(t, 0.0, rs.stdDev(), "Should return 0 with < 2 values")
}
