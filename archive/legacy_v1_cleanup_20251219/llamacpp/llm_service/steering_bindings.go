//go:build cgo && llama

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/common -I${SRCDIR}/../../third_party/llama.cpp/ggml/include
#cgo pkg-config: llama
#include "llama.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"log"
	"sync"
	"unsafe"
)

var steeringBufferPool = sync.Pool{
	New: func() any {
		return make([]float32, 0, 4096)
	},
}

// ApplySteeringVector applies a control vector to the model using llama.cpp's official cvec API.
// This leverages the built-in control vector mechanism that's already integrated into the forward pass.
//
// Research foundation: Energy-Driven Steering (arXiv:2510.08646), CASAL (arXiv:2510.02324)
//
// The steering formula is: h'_l = h_l + α * v_steer
// where:
//   - h_l is the original hidden state at layer l
//   - α is the steering gain (typically 0.1-1.5)
//   - v_steer is the steering vector (pre-computed, normalized)
//   - h'_l is the modified hidden state
//
// Args:
//   - ctx: llama context (from Model.ctx field)
//   - payload: steering payload (dense or sparse representation converted to dense)
//   - layerStart: first layer to apply steering (inclusive, 0-indexed)
//   - layerEnd: last layer to apply steering (inclusive)
//   - gain: steering strength multiplier (typical range: 0.1-1.5, default: 0.15)
//
// Returns error if:
//   - ctx is nil
//   - vector is empty or wrong size
//   - llama_apply_adapter_cvec() fails
func ApplySteeringVector(ctx *C.struct_llama_context, payload SteeringPayload, layerStart, layerEnd int32, gain float32) error {
	if ctx == nil {
		return fmt.Errorf("llama context is nil")
	}
	if payload == nil {
		return fmt.Errorf("steering payload is nil")
	}

	vector := payload.DenseVector()
	if len(vector) == 0 {
		return fmt.Errorf("steering vector is empty")
	}

	// Apply gain to vector (create a temporary scaled copy)
	scaledVec := getSteeringBuffer(len(vector))
	defer putSteeringBuffer(scaledVec)
	for i, v := range vector {
		scaledVec[i] = v * gain
	}

	// Convert to C array
	cVec := (*C.float)(unsafe.Pointer(&scaledVec[0]))
	cLen := C.size_t(len(scaledVec))
	cEmbd := C.int32_t(len(scaledVec)) // n_embd = vector dimension
	cStart := C.int32_t(layerStart)
	cEnd := C.int32_t(layerEnd)

	log.Printf("[STEER] Applying steering vector: n_embd=%d layer_start=%d layer_end=%d gain=%.3f",
		len(scaledVec), layerStart, layerEnd, gain)

	// Call llama.cpp's official control vector API
	// This integrates seamlessly with the existing build_cvec() mechanism
	ret := C.llama_apply_adapter_cvec(ctx, cVec, cLen, cEmbd, cStart, cEnd)

	if ret < 0 {
		return fmt.Errorf("llama_apply_adapter_cvec failed with code %d", ret)
	}

	log.Printf("[STEER] Successfully applied steering vector (affected_layers=%d)", ret)
	return nil
}

// RemoveSteeringVector removes control vectors by applying a zero vector.
// This effectively disables steering without requiring model reload.
func RemoveSteeringVector(ctx *C.struct_llama_context, nEmbd int, nLayers int32) error {
	if ctx == nil {
		return fmt.Errorf("llama context is nil")
	}

	// Apply zero vector to all layers
	zeroVec := getSteeringBuffer(nEmbd)
	defer putSteeringBuffer(zeroVec)
	clear(zeroVec)
	cVec := (*C.float)(unsafe.Pointer(&zeroVec[0]))
	cLen := C.size_t(len(zeroVec))
	cEmbd := C.int32_t(nEmbd)
	cStart := C.int32_t(0)
	cEnd := C.int32_t(nLayers - 1)

	log.Printf("[STEER] Removing steering vector (applying zero vector, n_layers=%d)", nLayers)

	ret := C.llama_apply_adapter_cvec(ctx, cVec, cLen, cEmbd, cStart, cEnd)
	if ret < 0 {
		return fmt.Errorf("llama_apply_adapter_cvec failed with code %d", ret)
	}

	log.Printf("[STEER] Successfully removed steering vector")
	return nil
}

func getSteeringBuffer(size int) []float32 {
	if size <= 0 {
		return nil
	}

	buf := steeringBufferPool.Get().([]float32)
	if cap(buf) < size {
		return make([]float32, size)
	}
	return buf[:size]
}

func putSteeringBuffer(buf []float32) {
	if buf == nil {
		return
	}
	steeringBufferPool.Put(buf[:0])
}
