package axera

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// ============================================================================
// GGUF File Format Constants
// ============================================================================

const (
	GGUFMagicBytes  = 0x46554747 // "GGUF"
	GGUFMinVersion  = 2
	GGUFMaxVersion  = 3
	MaxMetadataSize = 100 * 1024 * 1024 // 100MB cap on metadata
)

// ============================================================================
// GGUF Metadata Types
// ============================================================================

// MetadataType represents GGUF metadata value types
type MetadataType uint32

const (
	MetadataTypeUint8 MetadataType = iota
	MetadataTypeInt8
	MetadataTypeUint16
	MetadataTypeInt16
	MetadataTypeUint32
	MetadataTypeInt32
	MetadataTypeFloat32
	MetadataTypeUint64
	MetadataTypeInt64
	MetadataTypeFloat64
	MetadataBool
	MetadataString
	MetadataArray
)

// ============================================================================
// GGUF Loader
// ============================================================================

// GGUFLoader reads and parses GGUF model files
type GGUFLoader struct {
	filePath string
	file     *os.File
	header   *GGUFHeader
	tensors  map[string]*Tensor
	metadata map[string]interface{}
}

// NewGGUFLoader creates a new GGUF loader for the given file path
func NewGGUFLoader(filePath string) *GGUFLoader {
	return &GGUFLoader{
		filePath: filePath,
		tensors:  make(map[string]*Tensor),
		metadata: make(map[string]interface{}),
	}
}

// Load reads and parses the entire GGUF file
// Returns error context for debugging (Rule EH-002: exported functions require context)
func (gl *GGUFLoader) Load() error {
	// Open file
	file, err := os.Open(gl.filePath)
	if err != nil {
		return fmt.Errorf("gguf_loader: failed to open file %q: %w", gl.filePath, err)
	}
	gl.file = file
	defer file.Close()

	// Read and validate header
	if err := gl.readHeader(); err != nil {
		return fmt.Errorf("gguf_loader: failed to read header: %w", err)
	}

	// Read metadata
	if err := gl.readMetadata(); err != nil {
		return fmt.Errorf("gguf_loader: failed to read metadata: %w", err)
	}

	// Read tensor information
	if err := gl.readTensors(); err != nil {
		return fmt.Errorf("gguf_loader: failed to read tensor info: %w", err)
	}

	return nil
}

// readHeader parses the GGUF file header (first 32 bytes)
func (gl *GGUFLoader) readHeader() error {
	// Read header bytes
	headerBytes := make([]byte, 32)
	if _, err := io.ReadFull(gl.file, headerBytes); err != nil {
		return fmt.Errorf("failed to read header bytes: %w", err)
	}

	reader := bytes.NewReader(headerBytes)

	// Parse fixed fields (little-endian)
	var magic, version uint32
	var tensorCountU64, kvCountU64 uint64

	if err := binary.Read(reader, binary.LittleEndian, &magic); err != nil {
		return fmt.Errorf("failed to read magic: %w", err)
	}
	if magic != GGUFMagicBytes {
		return fmt.Errorf("invalid GGUF magic number: 0x%08x (expected 0x%08x)", magic, GGUFMagicBytes)
	}

	if err := binary.Read(reader, binary.LittleEndian, &version); err != nil {
		return fmt.Errorf("failed to read version: %w", err)
	}
	if version < GGUFMinVersion || version > GGUFMaxVersion {
		return fmt.Errorf("unsupported GGUF version: %d (supported: %d-%d)", version, GGUFMinVersion, GGUFMaxVersion)
	}

	if err := binary.Read(reader, binary.LittleEndian, &tensorCountU64); err != nil {
		return fmt.Errorf("failed to read tensor count: %w", err)
	}

	if err := binary.Read(reader, binary.LittleEndian, &kvCountU64); err != nil {
		return fmt.Errorf("failed to read KV count: %w", err)
	}

	gl.header = &GGUFHeader{
		MagicNumber: magic,
		Version:     version,
		TensorCount: tensorCountU64,
		MetadataKVs: kvCountU64,
	}

	return nil
}

// readMetadata parses GGUF metadata key-value pairs
func (gl *GGUFLoader) readMetadata() error {
	if gl.header.MetadataKVs == 0 {
		return nil
	}

	// Cap to prevent excessive memory usage
	maxKVs := uint64(10000)
	if gl.header.MetadataKVs > maxKVs {
		return fmt.Errorf("metadata KV count exceeds safety limit: %d > %d", gl.header.MetadataKVs, maxKVs)
	}

	for i := uint64(0); i < gl.header.MetadataKVs; i++ {
		// Read key length
		var keyLen uint32
		if err := binary.Read(gl.file, binary.LittleEndian, &keyLen); err != nil {
			return fmt.Errorf("failed to read key length for KV %d: %w", i, err)
		}

		// Sanity check on key length
		if keyLen > 10*1024 {
			return fmt.Errorf("key length too large for KV %d: %d bytes", i, keyLen)
		}

		// Read key
		keyBytes := make([]byte, keyLen)
		if _, err := io.ReadFull(gl.file, keyBytes); err != nil {
			return fmt.Errorf("failed to read key for KV %d: %w", i, err)
		}
		key := string(keyBytes)

		// Read value type
		var valueType MetadataType
		if err := binary.Read(gl.file, binary.LittleEndian, (*uint32)(&valueType)); err != nil {
			return fmt.Errorf("failed to read value type for key %q: %w", key, err)
		}

		// Parse value based on type
		value, err := gl.readMetadataValue(valueType)
		if err != nil {
			return fmt.Errorf("failed to read value for key %q (type %d): %w", key, valueType, err)
		}

		gl.metadata[key] = value
	}

	return nil
}

// readMetadataValue reads a single metadata value of the specified type
func (gl *GGUFLoader) readMetadataValue(valueType MetadataType) (interface{}, error) {
	switch valueType {
	case MetadataTypeUint8:
		var v uint8
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read uint8: %w", err)
		}
		return v, nil

	case MetadataTypeInt8:
		var v int8
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read int8: %w", err)
		}
		return v, nil

	case MetadataTypeUint16:
		var v uint16
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read uint16: %w", err)
		}
		return v, nil

	case MetadataTypeInt16:
		var v int16
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read int16: %w", err)
		}
		return v, nil

	case MetadataTypeUint32:
		var v uint32
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read uint32: %w", err)
		}
		return v, nil

	case MetadataTypeInt32:
		var v int32
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read int32: %w", err)
		}
		return v, nil

	case MetadataTypeFloat32:
		var v float32
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read float32: %w", err)
		}
		return v, nil

	case MetadataTypeUint64:
		var v uint64
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read uint64: %w", err)
		}
		return v, nil

	case MetadataTypeInt64:
		var v int64
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read int64: %w", err)
		}
		return v, nil

	case MetadataTypeFloat64:
		var v float64
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read float64: %w", err)
		}
		return v, nil

	case MetadataBool:
		var v uint8
		if err := binary.Read(gl.file, binary.LittleEndian, &v); err != nil {
			return nil, fmt.Errorf("failed to read bool: %w", err)
		}
		return v != 0, nil

	case MetadataString:
		var strlen uint32
		if err := binary.Read(gl.file, binary.LittleEndian, &strlen); err != nil {
			return nil, fmt.Errorf("failed to read string length: %w", err)
		}

		// Sanity check
		if strlen > 100*1024 {
			return nil, fmt.Errorf("string length too large: %d bytes", strlen)
		}

		strBytes := make([]byte, strlen)
		if _, err := io.ReadFull(gl.file, strBytes); err != nil {
			return nil, fmt.Errorf("failed to read string bytes: %w", err)
		}
		return string(strBytes), nil

	case MetadataArray:
		// Arrays contain element type and count
		var elemType MetadataType
		var elemCount uint32
		if err := binary.Read(gl.file, binary.LittleEndian, (*uint32)(&elemType)); err != nil {
			return nil, fmt.Errorf("failed to read array element type: %w", err)
		}
		if err := binary.Read(gl.file, binary.LittleEndian, &elemCount); err != nil {
			return nil, fmt.Errorf("failed to read array element count: %w", err)
		}

		// For now, skip reading array contents (future enhancement)
		// This is a placeholder for full array support
		return fmt.Sprintf("<array of %d elements>", elemCount), nil

	default:
		return fmt.Sprintf("<unknown type %d>", valueType), nil
	}
}

// readTensors reads tensor metadata (names, shapes, types, offsets)
func (gl *GGUFLoader) readTensors() error {
	if gl.header.TensorCount == 0 {
		return nil
	}

	// Cap to prevent excessive processing
	maxTensors := uint64(100000)
	if gl.header.TensorCount > maxTensors {
		return fmt.Errorf("tensor count exceeds safety limit: %d > %d", gl.header.TensorCount, maxTensors)
	}

	for i := uint64(0); i < gl.header.TensorCount; i++ {
		tensor, err := gl.readTensorInfo()
		if err != nil {
			return fmt.Errorf("failed to read tensor %d: %w", i, err)
		}

		gl.tensors[tensor.Name] = tensor
	}

	return nil
}

// readTensorInfo reads a single tensor's header information
func (gl *GGUFLoader) readTensorInfo() (*Tensor, error) {
	// Read tensor name
	var nameLen uint32
	if err := binary.Read(gl.file, binary.LittleEndian, &nameLen); err != nil {
		return nil, fmt.Errorf("failed to read tensor name length: %w", err)
	}

	if nameLen > 10*1024 {
		return nil, fmt.Errorf("tensor name too long: %d bytes", nameLen)
	}

	nameBytes := make([]byte, nameLen)
	if _, err := io.ReadFull(gl.file, nameBytes); err != nil {
		return nil, fmt.Errorf("failed to read tensor name: %w", err)
	}
	tensorName := string(nameBytes)

	// Read tensor dimensions
	var ndims uint32
	if err := binary.Read(gl.file, binary.LittleEndian, &ndims); err != nil {
		return nil, fmt.Errorf("failed to read tensor dims for %q: %w", tensorName, err)
	}

	if ndims > 16 {
		return nil, fmt.Errorf("tensor has too many dimensions: %d (max 16)", ndims)
	}

	// Read shape
	shape := make([]uint32, ndims)
	for j := uint32(0); j < ndims; j++ {
		var dim uint64
		if err := binary.Read(gl.file, binary.LittleEndian, &dim); err != nil {
			return nil, fmt.Errorf("failed to read dimension %d for tensor %q: %w", j, tensorName, err)
		}
		if dim > 1e9 {
			return nil, fmt.Errorf("dimension too large: %d for tensor %q", dim, tensorName)
		}
		shape[j] = uint32(dim)
	}

	// Read data type
	var dtypeVal uint32
	if err := binary.Read(gl.file, binary.LittleEndian, &dtypeVal); err != nil {
		return nil, fmt.Errorf("failed to read data type for tensor %q: %w", tensorName, err)
	}
	dtype := DataType(dtypeVal)

	// Read tensor offset in file
	var offset uint64
	if err := binary.Read(gl.file, binary.LittleEndian, &offset); err != nil {
		return nil, fmt.Errorf("failed to read tensor offset for %q: %w", tensorName, err)
	}

	// Calculate tensor size (simplified - doesn't include quantization details)
	var size int64
	switch dtype {
	case DataTypeF32:
		size = 4
	case DataTypeF16:
		size = 2
	case DataTypeQ4_0:
		size = 1
	case DataTypeQ4_K, DataTypeQ5_K:
		size = 1
	case DataTypeQ8_0:
		size = 1
	default:
		size = 1
	}

	// Multiply by all dimensions
	for _, dim := range shape {
		size *= int64(dim)
	}

	tensor := &Tensor{
		Name:       tensorName,
		Shape:      shape,
		Type:       dtype,
		FileOffset: int64(offset),
		Size:       size,
	}

	return tensor, nil
}

// GetModel returns the parsed GGUFModel with all tensors and metadata
func (gl *GGUFLoader) GetModel(filePath string) (*GGUFModel, error) {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	return &GGUFModel{
		Header:    gl.header,
		Tensors:   gl.tensors,
		Metadata:  gl.metadata,
		FilePath:  filePath,
		TotalSize: fileInfo.Size(),
	}, nil
}

// TensorCount returns the number of tensors parsed
func (gl *GGUFLoader) TensorCount() int {
	return len(gl.tensors)
}

// Tensor returns a specific tensor by name, or nil if not found
func (gl *GGUFLoader) Tensor(name string) *Tensor {
	return gl.tensors[name]
}

// Tensors returns all tensors as a map
func (gl *GGUFLoader) Tensors() map[string]*Tensor {
	return gl.tensors
}

// Metadata returns parsed metadata as a map
func (gl *GGUFLoader) Metadata() map[string]interface{} {
	return gl.metadata
}

// Header returns the GGUF file header
func (gl *GGUFLoader) Header() *GGUFHeader {
	return gl.header
}

// ValidateModel performs basic model validation
// Returns error context for any validation failures (Rule EH-002)
func (gl *GGUFLoader) ValidateModel() error {
	if gl.header == nil {
		return fmt.Errorf("model header not loaded")
	}

	if gl.header.TensorCount == 0 {
		return fmt.Errorf("model has no tensors")
	}

	if len(gl.tensors) == 0 {
		return fmt.Errorf("no tensors were extracted")
	}

	if uint64(len(gl.tensors)) != gl.header.TensorCount {
		return fmt.Errorf("tensor count mismatch: expected %d, got %d", gl.header.TensorCount, len(gl.tensors))
	}

	// Verify all tensors have valid shapes
	for name, tensor := range gl.tensors {
		if len(tensor.Shape) == 0 {
			return fmt.Errorf("tensor %q has no shape", name)
		}

		for i, dim := range tensor.Shape {
			if dim == 0 {
				return fmt.Errorf("tensor %q dimension %d is zero", name, i)
			}
		}
	}

	return nil
}

// Close closes the underlying file handle
func (gl *GGUFLoader) Close() error {
	if gl.file != nil {
		return gl.file.Close()
	}
	return nil
}
