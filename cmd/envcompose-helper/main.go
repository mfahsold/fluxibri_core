// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/envcompose"
)

func main() {
	// Parse command-line flags for docker-compose interpolation variables
	registry := flag.String("registry", "localhost:5000", "Docker registry (e.g., localhost:5000, ghcr.io)")
	tag := flag.String("tag", "local", "Docker image tag (e.g., latest, v1.0.0, git-hash)")
	backend := flag.String("backend", "localai", "LLM backend (localai, llama.cpp, vllm, sglang)")
	warpEndpoint := flag.String("warp-endpoint", "", "Warp-Core embedding endpoint (optional)")
	help := flag.Bool("help", false, "Show help message")

	flag.Parse()

	if *help {
		fmt.Fprintf(os.Stderr, `Usage: envcompose-helper [options]

Generate deploy/compose/.env.compose with docker-compose YAML interpolation variables.

This is a DRY utility wrapper around pkg/envcompose (single source of truth).
Used by shell scripts (e.g., scripts/quickstart/prepare.sh) to generate .env.compose.

Options:
  -registry string
        Docker registry (default "localhost:5000")
  -tag string
        Docker image tag (default "local")
  -backend string
        LLM backend (default "localai")
  -warp-endpoint string
        Warp-Core embedding endpoint (optional)
  -help
        Show this help message

Example:
  # Generate with defaults
  envcompose-helper

  # Generate with custom registry and tag
  envcompose-helper -registry ghcr.io/mfahsold -tag v1.2.3

  # Generate with git commit hash
  envcompose-helper -tag $(git rev-parse --short HEAD)
`)
		os.Exit(0)
	}

	// Generate .env.compose using the shared DRY package
	if err := envcompose.Generate(envcompose.Config{
		Registry:          *registry,
		Tag:               *tag,
		FluxibriBackend:   *backend,
		WarpEmbedEndpoint: *warpEndpoint,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error: Failed to generate .env.compose: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Generated deploy/compose/.env.compose\n")
	fmt.Printf("   REGISTRY=%s\n", *registry)
	fmt.Printf("   TAG=%s\n", *tag)
	fmt.Printf("   FLUXIBRI_BACKEND=%s\n", *backend)
	os.Exit(0)
}
