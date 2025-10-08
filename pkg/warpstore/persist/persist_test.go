// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package persist

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestGOBSerializer_SaveLoad(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GOB Serializer")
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
	logger.SectionEnd("Setup GOB Serializer")

	logger.SectionStart("Save to Temp File")
	// Save to temp file
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.warp.gob")

	testutil.AssertNoError(t, s.Save(data, path), "Save operation")
	logger.SectionEnd("Save to Temp File")

	logger.SectionStart("Verify File Creation")
	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		testutil.AssertNoError(t, err, "file should exist after save")
	}
	logger.SectionEnd("Verify File Creation")

	logger.SectionStart("Load Data Back")
	// Load back
	loaded, err := s.Load(path)
	testutil.AssertNoError(t, err, "Load operation")
	logger.SectionEnd("Load Data Back")

	logger.SectionStart("Verify Loaded Data")
	// Verify data
	testutil.AssertEqual(t, len(data.Mean), len(loaded.Mean), "Mean length")
	testutil.AssertEqual(t, len(data.IndexY), len(loaded.IndexY), "IndexY length")
	testutil.AssertEqual(t, data.Count, loaded.Count, "Count")
	testutil.AssertEqual(t, data.RefineThreshold, loaded.RefineThreshold, "RefineThreshold")
	logger.Success("GOB serializer save/load works correctly")
	logger.SectionEnd("Verify Loaded Data")
}

func TestGOBSerializer_SaveNilData(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GOB Serializer")
	s := NewGOBSerializer()
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "nil.gob")
	logger.SectionEnd("Setup GOB Serializer")

	logger.SectionStart("Test Save Nil Data")
	err := s.Save(nil, path)
	testutil.AssertError(t, err, "Save(nil) should return error")
	// Error message should contain "nil store data"
	testutil.AssertTrue(t, err.Error() == "nil store data: warpstore: invalid path", "expected 'nil store data' error")
	logger.Success("GOB serializer correctly rejects nil data")
	logger.SectionEnd("Test Save Nil Data")
}

func TestGOBSerializer_SaveEmptyPath(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GOB Serializer")
	s := NewGOBSerializer()
	data := &StoreData{Count: 1}
	logger.SectionEnd("Setup GOB Serializer")

	logger.SectionStart("Test Save with Empty Path")
	err := s.Save(data, "")
	testutil.AssertError(t, err, "Save with empty path should return error")
	logger.Success("GOB serializer correctly rejects empty path")
	logger.SectionEnd("Test Save with Empty Path")
}

func TestGOBSerializer_LoadNonExistent(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GOB Serializer")
	s := NewGOBSerializer()
	logger.SectionEnd("Setup GOB Serializer")

	logger.SectionStart("Test Load Nonexistent File")
	_, err := s.Load("/nonexistent/path.gob")
	testutil.AssertError(t, err, "Load of nonexistent file should return error")
	logger.Success("GOB serializer correctly handles nonexistent files")
	logger.SectionEnd("Test Load Nonexistent File")
}

func TestGOBSerializer_Version(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Version")
	s := NewGOBSerializer()
	version := s.Version()

	testutil.AssertNotEqual(t, "", version, "Version should not be empty")
	testutil.AssertEqual(t, "v1.0", version, "Version")
	logger.Success("GOB serializer version is correct")
	logger.SectionEnd("Test Version")
}

func TestGOBSerializer_WithPQ(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GOB Serializer with PQ")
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
	logger.SectionEnd("Setup GOB Serializer with PQ")

	logger.SectionStart("Save with PQ")
	// Save
	testutil.AssertNoError(t, s.Save(data, path), "Save with PQ")
	logger.SectionEnd("Save with PQ")

	logger.SectionStart("Load with PQ")
	// Load
	loaded, err := s.Load(path)
	testutil.AssertNoError(t, err, "Load with PQ")
	logger.SectionEnd("Load with PQ")

	logger.SectionStart("Verify PQ Data")
	// Verify PQ data
	testutil.AssertTrue(t, loaded.PQEnabled, "PQEnabled should be true")
	testutil.AssertEqual(t, data.PQM, loaded.PQM, "PQM")
	testutil.AssertEqual(t, data.PQK, loaded.PQK, "PQK")
	testutil.AssertEqual(t, len(data.PQCodes), len(loaded.PQCodes), "PQCodes length")
	logger.Success("GOB serializer PQ functionality works correctly")
	logger.SectionEnd("Verify PQ Data")
}

func TestWriteIndexSnapshot(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Data")
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "index.bin")

	indexY := []float32{0.5, 1.5, 2.5, 3.5}
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Write Index Snapshot")
	// Write snapshot
	hash, err := writeIndexSnapshot(path, indexY)
	testutil.AssertNoError(t, err, "writeIndexSnapshot")
	testutil.AssertNotEqual(t, "", hash, "Hash should not be empty")
	logger.SectionEnd("Write Index Snapshot")

	logger.SectionStart("Verify File Creation")
	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		testutil.AssertNoError(t, err, "file should exist after writeIndexSnapshot")
	}
	logger.SectionEnd("Verify File Creation")

	logger.SectionStart("Verify Snapshot")
	// Verify snapshot
	testutil.AssertNoError(t, verifyIndexSnapshot(path, hash, len(indexY)), "verifyIndexSnapshot")
	logger.Success("Index snapshot write/verify works correctly")
	logger.SectionEnd("Verify Snapshot")
}

func TestVerifyIndexSnapshot_WrongHash(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Data")
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "index.bin")

	indexY := []float32{0.5, 1.5, 2.5}
	hash, err := writeIndexSnapshot(path, indexY)
	testutil.AssertNoError(t, err, "writeIndexSnapshot")
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Test Wrong Hash Verification")
	// Verify with wrong hash
	wrongHash := hash[:len(hash)-2] + "00"
	err = verifyIndexSnapshot(path, wrongHash, len(indexY))
	testutil.AssertError(t, err, "verifyIndexSnapshot should fail with wrong hash")
	logger.Success("Index snapshot correctly rejects wrong hash")
	logger.SectionEnd("Test Wrong Hash Verification")
}

func TestComputeFileHash(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test File")
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.txt")

	// Create test file
	testutil.AssertNoError(t, os.WriteFile(path, []byte("hello world"), 0o644), "WriteFile")
	logger.SectionEnd("Setup Test File")

	logger.SectionStart("Compute First Hash")
	// Compute hash
	hash1, err := computeFileHash(path)
	testutil.AssertNoError(t, err, "computeFileHash")
	testutil.AssertNotEqual(t, "", hash1, "Hash should not be empty")
	logger.SectionEnd("Compute First Hash")

	logger.SectionStart("Compute Second Hash")
	// Compute again (should be identical)
	hash2, err := computeFileHash(path)
	testutil.AssertNoError(t, err, "computeFileHash second call")
	testutil.AssertEqual(t, hash1, hash2, "Hash should be identical")
	logger.Success("File hash computation works correctly")
	logger.SectionEnd("Compute Second Hash")
}

func TestComputeSegmentHash(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Segment Directory")
	tmpDir := t.TempDir()
	segDir := filepath.Join(tmpDir, "segments")

	// Create segment directory
	testutil.AssertNoError(t, os.MkdirAll(segDir, 0o755), "MkdirAll")

	// Create test files
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(segDir, "seg1.txt"), []byte("segment 1"), 0o644), "WriteFile seg1")
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(segDir, "seg2.txt"), []byte("segment 2"), 0o644), "WriteFile seg2")
	logger.SectionEnd("Setup Segment Directory")

	logger.SectionStart("Compute First Hash")
	// Compute hash
	hash1, err := computeSegmentHash(segDir)
	testutil.AssertNoError(t, err, "computeSegmentHash")
	testutil.AssertNotEqual(t, "", hash1, "Hash should not be empty")
	logger.SectionEnd("Compute First Hash")

	logger.SectionStart("Compute Second Hash")
	// Compute again (should be identical)
	hash2, err := computeSegmentHash(segDir)
	testutil.AssertNoError(t, err, "computeSegmentHash second call")
	testutil.AssertEqual(t, hash1, hash2, "Hash should be identical")
	logger.Success("Segment hash computation works correctly")
	logger.SectionEnd("Compute Second Hash")
}

func TestComputeSegmentHash_EmptyDir(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Empty Directory")
	tmpDir := t.TempDir()
	segDir := filepath.Join(tmpDir, "empty")

	// Create empty directory
	testutil.AssertNoError(t, os.MkdirAll(segDir, 0o755), "MkdirAll")
	logger.SectionEnd("Setup Empty Directory")

	logger.SectionStart("Compute Hash for Empty Directory")
	// Compute hash (should succeed with empty hash)
	hash, err := computeSegmentHash(segDir)
	testutil.AssertNoError(t, err, "computeSegmentHash for empty directory")
	testutil.AssertNotEqual(t, "", hash, "Hash should not be empty even for empty directory")
	logger.Success("Empty directory hash computation works correctly")
	logger.SectionEnd("Compute Hash for Empty Directory")
}

func TestComputeSegmentHash_NonExistent(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Nonexistent Directory")
	hash, err := computeSegmentHash("/nonexistent/segments")
	testutil.AssertNoError(t, err, "computeSegmentHash should not fail for nonexistent dir")
	testutil.AssertEqual(t, "", hash, "Hash should be empty for nonexistent directory")
	logger.Success("Nonexistent directory hash computation works correctly")
	logger.SectionEnd("Test Nonexistent Directory")
}
