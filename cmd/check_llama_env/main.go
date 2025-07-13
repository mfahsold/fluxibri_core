package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/config"
)

func RunE() error {
	return config.CheckLlamaEnv()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
