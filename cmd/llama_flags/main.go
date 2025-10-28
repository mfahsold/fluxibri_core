// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "llama_flags: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cflags, ldflags, err := config.LlamaFlags()
	if err != nil {
		// Fall back to manual construction so callers still get useful output
		cflags, ldflags = config.LlamaFlagsManual()
	}

	lines := []string{
		fmt.Sprintf("export CGO_CFLAGS=\"%s\"", cflags),
		fmt.Sprintf("export CGO_CXXFLAGS=\"%s\"", cflags),
		fmt.Sprintf("export CGO_LDFLAGS=\"%s\"", ldflags),
		"export CGO_LDFLAGS_ALLOW=\"-fopenmp|-flto(=.+)?\"",
	}

	for _, pcLine := range pkgConfigExports() {
		lines = append(lines, pcLine)
	}

	fmt.Println(strings.Join(lines, "\n"))
	return nil
}

func pkgConfigExports() []string {
	root := config.RepoRoot()
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}

	var exports []string
	candidates := []string{
		filepath.Join(root, "third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig"),
		filepath.Join(root, "third_party", "bitnet", "build", arch, "install", "lib", "pkgconfig"),
	}

	seen := make(map[string]struct{})
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		stat, err := os.Stat(dir)
		if err != nil || !stat.IsDir() {
			continue
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if _, ok := seen[absDir]; ok {
			continue
		}
		seen[absDir] = struct{}{}
		export := fmt.Sprintf("export PKG_CONFIG_PATH=\"%s${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\"", absDir)
		exports = append(exports, export)
	}

	return exports
}
