// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage axeranativeintegrationtest

//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build axera_npu

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera"
	"github.com/mfahsold/fluxibri_core/pkg/axera/tokenizer"
)

func main() {
	fmt.Println("=== Fluxibri AXERA Native Integration Test ===")
	fmt.Println()

	// Step 1: Initialize AXCL Engine
	fmt.Println("[1/5] Initializing AXCL engine...")
	engine, err := axera.NewEngineController()
	if err != nil {
		log.Fatalf("Failed to initialize engine: %v", err)
	}
	defer func() {
		if err := engine.Shutdown(); err != nil {
			log.Printf("Warning: Engine shutdown error: %v", err)
		}
	}()
	fmt.Println("✅ AXCL engine initialized")

	// Step 2: Find model path
	fmt.Println("\n[2/5] Locating Qwen3-0.6B model...")
	modelDir := "models/axera/qwen3-0.6b"
	if _, err := os.Stat(modelDir); os.IsNotExist(err) {
		modelDir = "Qwen3-0.6B" // Fallback to original location
	}

	// Find first .axmodel file
	var axmodelPath string
	err = filepath.Walk(modelDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && filepath.Ext(path) == ".axmodel" {
			axmodelPath = path
			return filepath.SkipDir // Found one, stop searching
		}
		return nil
	})
	if err != nil || axmodelPath == "" {
		log.Fatalf("No .axmodel files found in %s", modelDir)
	}
	fmt.Printf("✅ Found model: %s\n", axmodelPath)

	// Step 3: Start tokenizer service
	fmt.Println("\n[3/5] Starting tokenizer service...")
	tokService := tokenizer.NewService(modelDir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := tokService.Start(ctx); err != nil {
		log.Fatalf("Failed to start tokenizer: %v", err)
	}
	defer tokService.Stop()
	fmt.Println("✅ Tokenizer service running")

	// Step 4: Load .axmodel onto NPU
	fmt.Println("\n[4/5] Loading .axmodel onto NPU...")
	handle, err := engine.LoadAxmodel(axmodelPath)
	if err != nil {
		log.Fatalf("Failed to load axmodel: %v", err)
	}
	defer engine.UnloadAxmodel(handle)
	fmt.Printf("✅ Model loaded (handle: 0x%x)\n", handle.Handle)

	// Step 5: Test tokenization
	fmt.Println("\n[5/5] Testing tokenization...")
	testPrompt := "Hello, how are you?"
	tokens, err := tokService.Tokenize(context.Background(), testPrompt, 0)
	if err != nil {
		log.Fatalf("Tokenization failed: %v", err)
	}
	fmt.Printf("✅ Tokenized '%s' -> %d tokens\n", testPrompt, len(tokens))
	fmt.Printf("   Tokens: %v\n", tokens[:min(10, len(tokens))])

	// Test detokenization
	detokenized, err := tokService.Detokenize(context.Background(), tokens, 0)
	if err != nil {
		log.Fatalf("Detokenization failed: %v", err)
	}
	fmt.Printf("✅ Detokenized -> '%s'\n", detokenized)

	separator := "=================================================="
	fmt.Println("\n" + separator)
	fmt.Println("✅ All integration tests passed!")
	fmt.Println("Native AXERA integration working correctly.")
	fmt.Println(separator)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
