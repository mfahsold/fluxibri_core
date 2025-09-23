// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gguf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// Architecture reads general.architecture from a GGUF file.
func Architecture(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	magic := make([]byte, 4)
	if _, err := io.ReadFull(r, magic); err != nil {
		return "", err
	}
	if string(magic) != "GGUF" {
		return "", errors.New("invalid magic")
	}
	var version uint32
	if err := binary.Read(r, binary.LittleEndian, &version); err != nil {
		return "", err
	}
	var nTensors int64
	var nKV int64
	if err := binary.Read(r, binary.LittleEndian, &nTensors); err != nil {
		return "", err
	}
	if err := binary.Read(r, binary.LittleEndian, &nKV); err != nil {
		return "", err
	}
	for i := int64(0); i < nKV; i++ {
		var keyLen uint64
		if err := binary.Read(r, binary.LittleEndian, &keyLen); err != nil {
			return "", err
		}
		keyBytes := make([]byte, keyLen)
		if _, err := io.ReadFull(r, keyBytes); err != nil {
			return "", err
		}
		key := string(keyBytes)
		var typ int32
		if err := binary.Read(r, binary.LittleEndian, &typ); err != nil {
			return "", err
		}
		switch typ {
		case 8: // string
			var valLen uint64
			if err := binary.Read(r, binary.LittleEndian, &valLen); err != nil {
				return "", err
			}
			valBytes := make([]byte, valLen)
			if _, err := io.ReadFull(r, valBytes); err != nil {
				return "", err
			}
			if key == "general.architecture" {
				return string(valBytes), nil
			}
		case 9: // array
			var arrType int32
			if err := binary.Read(r, binary.LittleEndian, &arrType); err != nil {
				return "", err
			}
			var arrLen uint64
			if err := binary.Read(r, binary.LittleEndian, &arrLen); err != nil {
				return "", err
			}
			size := int64(elemSize(arrType)) * int64(arrLen)
			if size < 0 {
				return "", errors.New("invalid array size")
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return "", err
			}
		default:
			size := int64(elemSize(typ))
			if size <= 0 {
				return "", errors.New("invalid element size")
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return "", err
			}
		}
	}
	return "", errors.New("architecture not found")
}

func elemSize(t int32) int {
	switch t {
	case 0, 1, 7:
		return 1
	case 2, 3:
		return 2
	case 4, 5, 6:
		return 4
	case 10, 11, 12:
		return 8
	default:
		return 0
	}
}

var knownArch = map[string]struct{}{
	"llama":   {},
	"mpt":     {},
	"gptneox": {},
	"gptj":    {},
	"gpt2":    {},
	"bloom":   {},
	"falcon":  {},
	"mamba":   {},
	"rwkv":    {},
	"phi":     {},
	"phi2":    {},
	"phi-1_5": {},
	"phi3":    {},
	"gemma":   {},
	"gemma3n": {},
	"mistral": {},
}

// ValidateArchitecture checks if the arch string is recognized.
func ValidateArchitecture(arch string) error {
	if arch == "" {
		return errors.New("architecture missing")
	}
	if _, ok := knownArch[arch]; ok {
		return nil
	}
	return errors.New("unknown architecture: " + arch)
}
