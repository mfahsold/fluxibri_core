// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"testing"
)

func TestAdaptiveEpsilonBasic(t *testing.T) {
	ae := NewAdaptiveEpsilon(1024.0)

	// Initial state: all ranges use baseEpsilon
	if eps := ae.GetEpsilon(42); eps != 1024.0 {
		t.Errorf("Expected base epsilon 1024.0, got %.1f", eps)
	}

	// Record queries to range 1 (will become "hot")
	for i := 0; i < 900; i++ {
		ae.RecordQuery(1)
	}

	// Record queries to range 2 (will become "cold")
	for i := 0; i < 10; i++ {
		ae.RecordQuery(2)
	}

	// Record queries to range 3 (medium frequency)
	for i := 0; i < 100; i++ {
		ae.RecordQuery(3)
	}

	// Trigger adaptation by exceeding window (total 1010 queries > 1000)
	ae.RecordQuery(1)

	// Range 1 should now have hotEpsilon (256.0)
	if eps := ae.GetEpsilon(1); eps != 256.0 {
		t.Errorf("Expected hot epsilon 256.0 for range 1, got %.1f", eps)
	}

	// Ranges 2 and 3 should have coldEpsilon (2048.0)
	if eps := ae.GetEpsilon(2); eps != 2048.0 {
		t.Errorf("Expected cold epsilon 2048.0 for range 2, got %.1f", eps)
	}
	if eps := ae.GetEpsilon(3); eps != 2048.0 {
		t.Errorf("Expected cold epsilon 2048.0 for range 3, got %.1f", eps)
	}

	// Check stats
	stats := ae.Stats()
	if stats.HotRanges != 1 {
		t.Errorf("Expected 1 hot range, got %d", stats.HotRanges)
	}
	if stats.ColdRanges != 2 {
		t.Errorf("Expected 2 cold ranges, got %d", stats.ColdRanges)
	}
	if stats.TotalRanges != 3 {
		t.Errorf("Expected 3 total ranges, got %d", stats.TotalRanges)
	}
}

func TestAdaptiveEpsilonReset(t *testing.T) {
	ae := NewAdaptiveEpsilon(1024.0)

	// Record some queries
	for i := 0; i < 500; i++ {
		ae.RecordQuery(1)
	}

	// Reset
	ae.Reset()

	// Stats should be zero
	stats := ae.Stats()
	if stats.TotalRanges != 0 {
		t.Errorf("Expected 0 ranges after reset, got %d", stats.TotalRanges)
	}

	// Epsilon should revert to base
	if eps := ae.GetEpsilon(1); eps != 1024.0 {
		t.Errorf("Expected base epsilon after reset, got %.1f", eps)
	}
}

func TestAdaptiveEpsilonHotThreshold(t *testing.T) {
	ae := NewAdaptiveEpsilon(1024.0)

	// Adjust hot threshold to 0.5 (top 50% are hot)
	ae.SetHotThreshold(0.5)

	// Record queries: range 1 (800 hits), range 2 (200 hits), range 3 (100 hits)
	for i := 0; i < 800; i++ {
		ae.RecordQuery(1)
	}
	for i := 0; i < 200; i++ {
		ae.RecordQuery(2)
	}
	for i := 0; i < 100; i++ {
		ae.RecordQuery(3)
	}

	// Trigger adaptation (total > 1000 queries)
	ae.RecordQuery(1)

	// With threshold=0.5, top 50% should be hot (ranges 1 and 2)
	stats := ae.Stats()
	if stats.HotRanges < 1 {
		t.Errorf("Expected at least 1 hot range with threshold=0.5, got %d", stats.HotRanges)
	}
	if stats.TotalRanges != 3 {
		t.Errorf("Expected 3 total ranges, got %d", stats.TotalRanges)
	}
}

func TestAdaptiveEpsilonAdaptationWindow(t *testing.T) {
	ae := NewAdaptiveEpsilon(1024.0)

	// Record 999 queries (just below window)
	for i := 0; i < 999; i++ {
		ae.RecordQuery(1)
	}

	// Stats should still be zero (no adaptation yet)
	stats := ae.Stats()
	if stats.HotRanges != 0 {
		t.Errorf("Expected no adaptation before window, got %d hot ranges", stats.HotRanges)
	}

	// Add one more query to trigger adaptation
	ae.RecordQuery(1)

	// Now adaptation should have occurred
	stats = ae.Stats()
	if stats.HotRanges != 1 {
		t.Errorf("Expected adaptation after window, got %d hot ranges", stats.HotRanges)
	}
}

func BenchmarkAdaptiveEpsilonRecordQuery(b *testing.B) {
	ae := NewAdaptiveEpsilon(1024.0)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ae.RecordQuery(i % 100) // 100 unique ranges
	}
}

func BenchmarkAdaptiveEpsilonGetEpsilon(b *testing.B) {
	ae := NewAdaptiveEpsilon(1024.0)

	// Populate with some data
	for i := 0; i < 1000; i++ {
		ae.RecordQuery(i % 100)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ae.GetEpsilon(i % 100)
	}
}
