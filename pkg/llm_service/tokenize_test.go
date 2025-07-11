package llm_service

import (
	"fmt"
	"sync"
	"testing"
)

func TestTokenizeConcurrent(t *testing.T) {
	tokenMu.Lock()
	tokenToID = map[string]int64{}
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
