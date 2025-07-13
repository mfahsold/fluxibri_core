package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/mfahsold/llm_local/pkg/config"
)

func RunE() error {
	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		return err
	}

	buildDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	libs := []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"}
	for _, name := range libs {
		if _, err := os.Stat(filepath.Join(buildDir, name)); err != nil {
			fmt.Fprintf(os.Stderr, "warning: %s missing\n", filepath.Join(buildDir, name))
		}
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
