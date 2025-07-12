//go:build !cgo

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/logging"
)

func RunE() error {
	return fmt.Errorf("menu requires cgo; build with CGO_ENABLED=1")
}

func main() {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		fmt.Fprintf(os.Stderr, "init logger: %v\n", err)
		os.Exit(1)
	}
	defer logging.Logger.Sync()

	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
