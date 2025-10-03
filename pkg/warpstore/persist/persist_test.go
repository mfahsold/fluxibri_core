// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package persist

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGOBSerializer_SaveLoad(t *testing.T) {
	s := NewGOBSerializer()

	// Create test data
	data := &StoreData{
		Mean:            []float64{0.1, 0.2, 0.3},
		U1:              []float64{1.0, 0.0, 0.0},
		U2:              []float64{0.0, 1.0, 0.0},
		U3:              []float64{0.0, 0.0, 1.0},
		IndexY:          []float32{0.5, 1.5, 2.5},
		ResidualNorms:   []float32{0.01, 0.02, 0.03},
		YIndexMode:      "linear",
		Count:           3,
		RefineThreshold: 0.35,
		TauFloor:        0.12,
		TauScale:        1.5,
	}

	// Save to temp file
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.warp.gob")

	if err := s.Save(data, path); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("Save did not create file")
	}

	// Load back
	loaded, err := s.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Verify data
	if len(loaded.Mean) != len(data.Mean) {
		t.Errorf("Mean length = %d, want %d", len(loaded.Mean), len(data.Mean))
	}
	if len(loaded.IndexY) != len(data.IndexY) {
		t.Errorf("IndexY length = %d, want %d", len(loaded.IndexY), len(data.IndexY))
	}
	if loaded.Count != data.Count {
		t.Errorf("Count = %d, want %d", loaded.Count, data.Count)
	}
	if loaded.RefineThreshold != data.RefineThreshold {
		t.Errorf("RefineThreshold = %f, want %f", loaded.RefineThreshold, data.RefineThreshold)
	}
}

func TestGOBSerializer_SaveNilData(t *testing.T) {
	s := NewGOBSerializer()
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "nil.gob")

	err := s.Save(nil, path)
	if err == nil {
		t.Fatal("Save(nil) should return error")
	}
	// Error message should contain "nil store data"
	if err.Error() != "nil store data: warpstore: invalid path" {
		t.Errorf("Expected 'nil store data' error, got: %v", err)
	}
}

func TestGOBSerializer_SaveEmptyPath(t *testing.T) {
	s := NewGOBSerializer()
	data := &StoreData{Count: 1}

	err := s.Save(data, "")
	if err == nil {
		t.Fatal("Save with empty path should return error")
	}
}

func TestGOBSerializer_LoadNonExistent(t *testing.T) {
	s := NewGOBSerializer()

	_, err := s.Load("/nonexistent/path.gob")
	if err == nil {
		t.Fatal("Load of nonexistent file should return error")
	}
}

func TestGOBSerializer_Version(t *testing.T) {
	s := NewGOBSerializer()
	version := s.Version()

	if version == "" {
		t.Error("Version should not be empty")
	}
	if version != "v1.0" {
		t.Errorf("Version = %q, want %q", version, "v1.0")
	}
}

func TestGOBSerializer_WithPQ(t *testing.T) {
	s := NewGOBSerializer()

	// Create data with PQ
	data := &StoreData{
		Mean:          []float64{0.1, 0.2},
		IndexY:        []float32{0.5, 1.5},
		Count:         2,
		PQEnabled:     true,
		PQDims:        128,
		PQM:           8,
		PQK:           256,
		PQSubDims:     16,
		PQUseRotation: false,
		PQCodebooks:   [][][]float32{{{0.1, 0.2}, {0.3, 0.4}}},
		PQCodes:       [][]uint8{{1, 2, 3, 4, 5, 6, 7, 8}, {9, 10, 11, 12, 13, 14, 15, 16}},
	}

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "pq.gob")

	// Save
	if err := s.Save(data, path); err != nil {
		t.Fatalf("Save with PQ failed: %v", err)
	}

	// Load
	loaded, err := s.Load(path)
	if err != nil {
		t.Fatalf("Load with PQ failed: %v", err)
	}

	// Verify PQ data
	if !loaded.PQEnabled {
		t.Error("PQEnabled should be true")
	}
	if loaded.PQM != data.PQM {
		t.Errorf("PQM = %d, want %d", loaded.PQM, data.PQM)
	}
	if loaded.PQK != data.PQK {
		t.Errorf("PQK = %d, want %d", loaded.PQK, data.PQK)
	}
	if len(loaded.PQCodes) != len(data.PQCodes) {
		t.Errorf("PQCodes length = %d, want %d", len(loaded.PQCodes), len(data.PQCodes))
	}
}

func TestWriteIndexSnapshot(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "index.bin")

	indexY := []float32{0.5, 1.5, 2.5, 3.5}

	// Write snapshot
	hash, err := writeIndexSnapshot(path, indexY)
	if err != nil {
		t.Fatalf("writeIndexSnapshot failed: %v", err)
	}

	if hash == "" {
		t.Error("Hash should not be empty")
	}

	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("writeIndexSnapshot did not create file")
	}

	// Verify snapshot
	if err := verifyIndexSnapshot(path, hash, len(indexY)); err != nil {
		t.Errorf("verifyIndexSnapshot failed: %v", err)
	}
}

func TestVerifyIndexSnapshot_WrongHash(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "index.bin")

	indexY := []float32{0.5, 1.5, 2.5}
	hash, err := writeIndexSnapshot(path, indexY)
	if err != nil {
		t.Fatalf("writeIndexSnapshot failed: %v", err)
	}

	// Verify with wrong hash
	wrongHash := hash[:len(hash)-2] + "00"
	err = verifyIndexSnapshot(path, wrongHash, len(indexY))
	if err == nil {
		t.Error("verifyIndexSnapshot should fail with wrong hash")
	}
}

func TestComputeFileHash(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.txt")

	// Create test file
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// Compute hash
	hash1, err := computeFileHash(path)
	if err != nil {
		t.Fatalf("computeFileHash failed: %v", err)
	}
	if hash1 == "" {
		t.Error("Hash should not be empty")
	}

	// Compute again (should be identical)
	hash2, err := computeFileHash(path)
	if err != nil {
		t.Fatalf("computeFileHash failed: %v", err)
	}
	if hash1 != hash2 {
		t.Errorf("Hash mismatch: %s != %s", hash1, hash2)
	}
}

func TestComputeSegmentHash(t *testing.T) {
	tmpDir := t.TempDir()
	segDir := filepath.Join(tmpDir, "segments")

	// Create segment directory
	if err := os.MkdirAll(segDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	// Create test files
	if err := os.WriteFile(filepath.Join(segDir, "seg1.txt"), []byte("segment 1"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(segDir, "seg2.txt"), []byte("segment 2"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// Compute hash
	hash1, err := computeSegmentHash(segDir)
	if err != nil {
		t.Fatalf("computeSegmentHash failed: %v", err)
	}
	if hash1 == "" {
		t.Error("Hash should not be empty")
	}

	// Compute again (should be identical)
	hash2, err := computeSegmentHash(segDir)
	if err != nil {
		t.Fatalf("computeSegmentHash failed: %v", err)
	}
	if hash1 != hash2 {
		t.Errorf("Hash mismatch: %s != %s", hash1, hash2)
	}
}

func TestComputeSegmentHash_EmptyDir(t *testing.T) {
	tmpDir := t.TempDir()
	segDir := filepath.Join(tmpDir, "empty")

	// Create empty directory
	if err := os.MkdirAll(segDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	// Compute hash (should succeed with empty hash)
	hash, err := computeSegmentHash(segDir)
	if err != nil {
		t.Fatalf("computeSegmentHash failed: %v", err)
	}
	if hash == "" {
		t.Error("Hash should not be empty even for empty directory")
	}
}

func TestComputeSegmentHash_NonExistent(t *testing.T) {
	hash, err := computeSegmentHash("/nonexistent/segments")
	if err != nil {
		t.Fatalf("computeSegmentHash should not fail for nonexistent dir: %v", err)
	}
	if hash != "" {
		t.Error("Hash should be empty for nonexistent directory")
	}
}
