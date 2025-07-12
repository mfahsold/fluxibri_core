package lora

import (
	"bytes"
	"encoding/binary"
	"os"
)

// Adapter holds LoRA weights.
type Adapter []float32

// MixAdapters linearly combines multiple adapters using weights.
func MixAdapters(adapters []Adapter, weights []float32) Adapter {
	if len(adapters) == 0 {
		return nil
	}
	out := make(Adapter, len(adapters[0]))
	for i := range out {
		var sum float32
		for j, ad := range adapters {
			if i < len(ad) {
				sum += weights[j] * ad[i]
			}
		}
		out[i] = sum
	}
	return out
}

// SaveAdapterToGGUF writes adapter weights to a minimal GGUF file.
func SaveAdapterToGGUF(outPath string, adapter Adapter) error {
	const (
		version    = uint32(3)
		kvPairs    = int64(1)
		numTensors = int64(1)
	)

	buf := new(bytes.Buffer)
	buf.WriteString("GGUF")
	binary.Write(buf, binary.LittleEndian, version)
	binary.Write(buf, binary.LittleEndian, numTensors)
	binary.Write(buf, binary.LittleEndian, kvPairs)

	key := "general.architecture"
	val := "meta-lora"
	binary.Write(buf, binary.LittleEndian, uint64(len(key)))
	buf.WriteString(key)
	binary.Write(buf, binary.LittleEndian, int32(8)) // string
	binary.Write(buf, binary.LittleEndian, uint64(len(val)))
	buf.WriteString(val)

	tname := "adapter"
	binary.Write(buf, binary.LittleEndian, uint32(len(tname)))
	buf.WriteString(tname)
	binary.Write(buf, binary.LittleEndian, uint32(1))            // dims
	binary.Write(buf, binary.LittleEndian, uint64(len(adapter))) // dim0
	binary.Write(buf, binary.LittleEndian, uint32(0))            // f32 type
	offsetPos := buf.Len()
	binary.Write(buf, binary.LittleEndian, uint64(0)) // offset placeholder

	dataOffset := uint64(buf.Len())
	binary.LittleEndian.PutUint64(buf.Bytes()[offsetPos:], dataOffset)

	for _, v := range adapter {
		binary.Write(buf, binary.LittleEndian, v)
	}

	return os.WriteFile(outPath, buf.Bytes(), 0o644)
}
