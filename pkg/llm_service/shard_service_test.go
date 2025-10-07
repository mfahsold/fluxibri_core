// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"testing"
)

// recordService records how often Generate and Embed were called.
type recordService struct{ gen, emb int }

func (r *recordService) Generate(_ context.Context, _ string, _ GenerateOptions, cb func(string) bool) error {
	r.gen++
	cb("x")
	return nil
}
func (r *recordService) Embed(string) ([]float64, error) { r.emb++; return []float64{1}, nil }
func (r *recordService) Close() error                    { return nil }
func (r *recordService) GetLastMetrics() *TokenMetrics   { return nil }

func TestShardServiceGenerate(t *testing.T) {
	a := &recordService{}
	b := &recordService{}
	s := NewShardService([]Service{a, b}).(*ShardService)
	if err := s.Generate(context.Background(), "hi", GenerateOptions{}, func(string) bool { return true }); err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if a.gen != 1 || b.gen != 1 {
		t.Fatalf("expected one call per shard, got %d and %d", a.gen, b.gen)
	}
}

func TestShardServiceEmbed(t *testing.T) {
	a := &recordService{}
	b := &recordService{}
	s := NewShardService([]Service{a, b}).(*ShardService)
	if _, err := s.Embed("hi"); err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if a.emb != 1 || b.emb != 0 {
		t.Fatalf("embed should use first shard, got %d and %d", a.emb, b.emb)
	}
}
