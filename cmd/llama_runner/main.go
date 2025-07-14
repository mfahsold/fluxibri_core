//go:build cgo && llama

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/logging"
)

func RunE() error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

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
