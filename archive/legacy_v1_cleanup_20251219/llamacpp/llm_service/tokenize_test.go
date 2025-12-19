// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"fmt"
	"sync"
	"testing"
)

func TestTokenizeConcurrent(t *testing.T) {
	tokenMu.Lock()
	tokenToID = map[uint64]int64{}
	idToToken = nil
	tokenMu.Unlock()

	var wg sync.WaitGroup
	texts := []string{"hello world", "fluxibri is fun", "hello fluxibri"}

	for i := 0; i < 20; i++ {
		for _, txt := range texts {
			wg.Add(1)
			go func(n int, s string) {
				defer wg.Done()
				_ = tokenize(fmt.Sprintf("%s %d", s, n))
			}(i, txt)
		}
	}
	wg.Wait()

	if len(tokenToID) == 0 || len(idToToken) == 0 {
		t.Fatal("token maps not populated")
	}
}

func TestTokenizeStable(t *testing.T) {
	tokenMu.Lock()
	tokenToID = map[uint64]int64{}
	idToToken = nil
	tokenMu.Unlock()

	first := tokenize("hello world hello")
	second := tokenize("hello world hello")
	if len(first) != len(second) {
		t.Fatalf("length mismatch: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("id mismatch at %d", i)
		}
	}

	if len(idToToken) != 2 {
		t.Fatalf("expected 2 unique tokens, got %d", len(idToToken))
	}
}
