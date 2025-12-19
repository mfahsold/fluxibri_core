// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !onnx

package llm_service

import (
	"hash/fnv"
	"strings"
	"sync"
)

var (
	tokenMu   sync.Mutex
	tokenToID = map[uint64]int64{}
	idToToken []string
)

func hashToken(w string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(w))
	return h.Sum64()
}

// tokenize maps each distinct word to a stable integer ID.
func tokenize(text string) []int64 {
	words := strings.Fields(text)
	ids := make([]int64, len(words))
	tokenMu.Lock()
	defer tokenMu.Unlock()
	for i, w := range words {
		h := hashToken(w)
		id, ok := tokenToID[h]
		if !ok {
			id = int64(len(idToToken))
			tokenToID[h] = id
			idToToken = append(idToToken, w)
		}
		ids[i] = id
	}
	return ids
}
