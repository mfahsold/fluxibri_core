// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !llama

package llm_service

/*
 */
import "C"

// DummyContext provides a stand-in type when the real llama context is
// unavailable.
type DummyContext = C.struct_llama_context

// Load does nothing and returns a nil context when llama support is disabled.
func Load(string, int32) (*C.struct_llama_context, int32, error) { return nil, 0, nil }

// Free likewise performs no action.
func Free(*C.struct_llama_context) {}

type Model struct {
	ctx       any
	batchSize int32
}

func NewModel(string, int32) (*Model, error) { return &Model{}, nil }

func (m *Model) Close() { m.ctx = nil }

func (m *Model) BatchSize() int32 { return m.batchSize }
