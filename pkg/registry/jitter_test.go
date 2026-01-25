// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package registry

import (
	"testing"
	"time"
)

func TestCalculateHeartbeatJitter(t *testing.T) {
	tests := []struct {
		name         string
		baseInterval time.Duration
		instanceID   string
		wantMin      time.Duration
		wantMax      time.Duration
	}{
		{
			name:         "10s base interval with jitter",
			baseInterval: 10 * time.Second,
			instanceID:   "worker-small-123",
			wantMin:      9 * time.Second,
			wantMax:      11 * time.Second,
		},
		{
			name:         "30s base interval with jitter",
			baseInterval: 30 * time.Second,
			instanceID:   "orchestrator-prod-1",
			wantMin:      27 * time.Second,
			wantMax:      33 * time.Second,
		},
		{
			name:         "1s base interval (edge case)",
			baseInterval: 1 * time.Second,
			instanceID:   "test-worker-1",
			wantMin:      900 * time.Millisecond,
			wantMax:      1100 * time.Millisecond,
		},
		{
			name:         "very short interval (no jitter)",
			baseInterval: 500 * time.Millisecond,
			instanceID:   "fast-worker",
			wantMin:      500 * time.Millisecond,
			wantMax:      500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run multiple times to verify randomness component
			for i := 0; i < 10; i++ {
				got := CalculateHeartbeatJitter(tt.baseInterval, tt.instanceID)

				if got < tt.wantMin || got > tt.wantMax {
					t.Errorf("CalculateHeartbeatJitter() = %v, want range [%v, %v]",
						got, tt.wantMin, tt.wantMax)
				}
			}
		})
	}
}

func TestCalculateHeartbeatJitter_Deterministic(t *testing.T) {
	// Test that deterministic component is stable across calls
	baseInterval := 10 * time.Second
	instanceID := "stable-worker-42"

	// Collect 100 samples
	samples := make([]time.Duration, 100)
	for i := 0; i < 100; i++ {
		samples[i] = CalculateHeartbeatJitter(baseInterval, instanceID)
	}

	// Verify all values are within ±10% range
	minExpected := 9 * time.Second
	maxExpected := 11 * time.Second

	for i, sample := range samples {
		if sample < minExpected || sample > maxExpected {
			t.Errorf("Sample %d: got %v, want range [%v, %v]",
				i, sample, minExpected, maxExpected)
		}
	}

	// Verify samples are NOT all identical (random component working)
	allSame := true
	first := samples[0]
	for _, sample := range samples[1:] {
		if sample != first {
			allSame = false
			break
		}
	}

	if allSame {
		t.Error("All samples identical - random component not working")
	}
}

func TestCalculateHeartbeatJitter_Distribution(t *testing.T) {
	// Test that jitter distributes values across the range
	baseInterval := 10 * time.Second
	instanceID := "distribution-test"

	// Collect 1000 samples
	samples := make([]time.Duration, 1000)
	for i := 0; i < 1000; i++ {
		samples[i] = CalculateHeartbeatJitter(baseInterval, instanceID)
	}

	// Count samples in lower/upper half
	lowerCount := 0
	upperCount := 0
	midpoint := baseInterval

	for _, sample := range samples {
		if sample < midpoint {
			lowerCount++
		} else {
			upperCount++
		}
	}

	// Should be roughly balanced (allow 30-70% range for deterministic component + randomness)
	// Note: Deterministic component from hash can shift the midpoint, so we allow wider range
	lowerRatio := float64(lowerCount) / float64(len(samples))
	if lowerRatio < 0.3 || lowerRatio > 0.7 {
		t.Errorf("Distribution heavily skewed: lower=%d (%.1f%%), upper=%d (%.1f%%)",
			lowerCount, lowerRatio*100, upperCount, (1-lowerRatio)*100)
	}
}

func TestCalculateHeartbeatJitter_SameInstance(t *testing.T) {
	// Test that deterministic component is same for same instance ID
	baseInterval := 10 * time.Second
	instanceID := "consistent-worker"

	// Calculate deterministic component (use test helper)
	result1 := calculateJitterForTest(baseInterval, instanceID)
	result2 := calculateJitterForTest(baseInterval, instanceID)

	if result1 != result2 {
		t.Errorf("Deterministic jitter not consistent: got %v and %v", result1, result2)
	}
}

func TestCalculateHeartbeatJitter_DifferentInstances(t *testing.T) {
	// Test that different instance IDs produce different deterministic offsets
	baseInterval := 10 * time.Second

	instances := []string{
		"worker-1",
		"worker-2",
		"worker-3",
		"orchestrator-1",
		"orchestrator-2",
	}

	results := make(map[string]time.Duration)

	for _, instanceID := range instances {
		result := calculateJitterForTest(baseInterval, instanceID)
		results[instanceID] = result

		// Verify in range
		if result < 9*time.Second || result > 11*time.Second {
			t.Errorf("Instance %s: got %v, want range [9s, 11s]", instanceID, result)
		}
	}

	// Verify not all identical (hash function working)
	uniqueValues := make(map[time.Duration]bool)
	for _, result := range results {
		uniqueValues[result] = true
	}

	if len(uniqueValues) < 3 {
		t.Errorf("Too few unique values (%d), hash collision suspected: %v",
			len(uniqueValues), results)
	}
}

func TestCalculateJitterForTest(t *testing.T) {
	// Test deterministic test helper
	baseInterval := 10 * time.Second
	instanceID := "test-worker"

	result1 := calculateJitterForTest(baseInterval, instanceID)
	result2 := calculateJitterForTest(baseInterval, instanceID)

	// Should be exactly identical (deterministic)
	if result1 != result2 {
		t.Errorf("Test helper not deterministic: got %v and %v", result1, result2)
	}

	// Should be within ±10% range
	if result1 < 9*time.Second || result1 > 11*time.Second {
		t.Errorf("Test helper result out of range: got %v, want [9s, 11s]", result1)
	}
}

// Benchmark jitter calculation performance
func BenchmarkCalculateHeartbeatJitter(b *testing.B) {
	baseInterval := 10 * time.Second
	instanceID := "benchmark-worker"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CalculateHeartbeatJitter(baseInterval, instanceID)
	}
}

func BenchmarkCalculateJitterForTest(b *testing.B) {
	baseInterval := 10 * time.Second
	instanceID := "benchmark-worker"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		calculateJitterForTest(baseInterval, instanceID)
	}
}
