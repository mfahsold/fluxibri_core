// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && llama

package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	ctx, _, err := llm_service.Load("models/ggml-model.bin", 512)
	if err != nil {
		return fmt.Errorf("load model: %w", err)
	}
	defer llm_service.Free(ctx)

	fmt.Println("Runner OK")
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
