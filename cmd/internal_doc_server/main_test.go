package main

import (
	"testing"

	"github.com/mfahsold/llm_local/pkg/docs"
)

func BenchmarkLoadContent(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, _, _, err := docs.LoadContent("../../docs_index.json", "../../docs/nav_order.yml"); err != nil {
			b.Fatal(err)
		}
	}
}
