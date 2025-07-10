//go:build cgo

package main

import (
	"fmt"
	"log"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

func RunE() error {
	ctx, err := llm_service.Load("models/ggml-model.bin", 512)
	if err != nil {
		return fmt.Errorf("load model: %w", err)
	}
	defer llm_service.Free(ctx)

	fmt.Println("Runner OK")
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
