// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package registry

import (
	"hash/fnv"
	"math/rand/v2"
	"time"
)

// CalculateHeartbeatJitter calculates jitter for heartbeat intervals using Equal Jitter pattern.
//
// Pattern: Equal Jitter (50% deterministic + 50% random)
//   - Deterministic component: Based on instance ID hash (predictable, testable)
//   - Random component: True randomness (prevents synchronized bursts)
//
// Research Foundation:
//   - AWS Architecture Blog: Exponential Backoff and Jitter (2015)
//   - Consul: Anti-entropy with staggered periodic sync
//   - Google SRE Book: Handling Overload (Chapter 21)
//
// Why Equal Jitter?
//   - Better than Full Jitter: More predictable minimum interval
//   - Better than Deterministic: Breaks synchronization patterns
//   - Simpler than Decorrelated: Easier to reason about and test
//
// Parameters:
//   - baseInterval: Base heartbeat interval (e.g., 10s)
//   - instanceID: Unique instance identifier for deterministic component
//
// Returns:
//   - Jittered interval in range [baseInterval-10%, baseInterval+10%]
//
// Example:
//
//	interval := CalculateHeartbeatJitter(10*time.Second, "worker-small-123")
//	// Returns: 9.0s - 11.0s
//	// Same instanceID → same deterministic offset
//	// Random component changes each call
//
// Thread Safety: Safe for concurrent use (uses local variables only)
func CalculateHeartbeatJitter(baseInterval time.Duration, instanceID string) time.Duration {
	// No jitter for very short intervals (< 1s)
	if baseInterval < time.Second {
		return baseInterval
	}

	// Jitter range: ±10% of base interval
	jitterRange := baseInterval / 10
	if jitterRange == 0 {
		jitterRange = time.Second // Safety fallback
	}

	// Deterministic component (50%): FNV-1a hash of instance ID
	// Why FNV-1a? Fast, good distribution, no crypto needed
	h := fnv.New64a()
	h.Write([]byte(instanceID))
	hash := h.Sum64()
	deterministicOffset := int64(hash % uint64(jitterRange/2))

	// Random component (50%): crypto/rand-quality randomness
	randomOffset := rand.Int64N(int64(jitterRange / 2))

	// Combine offsets: center around base interval
	// Formula: base + (det + rand) - jitterRange/2
	// Result: [base - jitterRange, base + jitterRange]
	totalOffset := (deterministicOffset + randomOffset) - int64(jitterRange/2)
	jitteredInterval := baseInterval + time.Duration(totalOffset)

	// Safety bounds: ensure ±10% range
	minInterval := baseInterval - jitterRange
	maxInterval := baseInterval + jitterRange

	if jitteredInterval < minInterval {
		return minInterval
	}
	if jitteredInterval > maxInterval {
		return maxInterval
	}

	return jitteredInterval
}

// calculateJitterForTest provides deterministic jitter for unit tests.
// Uses only instance ID hash (no randomness) for reproducible tests.
//
// Parameters:
//   - baseInterval: Base heartbeat interval
//   - instanceID: Instance identifier (used as seed)
//
// Returns:
//   - Deterministic jitter (same inputs → same output)
//
// Example:
//
//	interval := calculateJitterForTest(10*time.Second, "test-worker-1")
//	// Always returns the same value for "test-worker-1"
func calculateJitterForTest(baseInterval time.Duration, instanceID string) time.Duration {
	if baseInterval < time.Second {
		return baseInterval
	}

	jitterRange := baseInterval / 10
	if jitterRange == 0 {
		jitterRange = time.Second
	}

	// Deterministic only: hash instance ID
	h := fnv.New64a()
	h.Write([]byte(instanceID))
	hash := h.Sum64()

	// Center around base interval
	offset := int64(hash%uint64(jitterRange)) - int64(jitterRange/2)
	jitteredInterval := baseInterval + time.Duration(offset)

	// Clamp to ±10% range
	minInterval := baseInterval - jitterRange
	maxInterval := baseInterval + jitterRange

	if jitteredInterval < minInterval {
		return minInterval
	}
	if jitteredInterval > maxInterval {
		return maxInterval
	}

	return jitteredInterval
}
