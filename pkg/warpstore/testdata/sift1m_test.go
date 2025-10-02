// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package testdata
// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package testdata

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSIFT1MLoader tests dataset loading (requires downloaded data).
// Skip if SIFT1M not available locally.
func TestSIFT1MLoader(t *testing.T) {
	dataDir := os.Getenv("SIFT1M_PATH")
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "sift")
	}

	// Check if dataset exists
	baseFile := filepath.Join(dataDir, "sift_base.fvecs")
	if _, err := os.Stat(baseFile); os.IsNotExist(err) {
		t.Skip("SIFT1M dataset not found. Download with:\n" + DownloadInstructions())
	}

	ds, err := LoadSIFT1M(dataDir)
	if err != nil {
		t.Fatalf("LoadSIFT1M failed: %v", err)
	}

	// Validate base vectors
	if len(ds.Base) != SIFT1MBaseCount {
		t.Errorf("Expected %d base vectors, got %d", SIFT1MBaseCount, len(ds.Base))
	}
	if len(ds.Base[0]) != SIFT1MDims {
		t.Errorf("Expected %dD base vectors, got %dD", SIFT1MDims, len(ds.Base[0]))
	}

	// Validate query vectors
	if len(ds.Query) != SIFT1MQueryCount {
		t.Errorf("Expected %d query vectors, got %d", SIFT1MQueryCount, len(ds.Query))
	}
	if len(ds.Query[0]) != SIFT1MDims {
		t.Errorf("Expected %dD query vectors, got %dD", SIFT1MDims, len(ds.Query[0]))
	}

	// Validate ground truth
	if len(ds.GroundTruth) != SIFT1MQueryCount {
		t.Errorf("Expected %d ground truth entries, got %d", SIFT1MQueryCount, len(ds.GroundTruth))
	}
	if len(ds.GroundTruth[0]) != SIFT1MGroundTruthK {
		t.Errorf("Expected k=%d ground truth, got k=%d", SIFT1MGroundTruthK, len(ds.GroundTruth[0]))
	}

	// Sanity check: all ground truth IDs should be < BaseCount
	for i, gt := range ds.GroundTruth {
		for j, id := range gt {
			if id < 0 || int(id) >= SIFT1MBaseCount {
				t.Errorf("Invalid ground truth ID at query %d, k=%d: %d (must be 0-%d)",
					i, j, id, SIFT1MBaseCount-1)
			}
		}
	}

	t.Logf("✓ SIFT1M loaded: %d base, %d query, %d ground truth",
		len(ds.Base), len(ds.Query), len(ds.GroundTruth))
}

// BenchmarkSIFT1MLoad benchmarks dataset loading speed.
func BenchmarkSIFT1MLoad(b *testing.B) {
	dataDir := os.Getenv("SIFT1M_PATH")
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "sift")
	}

	// Check if dataset exists
	baseFile := filepath.Join(dataDir, "sift_base.fvecs")
	if _, err := os.Stat(baseFile); os.IsNotExist(err) {
		b.Skip("SIFT1M dataset not found")
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := LoadSIFT1M(dataDir)
		if err != nil {
			b.Fatalf("LoadSIFT1M failed: %v", err)
		}
	}
}
