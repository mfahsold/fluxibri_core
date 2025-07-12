package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/config"
)

func RunE() error {
	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		return err
	}
	fmt.Printf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
