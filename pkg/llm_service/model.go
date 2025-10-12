// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build llama && cgo

package llm_service

/*
#include "stdint.h"
*/
import "C"

// Model abstracts the llama context so it can be reused by multiple services.
type Model struct {
	ctx       *C.struct_llama_context
	batchSize int32
}

// NewModel loads the GGUF weights at path with the given context length.
func NewModel(path string, nCtx int32) (*Model, error) {
	ctx, batchSize, err := Load(path, nCtx)
	if err != nil {
		return nil, err
	}
	return &Model{ctx: ctx, batchSize: batchSize}, nil
}

// Close releases all resources held by the model.
func (m *Model) Close() {
	Free(m.ctx)
	m.ctx = nil
	m.batchSize = 0
}

// BatchSize reports the configured llama.cpp batch size for this model.
func (m *Model) BatchSize() int32 {
	if m == nil {
		return 0
	}
	return m.batchSize
}
