package main

import (
	"fmt"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
)

func main() {
	ctx, err := llmservice.Load("models/ggml-model.bin", 0)
	if err != nil {
		panic(fmt.Errorf("load model: %w", err))
	}
	defer llmservice.Free(ctx)

	fmt.Println("Context initialised")
}
