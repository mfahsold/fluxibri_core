package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/modelupdate"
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

	models, err := modelupdate.Load()
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return fmt.Errorf("no models configured")
	}
	verify := os.Getenv("VERIFY_MODEL_HEADER") == "1"
	status := modelupdate.UpdateAll(models, os.Getenv("MODEL_REGISTRY"), verify)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(status)
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
