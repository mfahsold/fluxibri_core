package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/config"
)

func main() {
	if err := config.LoadAll(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
