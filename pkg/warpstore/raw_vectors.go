// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"unsafe"

	mmap "github.com/edsrzf/mmap-go"
)

const (
	rawVectorsMagic      = "WRV1"
	rawVectorsHeaderSize = 24
)

type mappedRawVectors struct {
	mm    mmap.MMap
	data  []float32
	count int
	dims  int
}

func (m *mappedRawVectors) Close() error {
	if m == nil {
		return nil
	}
	data := m.mm
	m.mm = nil
	m.data = nil
	if data != nil {
		return data.Unmap()
	}
	return nil
}

func (m *mappedRawVectors) Vector(i int) ([]float32, error) {
	if m == nil {
		return nil, fmt.Errorf("warpstore: raw vectors unavailable")
	}
	if i < 0 || i >= m.count {
		return nil, fmt.Errorf("warpstore: raw vector index %d out of bounds (count=%d)", i, m.count)
	}
	offset := i * m.dims
	return m.data[offset : offset+m.dims], nil
}

func (m *mappedRawVectors) Dims() int {
	if m == nil {
		return 0
	}
	return m.dims
}

func (m *mappedRawVectors) Count() int {
	if m == nil {
		return 0
	}
	return m.count
}

func writeRawVectors(path string, vectors [][]float32) (count int, dims int, hash string, err error) {
	if path == "" {
		return 0, 0, "", fmt.Errorf("warpstore: raw vector path required")
	}
	count = len(vectors)
	if count == 0 {
		return 0, 0, "", fmt.Errorf("warpstore: cannot persist empty raw vectors")
	}
	dims = len(vectors[0])
	if dims == 0 {
		return 0, 0, "", fmt.Errorf("warpstore: raw vector dimension must be > 0")
	}
	for i := range vectors {
		if len(vectors[i]) != dims {
			return 0, 0, "", fmt.Errorf("warpstore: raw vector %d dimension mismatch: got %d want %d", i, len(vectors[i]), dims)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, 0, "", err
	}
	tmpPath := path + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return 0, 0, "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	writer := io.MultiWriter(f, h)

	header := make([]byte, rawVectorsHeaderSize)
	copy(header[:4], rawVectorsMagic)
	binary.LittleEndian.PutUint32(header[4:8], 1) // version
	binary.LittleEndian.PutUint64(header[8:16], uint64(count))
	binary.LittleEndian.PutUint32(header[16:20], uint32(dims))
	if _, err := writer.Write(header); err != nil {
		return 0, 0, "", err
	}

	buf := make([]byte, 4)
	for i := range vectors {
		vec := vectors[i]
		for j := 0; j < dims; j++ {
			binary.LittleEndian.PutUint32(buf, math.Float32bits(vec[j]))
			if _, err := writer.Write(buf); err != nil {
				return 0, 0, "", err
			}
		}
	}

	if err := f.Sync(); err != nil {
		return 0, 0, "", err
	}
	if err := f.Close(); err != nil {
		return 0, 0, "", err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return 0, 0, "", err
	}
	hash = hex.EncodeToString(h.Sum(nil))
	return count, dims, hash, nil
}

func openMappedRawVectors(path string, expectedCount, expectedDims int) (*mappedRawVectors, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	mm, err := mmap.Map(file, mmap.RDONLY, 0)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	if len(mm) < rawVectorsHeaderSize {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector snapshot truncated (%d bytes)", len(mm))
	}
	if string(mm[:4]) != rawVectorsMagic {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector snapshot magic mismatch")
	}
	count := int(binary.LittleEndian.Uint64(mm[8:16]))
	dims := int(binary.LittleEndian.Uint32(mm[16:20]))
	if expectedCount > 0 && expectedCount != count {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector count mismatch (got %d want %d)", count, expectedCount)
	}
	if expectedDims > 0 && expectedDims != dims {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector dimension mismatch (got %d want %d)", dims, expectedDims)
	}
	payload := mm[rawVectorsHeaderSize:]
	expectedBytes := count * dims * 4
	if len(payload) != expectedBytes {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector payload size mismatch (got %d want %d)", len(payload), expectedBytes)
	}
	if len(payload) == 0 {
		_ = mm.Unmap()
		return nil, fmt.Errorf("warpstore: raw vector payload empty")
	}
	data := unsafe.Slice((*float32)(unsafe.Pointer(&payload[0])), count*dims)
	return &mappedRawVectors{mm: mm, data: data, count: count, dims: dims}, nil
}
