package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/modelupdate"
)

func main() {
	models, err := modelupdate.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(models) == 0 {
		fmt.Fprintln(os.Stderr, "no models configured")
		os.Exit(1)
	}
	verify := os.Getenv("VERIFY_MODEL_HEADER") == "1"
	status := modelupdate.UpdateAll(models, os.Getenv("MODEL_REGISTRY"), verify)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(status)
}
