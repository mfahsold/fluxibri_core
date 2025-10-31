// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage testqwenwrapper

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera/qwenexec"
)

func main() {
	fmt.Println("=== Fluxibri AXERA Qwen Binary Wrapper Test ===")
	fmt.Println()

	// Find model path
	modelPath := "models/axera/qwen3-0.6b"
	if _, err := os.Stat(modelPath); os.IsNotExist(err) {
		modelPath = "Qwen3-0.6B"
	}

	// Create runner
	fmt.Println("[1/3] Creating Qwen runner...")
	runner, err := qwenexec.NewRunner(modelPath)
	if err != nil {
		log.Fatalf("Failed to create runner: %v", err)
	}
	fmt.Println("✅ Runner created")

	// Start
	fmt.Println("\n[2/3] Starting Qwen binary and tokenizer...")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := runner.Start(ctx); err != nil {
		log.Fatalf("Failed to start: %v", err)
	}
	defer runner.Stop()
	fmt.Println("✅ Qwen binary and tokenizer running")

	// Generate
	fmt.Println("\n[3/3] Testing inference...")
	prompt := "Write a short poem about AI."
	fmt.Printf("Prompt: %s\n\n", prompt)

	response, err := runner.Generate(ctx, prompt)
	if err != nil {
		log.Fatalf("Generation failed: %v", err)
	}

	fmt.Println("Response:")
	fmt.Println(response)
	fmt.Println("\n" + "==================================================")
	fmt.Println("✅ Test completed successfully!")
	fmt.Println("==================================================")
}
