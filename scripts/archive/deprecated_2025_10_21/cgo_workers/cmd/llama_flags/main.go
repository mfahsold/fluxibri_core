//go:build ignore
//go:build ignore
//go:build ignore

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

// RunE generates the CGO flag environment variables.
// It now prioritizes using pkg-config for robustness.
func RunE() error {
	// config.LlamaFlags now uses pkg-config internally.
	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		// Fallback to manual generation if pkg-config fails, logging the error.
		fmt.Fprintf(os.Stderr, "warning: pkg-config failed, falling back to manual flag generation: %v\n", err)
		cflags, ldflags = config.LlamaFlagsManual()
	}

	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}

	// Point to the canonical location of the pkg-config file.
	pcDir := filepath.Join("third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	absPC, err := filepath.Abs(pcDir)
	if err != nil {
		return fmt.Errorf("could not get absolute path for pkg-config directory: %w", err)
	}

	pcLine := ""
	if fi, err := os.Stat(absPC); err == nil && fi.IsDir() {
		pcLine = fmt.Sprintf("export PKG_CONFIG_PATH=\"%s${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\"\n", absPC)
	}

	// Print the generated flags for sourcing into the environment.
	fmt.Printf("export CGO_CFLAGS=\"%s\"\n", cflags)
	fmt.Printf("export CGO_CXXFLAGS=\"%s\"\n", cflags) // CXXFLAGS should generally match CFLAGS
	fmt.Printf("export CGO_LDFLAGS=\"%s\"\n", ldflags)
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
