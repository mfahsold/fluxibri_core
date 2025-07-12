package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/cliutils"
	"github.com/mfahsold/llm_local/pkg/logging"
)

func main() {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		fmt.Fprintln(os.Stderr, "init logger:", err)
		os.Exit(1)
	}
	defer logging.Logger.Sync()

	img, msg := cliutils.SelectLlamaImage()
	fmt.Fprintln(os.Stderr, msg)
	fmt.Print(img)
}
