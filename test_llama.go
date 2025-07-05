package main

import (
	"fmt"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
)

func main() {
	ctx, err := llmservice.Load("pfad/zum/model.bin", 0)
	if err != nil {
		panic(fmt.Errorf("konnte Modell nicht laden: %w", err))
	}
	defer llmservice.Free(ctx)

	fmt.Println("Fertig!")
}
