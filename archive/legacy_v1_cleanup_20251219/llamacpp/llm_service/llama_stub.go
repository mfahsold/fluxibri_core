// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo || !llama

package llm_service

import (
	"context"
	"fmt"
)

type llamaService struct{}

var _ Service = (*llamaService)(nil)

// NewLLama reports that the llama.cpp backend is unavailable when the project
// was built without CGO support.
func NewLLama(string) (Service, error) {
	return nil, fmt.Errorf("llama backend requires cgo")
}

// Generate always fails in the stub build.
func (l *llamaService) Generate(context.Context, string, GenerateOptions, func(string) bool) error {
	return fmt.Errorf("llama backend unavailable")
}

// Embed likewise does nothing.
func (l *llamaService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("llama backend unavailable")
}

func (l *llamaService) Close() error                  { return fmt.Errorf("llama backend unavailable") }
func (l *llamaService) GetLastMetrics() *TokenMetrics { return nil }
