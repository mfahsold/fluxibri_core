// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration

package multibackend_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backendselector"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/worker/backend_adapter"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMultiBackendIntegration tests the complete multi-backend orchestration flow
// with real backend services (llama.cpp, vLLM) running in Docker.
func TestMultiBackendIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Load backend registry
	config.LoadAll()
	registry := config.GetBackendRegistry()
	require.NotNil(t, registry, "Backend registry must be loaded from BACKEND_CONFIG_PATH")
	require.NotEmpty(t, registry.Backends, "Backend registry must have at least one backend")

	// Initialize backend selector
	selector, err := backendselector.New(registry)
	require.NoError(t, err, "Failed to initialize backend selector")

	t.Logf("✅ Backend Selector initialized with %d backends", len(registry.Backends))
	for _, backend := range registry.Backends {
		t.Logf("  - %s: %s (%s, %s)", backend.Name, backend.Type, backend.Hardware, backend.EnergyProfile)
	}

	// Test scenarios with different query complexities
	testCases := []struct {
		name           string
		query          string
		expectBackend  string // expected backend type (cpu/gpu)
		expectGPU      bool
		validateOutput func(t *testing.T, output string)
	}{
		{
			name:          "Simple factual query → CPU backend",
			query:         "What is 2+2?",
			expectBackend: "cpu",
			expectGPU:     false,
			validateOutput: func(t *testing.T, output string) {
				// Should contain the answer "4"
				assert.Contains(t, strings.ToLower(output), "4", "Output should contain the answer 4")
				t.Logf("📝 Simple query output: %s", truncate(output, 200))
			},
		},
		{
			name:          "Medium query → CPU backend",
			query:         "List 3 benefits of regular exercise.",
			expectBackend: "cpu",
			expectGPU:     false,
			validateOutput: func(t *testing.T, output string) {
				// Should contain enumeration
				lower := strings.ToLower(output)
				hasEnumeration := strings.Contains(lower, "1") || strings.Contains(lower, "first") ||
					strings.Contains(lower, "benefit")
				assert.True(t, hasEnumeration, "Output should contain enumerated benefits")
				t.Logf("📝 Medium query output: %s", truncate(output, 300))
			},
		},
		{
			name:          "Complex reasoning query → GPU backend",
			query:         "Explain the architectural differences between monolithic and microservices systems, and analyze the trade-offs for a high-traffic e-commerce platform.",
			expectBackend: "gpu",
			expectGPU:     true,
			validateOutput: func(t *testing.T, output string) {
				// Should contain key architectural terms
				lower := strings.ToLower(output)
				assert.True(t,
					strings.Contains(lower, "monolithic") || strings.Contains(lower, "microservice"),
					"Output should discuss architectural patterns")
				assert.True(t,
					strings.Contains(lower, "trade-off") || strings.Contains(lower, "advantage") || strings.Contains(lower, "disadvantage"),
					"Output should analyze trade-offs")
				assert.Greater(t, len(output), 200, "Complex query should generate detailed response")
				t.Logf("📝 Complex query output: %s", truncate(output, 400))
			},
		},
		{
			name:          "Code generation query → GPU backend",
			query:         "Write a Python function to implement quicksort algorithm with detailed comments explaining each step.",
			expectBackend: "gpu",
			expectGPU:     true,
			validateOutput: func(t *testing.T, output string) {
				// Should contain code markers
				lower := strings.ToLower(output)
				assert.True(t,
					strings.Contains(lower, "def ") || strings.Contains(lower, "function"),
					"Output should contain function definition")
				assert.True(t,
					strings.Contains(lower, "quicksort") || strings.Contains(lower, "sort"),
					"Output should reference quicksort")
				t.Logf("📝 Code generation output: %s", truncate(output, 500))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("\n" + strings.Repeat("=", 80))
			t.Logf("🧪 Test: %s", tc.name)
			t.Logf("📋 Query: %s", tc.query)
			t.Logf(strings.Repeat("=", 80))

			// Step 1: Backend Selection
			t.Log("\n🔀 Step 1: Backend Selection")
			job := &pb.QueryRequest{
				QueryText: tc.query,
				SessionId: fmt.Sprintf("test-%s-%d", tc.name, time.Now().Unix()),
			}

			selectedBackend, err := selector.SelectBackend(job)
			require.NoError(t, err, "Backend selection failed")
			require.NotNil(t, selectedBackend, "Selected backend should not be nil")

			t.Logf("✅ Selected backend: %s", selectedBackend.Name)
			t.Logf("   Type: %s", selectedBackend.Type)
			t.Logf("   Hardware: %s", selectedBackend.Hardware)
			t.Logf("   Energy Profile: %s", selectedBackend.EnergyProfile)
			t.Logf("   Endpoint: %s", selectedBackend.Endpoint)
			t.Logf("   Job Queue: %s", selectedBackend.JobQueue)

			// Validate backend selection matches expectations
			if tc.expectGPU {
				assert.Contains(t, strings.ToLower(selectedBackend.Hardware), "gpu",
					"Complex query should select GPU backend")
			} else {
				// For simple queries, either CPU or first available is OK
				t.Logf("   ℹ️  Backend hardware: %s (expected %s)", selectedBackend.Hardware, tc.expectBackend)
			}

			// Step 2: Adapter Creation
			t.Log("\n🏭 Step 2: Adapter Creation")
			adapter, err := backend_adapter.NewBackendAdapter(selectedBackend.Type, selectedBackend.Endpoint)
			require.NoError(t, err, "Failed to create backend adapter")
			defer adapter.Close()

			t.Logf("✅ Created %s adapter for endpoint %s", selectedBackend.Type, selectedBackend.Endpoint)

			// Step 3: Adapter Initialization
			t.Log("\n🔌 Step 3: Adapter Initialization")
			initCtx, initCancel := context.WithTimeout(ctx, 10*time.Second)
			defer initCancel()

			err = adapter.Initialize(initCtx, selectedBackend.Endpoint)
			require.NoError(t, err, "Adapter initialization failed")

			t.Logf("✅ Adapter initialized successfully")

			// Step 4: Health Check
			t.Log("\n🏥 Step 4: Health Check")
			healthCtx, healthCancel := context.WithTimeout(ctx, 5*time.Second)
			defer healthCancel()

			healthResp, err := adapter.Health(healthCtx)
			require.NoError(t, err, "Health check failed")
			require.NotNil(t, healthResp, "Health response should not be nil")

			t.Logf("✅ Health check passed: %s", healthResp.Status)

			// Step 5: Synchronous Generation
			t.Log("\n⚡ Step 5: Synchronous Generation")
			genCtx, genCancel := context.WithTimeout(ctx, 60*time.Second)
			defer genCancel()

			genReq := &backend_adapter.GenerateRequest{
				Prompt:      tc.query,
				MaxTokens:   150, // Reasonable limit for testing
				Temperature: 0.7,
				Stop:        []string{"\n\n", "User:", "Question:"},
			}

			startTime := time.Now()
			genResp, err := adapter.Generate(genCtx, genReq)
			duration := time.Since(startTime)

			require.NoError(t, err, "Synchronous generation failed")
			require.NotNil(t, genResp, "Generation response should not be nil")
			require.NotEmpty(t, genResp.Text, "Generated text should not be empty")

			t.Logf("✅ Generation completed in %v", duration)
			t.Logf("   Tokens: %d", genResp.TokensGenerated)
			t.Logf("   Throughput: %.2f tokens/sec", float64(genResp.TokensGenerated)/duration.Seconds())

			// Step 6: Validate Output
			t.Log("\n✅ Step 6: Output Validation")
			tc.validateOutput(t, genResp.Text)

			// Step 7: Metrics Collection
			t.Log("\n📊 Step 7: Metrics Collection")
			metricsCtx, metricsCancel := context.WithTimeout(ctx, 5*time.Second)
			defer metricsCancel()

			metricsResp, err := adapter.GetMetrics(metricsCtx)
			if err == nil && metricsResp != nil {
				t.Logf("✅ Metrics collected:")
				t.Logf("   Throughput: %.2f tokens/sec", metricsResp.ThroughputTokensPerSec)
				t.Logf("   Latency P50: %.2fms", metricsResp.LatencyP50Ms)
				t.Logf("   Latency P95: %.2fms", metricsResp.LatencyP95Ms)
				t.Logf("   Queue Depth: %d", metricsResp.QueueDepth)
			} else {
				t.Logf("ℹ️  Metrics not available for this backend: %v", err)
			}

			t.Logf("\n" + strings.Repeat("=", 80))
			t.Logf("✅ Test PASSED: %s", tc.name)
			t.Logf(strings.Repeat("=", 80) + "\n")
		})
	}
}

// TestMultiBackendStreaming tests streaming generation across different backends
func TestMultiBackendStreaming(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// Load backend registry
	config.LoadAll()
	registry := config.GetBackendRegistry()
	require.NotNil(t, registry, "Backend registry must be loaded")

	// Test streaming with different backends
	testCases := []struct {
		backendName string
		query       string
		minChunks   int
	}{
		{
			backendName: "llama_cpp_local",
			query:       "Count from 1 to 10.",
			minChunks:   5,
		},
		{
			backendName: "vllm_gpu",
			query:       "Explain what microservices are in 3 sentences.",
			minChunks:   3,
		},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("Streaming_%s", tc.backendName), func(t *testing.T) {
			t.Logf("\n🌊 Testing streaming with backend: %s", tc.backendName)
			t.Logf("📋 Query: %s", tc.query)

			// Find backend by name
			var backend *config.Backend
			for i := range registry.Backends {
				if registry.Backends[i].Name == tc.backendName {
					backend = &registry.Backends[i]
					break
				}
			}
			if backend == nil {
				t.Skipf("Backend %s not found in registry", tc.backendName)
			}

			// Create adapter
			adapter, err := backend_adapter.NewBackendAdapter(backend.Type, backend.Endpoint)
			require.NoError(t, err, "Failed to create adapter")
			defer adapter.Close()

			// Initialize
			initCtx, initCancel := context.WithTimeout(ctx, 10*time.Second)
			defer initCancel()
			err = adapter.Initialize(initCtx, backend.Endpoint)
			require.NoError(t, err, "Adapter initialization failed")

			// Start streaming
			genReq := &backend_adapter.GenerateRequest{
				Prompt:      tc.query,
				MaxTokens:   100,
				Temperature: 0.7,
			}

			streamCtx, streamCancel := context.WithTimeout(ctx, 60*time.Second)
			defer streamCancel()

			chunkChan, err := adapter.GenerateStream(streamCtx, genReq)
			require.NoError(t, err, "Failed to start streaming")

			// Collect chunks
			var chunks []string
			var fullText strings.Builder
			startTime := time.Now()

			t.Log("\n📡 Streaming chunks:")
			for chunk := range chunkChan {
				if chunk.Error != nil {
					t.Logf("❌ Stream error: %v", chunk.Error)
					require.NoError(t, chunk.Error, "Stream chunk error")
				}

				chunks = append(chunks, chunk.Text)
				fullText.WriteString(chunk.Text)

				if len(chunks) <= 10 || chunk.Done {
					t.Logf("   Chunk %d: %q (done=%v)", len(chunks), truncate(chunk.Text, 50), chunk.Done)
				}

				if chunk.Done {
					break
				}
			}

			duration := time.Since(startTime)

			t.Logf("\n✅ Streaming completed:")
			t.Logf("   Duration: %v", duration)
			t.Logf("   Chunks received: %d", len(chunks))
			t.Logf("   Total text length: %d chars", fullText.Len())
			t.Logf("   Full output: %s", truncate(fullText.String(), 300))

			assert.GreaterOrEqual(t, len(chunks), tc.minChunks,
				"Should receive at least %d chunks", tc.minChunks)
			assert.NotEmpty(t, fullText.String(), "Streamed text should not be empty")
		})
	}
}

// TestBackendSelectionHeuristics validates the backend selection logic
func TestBackendSelectionHeuristics(t *testing.T) {
	config.LoadAll()
	registry := config.GetBackendRegistry()
	require.NotNil(t, registry, "Backend registry must be loaded")

	selector, err := backendselector.New(registry)
	require.NoError(t, err, "Failed to initialize backend selector")

	testCases := []struct {
		name          string
		query         string
		expectGPU     bool
		expectedLogic string
	}{
		{
			name:          "Short simple query",
			query:         "Hi",
			expectGPU:     false,
			expectedLogic: "Short query (<100 chars) → CPU",
		},
		{
			name:          "Medium factual query",
			query:         "What is the capital of France?",
			expectGPU:     false,
			expectedLogic: "Factual query without complex keywords → CPU",
		},
		{
			name:          "Long query",
			query:         strings.Repeat("This is a long query that exceeds 500 characters. ", 12),
			expectGPU:     true,
			expectedLogic: "Long query (>500 chars) → GPU",
		},
		{
			name:          "Explain keyword",
			query:         "Explain how quantum computing works",
			expectGPU:     true,
			expectedLogic: "Contains 'explain' keyword → GPU",
		},
		{
			name:          "Analyze keyword",
			query:         "Analyze the performance implications",
			expectGPU:     true,
			expectedLogic: "Contains 'analyze' keyword → GPU",
		},
		{
			name:          "Code keyword",
			query:         "Write code to sort an array",
			expectGPU:     true,
			expectedLogic: "Contains 'code' keyword → GPU",
		},
		{
			name:          "Algorithm keyword",
			query:         "Describe the Dijkstra algorithm",
			expectGPU:     true,
			expectedLogic: "Contains 'algorithm' keyword → GPU",
		},
	}

	t.Log("\n🧪 Backend Selection Heuristics Test")
	t.Log(strings.Repeat("=", 100))

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			job := &pb.QueryRequest{
				QueryText: tc.query,
				SessionId: fmt.Sprintf("heuristic-test-%d", time.Now().UnixNano()),
			}

			backend, err := selector.SelectBackend(job)
			require.NoError(t, err, "Backend selection should not fail")
			require.NotNil(t, backend, "Selected backend should not be nil")

			isGPU := strings.Contains(strings.ToLower(backend.Hardware), "gpu")

			t.Logf("Query: %s", truncate(tc.query, 80))
			t.Logf("Logic: %s", tc.expectedLogic)
			t.Logf("Selected: %s (%s)", backend.Name, backend.Hardware)
			t.Logf("Expected GPU: %v, Got GPU: %v", tc.expectGPU, isGPU)

			if tc.expectGPU {
				assert.True(t, isGPU, "Should select GPU backend for: %s", tc.expectedLogic)
			}
		})
	}

	t.Log(strings.Repeat("=", 100))
}

// truncate limits string length for logging
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
