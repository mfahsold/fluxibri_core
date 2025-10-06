// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage persist

// SPDX-License-Identifier: AGPL-3.0-or-later

// Package persist handles Warp-Core persistence (GOB serialization, video artifacts, metadata).
// This package extracts serialization logic from store.go to enable:
// - Clean separation of concerns
// - Independent testing of save/load
// - Version migration strategies
// - Multiple backend support (future: msgpack, protobuf)
package persist

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/index"
)

// Serializer handles saving and loading Warp-Core stores.
type Serializer interface {
	// Save persists store data to disk (GOB + video artifacts).
	Save(data *StoreData, path string) error

	// Load restores store data from disk.
	Load(path string) (*StoreData, error)

	// Version returns the serialization version.
	Version() string
}

// StoreData contains all data needed to save/load a Warp-Core store.
// This mirrors the diskStore struct in store.go but is public and documented.
type StoreData struct {
	// Version info
	Version string

	// PCA components
	Mean []float64
	U1   []float64 // Y-axis (luminance)
	U2   []float64 // Cb (blue-difference)
	U3   []float64 // Cr (red-difference)

	// Y-index data
	IndexY       []float32
	IndexPath    string
	IndexHash    string
	YIndexMode   string // "linear", "quantised" (IVF)
	YIndexNList  int
	YIndexNProbe int

	// Residuals and compression
	ResidualNorms []float32
	CbcrQuant     []byte
	CbScale       float32
	CrScale       float32
	FrameWidth    int
	FrameHeight   int
	ResidualCodec string

	// Video encoding metadata
	VideoPath string
	VideoHash string
	UseMemvid bool

	// Segment storage
	SegmentDir  string
	SegmentHash string

	// Query parameters
	RefineThreshold  float32
	CandidateInflate int
	TauAdaptive      bool
	TauFloor         float32
	TauScale         float32
	TauAlpha         float32
	LastTau          float32

	// Product Quantization (if enabled)
	PQEnabled     bool
	PQDims        int
	PQM           int // Number of subvectors
	PQK           int // Centroids per subvector
	PQSubDims     int
	PQUseRotation bool
	PQCodebooks   [][][]float32 // [M][K][SubDims]
	PQRotation    [][]float32   // Rotation matrix (if OPQ)
	PQCodes       [][]uint8     // Compressed codes [N][M]

	// Metadata
	Count       int      // Number of vectors
	DocMetadata []string // Human-readable document names

	// Local CbCr values (legacy)
	Cbcr [][2]float32
}

// GOBSerializer implements Serializer using Go's gob encoding.
type GOBSerializer struct {
	version string
}

// NewGOBSerializer creates a new GOB-based serializer.
func NewGOBSerializer() *GOBSerializer {
	return &GOBSerializer{
		version: "v1.0",
	}
}

// Version returns the serialization version.
func (s *GOBSerializer) Version() string {
	return s.version
}

// Save persists store data to disk using GOB encoding.
func (s *GOBSerializer) Save(data *StoreData, path string) error {
	if data == nil {
		return core.WrapError(core.ErrInvalidPath, "nil store data")
	}
	if path == "" {
		return core.WrapError(core.ErrInvalidPath, "empty path")
	}

	// Create directory if needed
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return core.WrapError(err, "create directory")
		}
	}

	// Write index snapshot if path is set
	if data.IndexPath != "" && len(data.IndexY) > 0 {
		hash, err := writeIndexSnapshot(data.IndexPath, data.IndexY)
		if err != nil {
			return core.WrapError(err, "write index snapshot")
		}
		data.IndexHash = hash
		if err := writeSortedIndexSnapshot(data.IndexPath, data.IndexY); err != nil {
			return core.WrapError(err, "write sorted index snapshot")
		}
	}

	// Compute segment hash if segment dir exists
	if data.SegmentDir != "" {
		hash, err := computeSegmentHash(data.SegmentDir)
		if err != nil {
			return core.WrapError(err, "compute segment hash")
		}
		data.SegmentHash = hash
	}

	// Compute video hash if video exists
	if data.VideoPath != "" && data.VideoHash == "" {
		hash, err := computeFileHash(data.VideoPath)
		if err == nil {
			data.VideoHash = hash
		}
	}

	// Create GOB file
	f, err := os.Create(path)
	if err != nil {
		return core.WrapError(err, "create file")
	}
	defer f.Close()

	// Set version
	data.Version = s.version

	// Encode
	enc := gob.NewEncoder(f)
	if err := enc.Encode(data); err != nil {
		return core.WrapError(err, "gob encode")
	}

	return nil
}

// Load restores store data from disk using GOB decoding.
func (s *GOBSerializer) Load(path string) (*StoreData, error) {
	if path == "" {
		return nil, core.WrapError(core.ErrInvalidPath, "empty path")
	}

	// Open GOB file
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, core.WrapError(core.ErrInvalidPath, "file not found")
		}
		return nil, core.WrapError(err, "open file")
	}
	defer f.Close()

	// Decode
	var data StoreData
	dec := gob.NewDecoder(f)
	if err := dec.Decode(&data); err != nil {
		return nil, core.WrapError(core.ErrCorruptedData, "gob decode")
	}

	// Verify index snapshot if present
	if data.IndexPath != "" && data.IndexHash != "" {
		if err := verifyIndexSnapshot(data.IndexPath, data.IndexHash, len(data.IndexY)); err != nil {
			return nil, core.WrapError(err, "verify index snapshot")
		}
	}

	// Verify segment hash if present
	if data.SegmentDir != "" && data.SegmentHash != "" {
		hash, err := computeSegmentHash(data.SegmentDir)
		if err != nil {
			return nil, core.WrapError(err, "verify segment hash")
		}
		if hash != data.SegmentHash {
			return nil, core.WrapError(core.ErrCorruptedData, "segment hash mismatch")
		}
	}

	// Verify video hash if present
	if data.VideoPath != "" && data.VideoHash != "" {
		hash, err := computeFileHash(data.VideoPath)
		if err != nil {
			return nil, core.WrapError(err, "verify video hash")
		}
		if hash != data.VideoHash {
			return nil, core.WrapError(core.ErrCorruptedData, "video hash mismatch")
		}
	}

	return &data, nil
}

// writeIndexSnapshot writes Y-index values to a binary file and returns SHA256 hash.
func writeIndexSnapshot(path string, indexY []float32) (string, error) {
	if path == "" {
		return "", nil
	}

	// Create directory if needed
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}

	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	// Write binary data
	h := sha256.New()
	w := io.MultiWriter(f, h)
	for _, y := range indexY {
		if err := writeLittleEndianFloat32(w, y); err != nil {
			return "", err
		}
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeSortedIndexSnapshot(base string, values []float32) error {
	if base == "" {
		return nil
	}
	path := index.SortedSnapshotPath(base)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	ids := make([]int, len(values))
	for i := range ids {
		ids[i] = i
	}
	sort.Slice(ids, func(i, j int) bool {
		return values[ids[i]] < values[ids[j]]
	})

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	count := len(values)
	header := make([]byte, index.SortedHeaderSize)
	copy(header[:4], index.SortedMagic)
	binary.LittleEndian.PutUint32(header[4:8], 1)
	binary.LittleEndian.PutUint64(header[8:16], uint64(count))
	if _, err := f.Write(header); err != nil {
		return err
	}

	yBytes := make([]byte, count*4)
	idBytes := make([]byte, count*4)
	for i, idx := range ids {
		binary.LittleEndian.PutUint32(yBytes[i*4:(i+1)*4], math.Float32bits(values[idx]))
		binary.LittleEndian.PutUint32(idBytes[i*4:(i+1)*4], uint32(idx))
	}
	if _, err := f.Write(yBytes); err != nil {
		return err
	}
	_, err = f.Write(idBytes)
	return err
}

// verifyIndexSnapshot verifies the Y-index snapshot matches the expected hash.
func verifyIndexSnapshot(path, expectedHash string, expectedCount int) error {
	if path == "" || expectedHash == "" {
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if actualHash != expectedHash {
		return fmt.Errorf("index hash mismatch: got %s, want %s", actualHash, expectedHash)
	}

	return nil
}

// computeSegmentHash computes SHA256 hash of all segment files in a directory.
func computeSegmentHash(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}

	h := sha256.New()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return "", err
		}
		f.Close()
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// computeFileHash computes SHA256 hash of a single file.
func computeFileHash(path string) (string, error) {
	if path == "" {
		return "", nil
	}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeLittleEndianFloat32 writes a float32 in little-endian byte order.
func writeLittleEndianFloat32(w io.Writer, val float32) error {
	// Convert float32 to uint32 (IEEE 754)
	bits := math.Float32bits(val)
	buf := [4]byte{
		byte(bits),
		byte(bits >> 8),
		byte(bits >> 16),
		byte(bits >> 24),
	}
	_, err := w.Write(buf[:])
	return err
}
