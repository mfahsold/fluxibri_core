//go:build !onnx

package llm_service

import (
	"strings"
	"sync"
)

var (
	tokenMu   sync.Mutex
	tokenToID = map[string]int64{}
	idToToken []string
)

// tokenize maps each distinct word to a stable integer ID.
func tokenize(text string) []int64 {
	words := strings.Fields(text)
	ids := make([]int64, len(words))
	tokenMu.Lock()
	defer tokenMu.Unlock()
	for i, w := range words {
		id, ok := tokenToID[w]
		if !ok {
			id = int64(len(idToToken))
			tokenToID[w] = id
			idToToken = append(idToToken, w)
		}
		ids[i] = id
	}
	return ids
}
