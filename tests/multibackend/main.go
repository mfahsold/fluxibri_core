// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage multibackend

//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Multi-Backend Integration Test CLI
//
// This tool tests the multi-backend system with real backends and logs detailed output.
//
// Usage:
//   go run ./tests/multibackend/main.go --backend vllm --endpoint localhost:8000
//   go run ./tests/multibackend/main.go --heuristics

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backendselector"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/worker/backend_adapter"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

var (
	testHeuristics = flag.Bool("heuristics", false, "Test backend selection heuristics")
	backendType    = flag.String("backend", "vllm", "Backend type (vllm, llama.cpp)")
	endpoint       = flag.String("endpoint", "localhost:8000", "Backend endpoint")
	prompt         = flag.String("prompt", "What is 2+2?", "Test prompt")
	verbose        = flag.Bool("verbose", true, "Verbose logging")
)

func main() {
	flag.Parse()

	fmt.Println("╔════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║         Multi-Backend Integration Test                                    ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Load configuration
	if err := config.LoadAll(); err != nil {
		fmt.Printf("⚠️  Warning: Failed to load .env: %v\n", err)
	}

	// Load backend registry
	if err := config.LoadAndSetBackendConfig(); err != nil {
		fmt.Printf("⚠️  Warning: Failed to load backend config: %v\n", err)
	}

	if *testHeuristics {
		testSelectionHeuristics()
		return
	}

	testBackendGeneration()
}

func testSelectionHeuristics() {
	fmt.Println("🧪 Testing Backend Selection Heuristics")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	registry := config.GetBackendRegistry()
	if registry == nil || len(registry.Backends) == 0 {
		fmt.Println("❌ Backend registry not loaded. Set BACKEND_CONFIG_PATH and run again.")
		os.Exit(1)
	}

	selector, err := backendselector.New(registry)
	if err != nil {
		fmt.Printf("❌ Failed to create selector: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Loaded %d backends from registry\n", len(registry.Backends))
	for _, backend := range registry.Backends {
		fmt.Printf("   - %s: %s (%s, %s)\n", backend.Name, backend.Type, backend.Hardware, backend.EnergyProfile)
	}
	fmt.Println()

	testCases := []struct {
		name      string
		query     string
		expectGPU bool
		reason    string
	}{
		{
			name:      "Short simple query",
			query:     "Hi",
			expectGPU: false,
			reason:    "Short query (<100 chars) → CPU",
		},
		{
			name:      "Factual query",
			query:     "What is the capital of France?",
			expectGPU: false,
			reason:    "Factual query without complex keywords → CPU",
		},
		{
			name:      "Long query",
			query:     strings.Repeat("This is a long query that exceeds 500 characters. ", 12),
			expectGPU: true,
			reason:    "Long query (>500 chars) → GPU",
		},
		{
			name:      "Explain keyword",
			query:     "Explain how quantum computing works",
			expectGPU: true,
			reason:    "Contains 'explain' keyword → GPU",
		},
		{
			name:      "Code keyword",
			query:     "Write code to sort an array",
			expectGPU: true,
			reason:    "Contains 'code' keyword → GPU",
		},
	}

	passCount := 0
	for _, tc := range testCases {
		job := &pb.QueryRequest{
			QueryText: tc.query,
			SessionId: fmt.Sprintf("test-%d", time.Now().UnixNano()),
		}

		backend, err := selector.SelectBackend(job)
		if err != nil {
			fmt.Printf("❌ %s: Selection failed: %v\n", tc.name, err)
			continue
		}

		isGPU := strings.Contains(strings.ToLower(backend.Hardware), "gpu")
		result := "✅ PASS"
		if tc.expectGPU && !isGPU {
			result = "❌ FAIL"
		} else if !tc.expectGPU && isGPU {
			result = "⚠️  UNEXPECTED (but OK)"
		} else {
			passCount++
		}

		fmt.Printf("%s %s\n", result, tc.name)
		fmt.Printf("   Query: %s\n", truncate(tc.query, 60))
		fmt.Printf("   Logic: %s\n", tc.reason)
		fmt.Printf("   Selected: %s (%s)\n", backend.Name, backend.Hardware)
		fmt.Printf("   Expected GPU: %v, Got GPU: %v\n", tc.expectGPU, isGPU)
		fmt.Println()
	}

	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("📊 Results: %d/%d tests passed\n", passCount, len(testCases))
	fmt.Println()
}

func testBackendGeneration() {
	ctx := context.Background()

	fmt.Printf("🧪 Testing Backend: %s\n", *backendType)
	fmt.Printf("📍 Endpoint: %s\n", *endpoint)
	fmt.Printf("📋 Prompt: %s\n", *prompt)
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	// Step 1: Create adapter
	fmt.Println("🏭 Step 1: Creating adapter...")
	config := backend_adapter.BackendConfig{
		Type:           *backendType,
		Endpoint:       *endpoint,
		Model:          "meta-llama/Llama-3-8B-Instruct",
		MaxTokens:      8192,
		TimeoutSeconds: 60,
	}

	adapter, err := backend_adapter.DefaultFactory.CreateAdapter(config)
	if err != nil {
		fmt.Printf("❌ Failed to create adapter: %v\n", err)
		os.Exit(1)
	}
	defer adapter.Close()
	fmt.Printf("✅ Created %s adapter\n\n", adapter.Type())

	// Step 2: Initialize
	fmt.Println("🔌 Step 2: Initializing adapter...")
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	err = adapter.Initialize(initCtx, config)
	if err != nil {
		fmt.Printf("❌ Initialization failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ Adapter initialized\n\n")

	// Step 3: Health check
	fmt.Println("🏥 Step 3: Health check...")
	healthCtx, healthCancel := context.WithTimeout(ctx, 5*time.Second)
	defer healthCancel()

	err = adapter.Health(healthCtx)
	if err != nil {
		fmt.Printf("❌ Health check failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ Backend is healthy\n\n")

	// Step 4: Generation
	fmt.Println("⚡ Step 4: Generating response...")
	genCtx, genCancel := context.WithTimeout(ctx, 60*time.Second)
	defer genCancel()

	req := backend_adapter.GenerateRequest{
		Prompt:      *prompt,
		MaxTokens:   100,
		Temperature: 0.7,
	}

	startTime := time.Now()
	resp, err := adapter.Generate(genCtx, req)
	duration := time.Since(startTime)

	if err != nil {
		fmt.Printf("❌ Generation failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Generation completed in %v\n", duration)
	fmt.Printf("   Tokens: %d\n", resp.GeneratedTokens)
	fmt.Printf("   Throughput: %.2f tokens/sec\n", float64(resp.GeneratedTokens)/duration.Seconds())
	fmt.Println()

	// Step 5: Display output
	fmt.Println("📝 Step 5: Generated Output")
	fmt.Println(strings.Repeat("-", 80))
	fmt.Println(resp.Text)
	fmt.Println(strings.Repeat("-", 80))
	fmt.Println()

	// Step 6: Metrics
	fmt.Println("📊 Step 6: Backend Metrics")
	metricsCtx, metricsCancel := context.WithTimeout(ctx, 5*time.Second)
	defer metricsCancel()

	metrics, err := adapter.GetMetrics(metricsCtx)
	if err != nil {
		fmt.Printf("⚠️  Metrics not available: %v\n", err)
	} else {
		fmt.Printf("✅ Metrics collected:\n")
		fmt.Printf("   Active Requests: %d\n", metrics.ActiveRequests)
		fmt.Printf("   Queued Requests: %d\n", metrics.QueuedRequests)
		fmt.Printf("   Total Requests: %d\n", metrics.TotalRequests)
		if metrics.AvgLatencyMS > 0 {
			fmt.Printf("   Avg Latency: %.2fms\n", metrics.AvgLatencyMS)
		}
		if metrics.TokensPerSec > 0 {
			fmt.Printf("   Throughput: %.2f tokens/sec\n", metrics.TokensPerSec)
		}
	}
	fmt.Println()

	fmt.Println("╔════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                        TEST PASSED ✅                                      ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════════════════╝")
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
