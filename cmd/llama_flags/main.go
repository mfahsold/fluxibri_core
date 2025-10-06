// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func RunE() error {
	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		return err
	}

	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	pcDir := filepath.Join("third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	absPC, err := filepath.Abs(pcDir)
	if err != nil {
		return err
	}
	pcLine := ""
	if fi, err := os.Stat(pcDir); err == nil && fi.IsDir() {
		pcLine = fmt.Sprintf("export PKG_CONFIG_PATH=\"%s${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\"\n", absPC)
	}

	buildDir := filepath.Join("third_party", "llama.cpp", "build", arch)
	// Order mirrors setup_llama_cpp.sh and resolves ggml registration symbols
	// Base libraries (always required)
	libs := []string{"libllama.a", "libggml.a", "libggml-cpu.a", "libggml-base.a"}

	// Optional backend libraries - auto-detect and add if present
	optionalBackends := []string{"libggml-vulkan.a", "libggml-opencl.a"}
	for _, backend := range optionalBackends {
		if _, err := os.Stat(filepath.Join(buildDir, backend)); err == nil {
			libs = append(libs, backend)
		}
	}

	// Validate that required libraries exist
	for _, name := range libs {
		if _, err := os.Stat(filepath.Join(buildDir, name)); err != nil {
			fmt.Fprintf(os.Stderr, "warning: %s missing\n", filepath.Join(buildDir, name))
		}
	}

	fmt.Printf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	fmt.Println("export CGO_LDFLAGS_ALLOW=\"-fopenmp|-flto(=.+)?\"")
	if pcLine != "" {
		fmt.Print(pcLine)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
