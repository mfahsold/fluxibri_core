//go:build cgo && llama

package main

import (
	"testing"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

func TestLoadAndFree(t *testing.T) {
	ctx, err := llm_service.Load("models/ggml-model.bin", 128)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	llm_service.Free(ctx)
}
