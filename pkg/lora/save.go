// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import (
	"bufio"
	"encoding/binary"
	"os"
)

// SaveAdapterToGGUF writes the adapter weights to path as a minimal GGUF file.
// The file records "adapter" as the architecture and stores a single tensor
// named "weights" containing the float32 slice.
func SaveAdapterToGGUF(path string, ad Adapter) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	// header
	if _, err := w.Write([]byte("GGUF")); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint32(3)); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint64(1)); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint64(1)); err != nil {
		return err
	}
	key := []byte("general.architecture")
	if err := binary.Write(w, binary.LittleEndian, uint64(len(key))); err != nil {
		return err
	}
	if _, err := w.Write(key); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint32(8)); err != nil { // string
		return err
	}
	arch := []byte("adapter")
	if err := binary.Write(w, binary.LittleEndian, uint64(len(arch))); err != nil {
		return err
	}
	if _, err := w.Write(arch); err != nil {
		return err
	}
	name := []byte("weights")
	if err := binary.Write(w, binary.LittleEndian, uint64(len(name))); err != nil {
		return err
	}
	if _, err := w.Write(name); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint32(1)); err != nil { // dims
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint64(len(ad))); err != nil {
		return err
	}
	if err := binary.Write(w, binary.LittleEndian, uint32(0)); err != nil { // f32
		return err
	}
	offset := uint64(0)
	if err := binary.Write(w, binary.LittleEndian, offset); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	// data
	for _, v := range ad {
		if err := binary.Write(f, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	return nil
}
