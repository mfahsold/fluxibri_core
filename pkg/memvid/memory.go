// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"context"
	"math"
)

type MemorySnippet struct {
	Content string
	Score   float32
}

type LongTermMemory interface {
	Query(ctx context.Context, input string) ([]MemorySnippet, error)
}

func similarity(q, t string) float32 {
	qa := textVec(q)
	ta := textVec(t)
	var dot, na, nb float64
	for i := range qa {
		dot += qa[i] * ta[i]
		na += qa[i] * qa[i]
		nb += ta[i] * ta[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}

// Query wraps Search and attaches a rough similarity score.
func (s *Store) Query(ctx context.Context, input string) ([]MemorySnippet, error) {
	texts := s.Search(input, 5)
	res := make([]MemorySnippet, len(texts))
	for i, t := range texts {
		res[i] = MemorySnippet{Content: t, Score: similarity(input, t)}
	}
	return res, nil
}
