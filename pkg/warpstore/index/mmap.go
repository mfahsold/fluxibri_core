package index

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	mmap "github.com/edsrzf/mmap-go"
)

const (
	SortedMagic      = "WIDX"
	SortedHeaderSize = 16
)

type mappedIndex struct {
	mm       mmap.MMap
	yValues  []float32
	idValues []uint32
}

func openMappedIndex(path string, expected int) (*mappedIndex, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	mm, err := mmap.Map(file, mmap.RDONLY, 0)
	file.Close()
	if err != nil {
		return nil, err
	}
	if len(mm) < SortedHeaderSize {
		mm.Unmap()
		return nil, fmt.Errorf("index: sorted snapshot too small")
	}
	if string(mm[:4]) != SortedMagic {
		mm.Unmap()
		return nil, fmt.Errorf("index: sorted snapshot magic mismatch")
	}
	count := int(binary.LittleEndian.Uint64(mm[8:16]))
	if expected > 0 && expected != count {
		mm.Unmap()
		return nil, fmt.Errorf("index: sorted snapshot count mismatch")
	}
	required := SortedHeaderSize + count*8
	if len(mm) < required {
		mm.Unmap()
		return nil, fmt.Errorf("index: sorted snapshot truncated")
	}
	floats := mm[SortedHeaderSize : SortedHeaderSize+count*4]
	ids := mm[SortedHeaderSize+count*4 : required]
	ySlice := unsafe.Slice((*float32)(unsafe.Pointer(&floats[0])), count)
	idSlice := unsafe.Slice((*uint32)(unsafe.Pointer(&ids[0])), count)
	return &mappedIndex{mm: mm, yValues: ySlice, idValues: idSlice}, nil
}

func (m *mappedIndex) Close() error {
	if m == nil {
		return nil
	}
	return m.mm.Unmap()
}

func SortedSnapshotPath(base string) string {
	if base == "" {
		return ""
	}
	return filepath.Clean(base) + ".sorted"
}
