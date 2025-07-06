//go:build cgo

package main

import (
	"fmt"
	"log"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

func main() {
	ctx, err := llm_service.Load("models/ggml-model.bin", 512)
	if err != nil {
		log.Fatalf("load model: %v", err)
	}
	defer llm_service.Free(ctx)

	fmt.Println("Runner OK")
}
