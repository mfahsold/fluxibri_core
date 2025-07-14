package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/config"
)

func RunE(ctx context.Context) error {
	return config.CheckPrerequisites(ctx)
}

func main() {
	if err := RunE(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
