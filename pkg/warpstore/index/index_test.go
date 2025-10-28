// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"math"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

func TestNewConfig(t *testing.T) {
	tests := []struct {
		name     string
		size     int
		wantMode string
	}{
		{"small dataset", 100, "linear"},
		{"medium dataset", 5000, "linear"},
		{"large dataset", 50000, "quantised"},
		{"huge dataset", 1000000, "quantised"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := NewConfig(tt.size)
			if cfg.Mode != tt.wantMode {
				t.Errorf("NewConfig(%d).Mode = %q, want %q",
					tt.size, cfg.Mode, tt.wantMode)
			}
			if cfg.MaxError <= 0 {
				t.Errorf("NewConfig(%d) MaxError = %d, want >0", tt.size, cfg.MaxError)
			}
			if cfg.SearchWindow <= 0 {
				t.Errorf("NewConfig(%d) SearchWindow = %d, want >0", tt.size, cfg.SearchWindow)
			}
			if cfg.Mode == "quantised" {
				if cfg.NList <= 0 {
					t.Errorf("quantised config has NList=%d, want >0", cfg.NList)
				}
				if cfg.NProbe <= 0 {
					t.Errorf("quantised config has NProbe=%d, want >0", cfg.NProbe)
				}
			}
			if cfg.HeavyClusterThreshold <= 0 {
				t.Errorf("NewConfig(%d) HeavyClusterThreshold = %f, want >0", tt.size, cfg.HeavyClusterThreshold)
			}
			if cfg.HeavyClusterTop <= 0 {
				t.Errorf("NewConfig(%d) HeavyClusterTop = %d, want >0", tt.size, cfg.HeavyClusterTop)
			}
		})
	}
}

func TestBuild_EmptyInput(t *testing.T) {
	_, err := Build(nil, nil, nil)
	if err == nil {
		t.Fatal("Build with nil input should return error")
	}
	if !core.IsNotLoaded(err) && err.Error() != "no Y-values provided: warpstore: no vectors to index" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestBuild_MismatchedLengths(t *testing.T) {
	yValues := []float32{1.0, 2.0, 3.0}
	ids := []int{0, 1} // Length mismatch

	_, err := Build(yValues, ids, nil)
	if err == nil {
		t.Fatal("Build with mismatched lengths should return error")
	}
	if !core.IsDimensionMismatch(err) {
		t.Errorf("expected DimensionMismatch error, got: %v", err)
	}
}

func TestBuild_LinearMode(t *testing.T) {
	yValues := []float32{3.0, 1.0, 4.0, 1.5, 2.0}
	ids := []int{10, 20, 30, 40, 50}
	cfg := &Config{Mode: "linear"}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	stats := idx.Stats()
	if stats.Mode != "linear" {
		t.Errorf("Stats().Mode = %q, want %q", stats.Mode, "linear")
	}
	if stats.NumVectors != len(yValues) {
		t.Errorf("Stats().NumVectors = %d, want %d", stats.NumVectors, len(yValues))
	}
}

func TestBuild_LearnedMode(t *testing.T) {
	yValues := make([]float32, 2048)
	ids := make([]int, 2048)
	for i := range yValues {
		yValues[i] = float32(i) / 10.0
		ids[i] = i
	}

	cfg := &Config{
		Mode:         "learned",
		MaxError:     64,
		SearchWindow: 256,
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	stats := idx.Stats()
	if stats.Mode != "learned" {
		t.Errorf("Stats().Mode = %q, want %q", stats.Mode, "learned")
	}
	if stats.NumAnchors == 0 {
		t.Errorf("Stats().NumAnchors = %d, want >0", stats.NumAnchors)
	}
	if stats.MaxError != 64 {
		t.Errorf("Stats().MaxError = %d, want 64", stats.MaxError)
	}
	if stats.SearchWindow != 256 {
		t.Errorf("Stats().SearchWindow = %d, want 256", stats.SearchWindow)
	}

	linear, err := Build(yValues, ids, &Config{Mode: "linear"})
	if err != nil {
		t.Fatalf("linear Build failed: %v", err)
	}

	queries := []float32{5.5, 37.2, 101.8, 150.25}
	k := 16
	for _, q := range queries {
		base := linear.Search(q, k)
		got := idx.Search(q, k)
		if len(got) == 0 {
			t.Fatalf("learned index returned no candidates for %.2f", q)
		}
		baseSet := make(map[int]struct{}, len(base))
		for _, id := range base {
			baseSet[id] = struct{}{}
		}
		match := 0
		for _, id := range got {
			if _, ok := baseSet[id]; ok {
				match++
			}
		}
		recall := float64(match) / float64(len(base))
		if recall < 0.75 {
			t.Errorf("query %.2f: recall@%d = %.2f, want ≥0.75", q, k, recall)
		}
	}
}

func TestBuild_QuantisedMode(t *testing.T) {
	// Generate 1000 random-ish Y-values
	yValues := make([]float32, 1000)
	ids := make([]int, 1000)
	for i := range yValues {
		yValues[i] = float32(i%100) + float32(i)/1000.0
		ids[i] = i
	}

	cfg := &Config{
		Mode:                  "quantised",
		NList:                 20,
		NProbe:                5,
		HeavyClusterThreshold: 0.01,
		HeavyClusterTop:       5,
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	stats := idx.Stats()
	if stats.Mode != "quantised" {
		t.Errorf("Stats().Mode = %q, want %q", stats.Mode, "quantised")
	}
	if stats.NumClusters != 20 {
		t.Errorf("Stats().NumClusters = %d, want %d", stats.NumClusters, 20)
	}
	if stats.NProbe != 5 {
		t.Errorf("Stats().NProbe = %d, want %d", stats.NProbe, 5)
	}
	if stats.NumVectors != 1000 {
		t.Errorf("Stats().NumVectors = %d, want %d", stats.NumVectors, 1000)
	}
	if stats.MaxClusterPct <= 0 {
		t.Errorf("Stats().MaxClusterPct = %f, want >0", stats.MaxClusterPct)
	}
	if len(stats.HeavyClusters) == 0 {
		t.Errorf("Stats().HeavyClusters empty, want entries when threshold=0.01")
	}
}

func TestLinearYIndex_Search(t *testing.T) {
	yValues := []float32{1.0, 3.0, 2.0, 5.0, 4.0}
	ids := []int{100, 200, 300, 400, 500}
	cfg := &Config{Mode: "linear"}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	tests := []struct {
		name   string
		target float32
		k      int
	}{
		{"exact match", 3.0, 1},
		{"nearest 3", 3.5, 3},
		{"all vectors", 2.5, 10},
		{"k=0", 2.0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := idx.Search(tt.target, tt.k)
			if tt.k == 0 {
				if got != nil {
					t.Errorf("Search with k=0 should return nil, got %v", got)
				}
				return
			}
			if len(got) != tt.k && len(got) != len(yValues) {
				t.Errorf("Search(%v, %d) returned %d results, expected %d or %d",
					tt.target, tt.k, len(got), tt.k, len(yValues))
				return
			}
			// Verify all returned IDs are valid
			idSet := make(map[int]bool)
			for _, id := range ids {
				idSet[id] = true
			}
			for _, id := range got {
				if !idSet[id] {
					t.Errorf("Search returned invalid ID %d", id)
				}
			}
		})
	}
}

func TestQuantisedYIndex_Search(t *testing.T) {
	// Generate 500 Y-values in clusters
	yValues := make([]float32, 500)
	ids := make([]int, 500)
	for i := range yValues {
		cluster := i / 100 // 5 clusters
		yValues[i] = float32(cluster*10) + float32(i%100)/10.0
		ids[i] = i
	}

	cfg := &Config{
		Mode:   "quantised",
		NList:  10,
		NProbe: 3,
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	// Search for value in cluster 2 (around 20.0)
	results := idx.Search(20.0, 10)
	if len(results) == 0 {
		t.Fatal("Search returned no results")
	}

	// Verify results are reasonable (should mostly be from cluster 2: IDs 200-299)
	nearCluster2 := 0
	for _, id := range results {
		if id >= 150 && id < 350 {
			nearCluster2++
		}
	}
	if nearCluster2 < 5 {
		t.Errorf("Expected at least 5 results near cluster 2, got %d", nearCluster2)
	}
}

func TestQuantisedYIndex_AccuracyVsLinear(t *testing.T) {
	// Generate test data
	yValues := make([]float32, 1000)
	ids := make([]int, 1000)
	for i := range yValues {
		yValues[i] = float32(i) / 10.0
		ids[i] = i
	}

	// Build both indices
	linearIdx, _ := Build(yValues, ids, &Config{Mode: "linear"})
	quantisedIdx, _ := Build(yValues, ids, &Config{
		Mode:   "quantised",
		NList:  20,
		NProbe: 8,
	})

	// Test queries
	queries := []float32{10.0, 50.0, 90.0}
	k := 10

	for _, q := range queries {
		linearResults := linearIdx.Search(q, k)
		quantisedResults := quantisedIdx.Search(q, k)

		// Check recall: how many quantised results are in linear results?
		linearSet := make(map[int]bool)
		for _, id := range linearResults {
			linearSet[id] = true
		}

		recall := 0
		for _, id := range quantisedResults {
			if linearSet[id] {
				recall++
			}
		}

		recallRate := float64(recall) / float64(k)
		if recallRate < 0.7 {
			t.Errorf("Query %v: recall@%d = %.2f, want ≥0.70",
				q, k, recallRate)
		}
	}
}

func TestIndexStats(t *testing.T) {
	yValues := make([]float32, 100)
	ids := make([]int, 100)
	for i := range yValues {
		yValues[i] = float32(i)
		ids[i] = i
	}

	t.Run("linear stats", func(t *testing.T) {
		idx, _ := Build(yValues, ids, &Config{Mode: "linear"})
		stats := idx.Stats()

		if stats.Mode != "linear" {
			t.Errorf("Mode = %q, want %q", stats.Mode, "linear")
		}
		if stats.NumVectors != 100 {
			t.Errorf("NumVectors = %d, want %d", stats.NumVectors, 100)
		}
		if stats.NumClusters != 0 {
			t.Errorf("NumClusters = %d, want 0 for linear", stats.NumClusters)
		}
	})

	t.Run("quantised stats", func(t *testing.T) {
		idx, _ := Build(yValues, ids, &Config{
			Mode:   "quantised",
			NList:  10,
			NProbe: 3,
		})
		stats := idx.Stats()

		if stats.Mode != "quantised" {
			t.Errorf("Mode = %q, want %q", stats.Mode, "quantised")
		}
		if stats.NumVectors != 100 {
			t.Errorf("NumVectors = %d, want %d", stats.NumVectors, 100)
		}
		if stats.NumClusters != 10 {
			t.Errorf("NumClusters = %d, want %d", stats.NumClusters, 10)
		}
		if stats.AvgCluster != 10.0 {
			t.Errorf("AvgCluster = %.1f, want %.1f", stats.AvgCluster, 10.0)
		}
	})

	t.Run("learned stats", func(t *testing.T) {
		idx, _ := Build(yValues, ids, &Config{
			Mode:            "learned",
			MaxError:        32,
			SearchWindow:    96,
			AdaptiveEpsilon: true,
		})
		stats := idx.Stats()
		if stats.Mode != "learned" {
			t.Errorf("Mode = %q, want %q", stats.Mode, "learned")
		}
		if stats.NumAnchors == 0 {
			t.Errorf("NumAnchors = %d, want >0", stats.NumAnchors)
		}
		if stats.MaxError != 32 {
			t.Errorf("MaxError = %d, want 32", stats.MaxError)
		}
		if stats.SearchWindow != 96 {
			t.Errorf("SearchWindow = %d, want 96", stats.SearchWindow)
		}
		if stats.AdaptiveStats == nil {
			t.Errorf("AdaptiveStats should be populated when adaptive epsilon is enabled")
		}
	})
}

func TestBuildFallbackToLinear(t *testing.T) {
	// Small dataset should fall back to linear even if quantised requested
	yValues := []float32{1.0, 2.0, 3.0}
	ids := []int{0, 1, 2}
	cfg := &Config{
		Mode:   "quantised",
		NList:  10, // More clusters than vectors
		NProbe: 3,
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	stats := idx.Stats()
	if stats.Mode != "linear" {
		t.Errorf("Expected fallback to linear, got %q", stats.Mode)
	}
}

func TestSearchCornerCases(t *testing.T) {
	yValues := []float32{1.0, 2.0, 3.0}
	ids := []int{100, 200, 300}
	idx, _ := Build(yValues, ids, &Config{Mode: "linear"})

	t.Run("k larger than n", func(t *testing.T) {
		results := idx.Search(2.0, 100)
		if len(results) != 3 {
			t.Errorf("Search with k=100 returned %d results, want 3", len(results))
		}
	})

	t.Run("target below all values", func(t *testing.T) {
		results := idx.Search(0.0, 2)
		if len(results) != 2 {
			t.Errorf("Search returned %d results, want 2", len(results))
		}
		// Should return 1.0 and 2.0 (IDs 100, 200)
		if results[0] != 100 {
			t.Errorf("First result = %d, want 100", results[0])
		}
	})

	t.Run("target above all values", func(t *testing.T) {
		results := idx.Search(10.0, 2)
		if len(results) != 2 {
			t.Errorf("Search returned %d results, want 2", len(results))
		}
		// Should return 3.0 and 2.0 (IDs 300, 200)
		if results[0] != 300 {
			t.Errorf("First result = %d, want 300", results[0])
		}
	})
}

func BenchmarkLinearSearch(b *testing.B) {
	yValues := make([]float32, 10000)
	ids := make([]int, 10000)
	for i := range yValues {
		yValues[i] = float32(i)
		ids[i] = i
	}

	idx, _ := Build(yValues, ids, &Config{Mode: "linear"})
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = idx.Search(5000.0, 100)
	}
}

func BenchmarkQuantisedSearch(b *testing.B) {
	yValues := make([]float32, 100000)
	ids := make([]int, 100000)
	for i := range yValues {
		yValues[i] = float32(i) / 100.0
		ids[i] = i
	}

	idx, _ := Build(yValues, ids, &Config{
		Mode:   "quantised",
		NList:  256,
		NProbe: 32,
	})
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = idx.Search(500.0, 100)
	}
}

func TestQuantisedIndex_EmptyClusters(t *testing.T) {
	// Edge case: k-means may create empty clusters
	yValues := make([]float32, 100)
	ids := make([]int, 100)
	for i := range yValues {
		yValues[i] = float32(i % 10) // Only 10 distinct values
		ids[i] = i
	}

	cfg := &Config{
		Mode:   "quantised",
		NList:  50, // More clusters than distinct values
		NProbe: 10,
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build with potential empty clusters failed: %v", err)
	}

	// Should still work
	results := idx.Search(5.0, 10)
	if len(results) == 0 {
		t.Error("Search returned no results")
	}

	stats := idx.Stats()
	t.Logf("Stats: min=%d, max=%d, avg=%.1f",
		stats.MinCluster, stats.MaxCluster, stats.AvgCluster)
}

func TestAutoModeSelection(t *testing.T) {
	tests := []struct {
		name     string
		size     int
		wantMode string
	}{
		{"tiny", 10, "linear"},
		{"small", 1000, "linear"},
		{"threshold", 9999, "linear"},
		{"large", 10000, "quantised"},
		{"huge", 1000000, "quantised"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			yValues := make([]float32, tt.size)
			ids := make([]int, tt.size)
			for i := range yValues {
				yValues[i] = float32(i)
				ids[i] = i
			}

			// Auto mode (no config)
			idx, err := Build(yValues, ids, nil)
			if err != nil {
				t.Fatalf("Build failed: %v", err)
			}

			stats := idx.Stats()
			if stats.Mode != tt.wantMode {
				t.Errorf("Auto mode selected %q, want %q for size %d",
					stats.Mode, tt.wantMode, tt.size)
			}
		})
	}
}

func TestQuantisedNProbeDefault(t *testing.T) {
	yValues := make([]float32, 1000)
	ids := make([]int, 1000)
	for i := range yValues {
		yValues[i] = float32(i)
		ids[i] = i
	}

	// NProbe=0 should auto-compute
	cfg := &Config{
		Mode:   "quantised",
		NList:  25,
		NProbe: 0, // Should default to sqrt(25) = 5
	}

	idx, err := Build(yValues, ids, cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	stats := idx.Stats()
	expectedNProbe := int(math.Ceil(math.Sqrt(25)))
	if stats.NProbe != expectedNProbe {
		t.Errorf("NProbe = %d, want %d (sqrt of NList=25)",
			stats.NProbe, expectedNProbe)
	}
}
