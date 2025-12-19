// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx && cgo

// Package llm_service provides end-to-end tests for ONNX backend with real token generation.
package llm_service

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// loadTestONNXModel loads the trivial.onnx test model from testdata.
func loadTestONNXModel(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")

	data, err := os.ReadFile(b64Path)
	testutil.AssertNoError(t, err, "should read ONNX base64 data file")

	raw, err := base64.StdEncoding.DecodeString(string(data))
	testutil.AssertNoError(t, err, "should decode base64 ONNX data")

	tmpDir := t.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	err = os.WriteFile(modelPath, raw, 0o644)
	testutil.AssertNoError(t, err, "should write ONNX model to temp file")

	return modelPath
}

// TestONNXService_Generate_RealTokens tests end-to-end token generation with real ONNX model.
func TestONNXService_Generate_RealTokens(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Real ONNX Model")
	modelPath := loadTestONNXModel(t)
	logger.Success("Loaded test model from: %s", modelPath)
	logger.SectionEnd("Load Real ONNX Model")

	logger.SectionStart("Create ONNX Service")
	svc, err := NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "ONNX service creation")
	defer svc.Close()
	logger.Success("ONNX service created successfully")
	logger.SectionEnd("Create ONNX Service")

	logger.SectionStart("Generate Tokens with Real Inference")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	prompt := "hello world test"
	var generatedTokens []string
	tokenCount := 0
	maxTokens := 10

	startTime := time.Now()
	err = svc.Generate(ctx, prompt, GenerateOptions{MaxTokens: maxTokens}, func(token string) bool {
		tokenCount++
		generatedTokens = append(generatedTokens, token)
		logger.Step("Token %d: %q", tokenCount, token)

		// Stop after maxTokens
		return tokenCount < maxTokens
	})
	generationTime := time.Since(startTime)

	testutil.AssertNoError(t, err, "token generation should succeed")
	testutil.AssertTrue(t, tokenCount > 0, "should generate at least one token")
	testutil.AssertTrue(t, tokenCount <= maxTokens, "should not exceed max tokens")

	logger.Metric("tokens_generated", tokenCount, "count")
	logger.Metric("generation_time", generationTime.Milliseconds(), "ms")
	logger.Metric("tokens_per_second", float64(tokenCount)/generationTime.Seconds(), "tokens/s")

	logger.Success("Generated %d tokens in %v", tokenCount, generationTime)
	logger.Step("Full output: %q", strings.Join(generatedTokens, ""))
	logger.SectionEnd("Generate Tokens with Real Inference")

	logger.SectionStart("Validate Generated Output")
	// Basic sanity checks on generated tokens
	for i, token := range generatedTokens {
		testutil.AssertTrue(t, len(token) > 0, "token %d should not be empty", i)
		logger.Debug("Token %d validation: length=%d, content=%q", i, len(token), token)
	}
	logger.Success("All %d tokens validated", len(generatedTokens))
	logger.SectionEnd("Validate Generated Output")
}

// TestONNXService_Embed_RealModel tests embedding generation with real ONNX model.
func TestONNXService_Embed_RealModel(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Real ONNX Model")
	modelPath := loadTestONNXModel(t)
	logger.Success("Loaded test model from: %s", modelPath)
	logger.SectionEnd("Load Real ONNX Model")

	logger.SectionStart("Create ONNX Service")
	svc, err := NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "ONNX service creation")
	defer svc.Close()
	logger.Success("ONNX service created successfully")
	logger.SectionEnd("Create ONNX Service")

	logger.SectionStart("Generate Embeddings")
	input := "test embedding generation"

	startTime := time.Now()
	embedding, err := svc.Embed(input)
	embedTime := time.Since(startTime)

	testutil.AssertNoError(t, err, "embedding generation should succeed")
	testutil.AssertTrue(t, len(embedding) > 0, "embedding should not be empty")

	logger.Metric("embedding_dimensions", len(embedding), "dims")
	logger.Metric("embedding_time", embedTime.Milliseconds(), "ms")
	logger.Success("Generated %d-dimensional embedding in %v", len(embedding), embedTime)
	logger.SectionEnd("Generate Embeddings")

	logger.SectionStart("Validate Embedding Quality")
	// Check for NaN or Inf values
	nanCount := 0
	infCount := 0
	nonZeroCount := 0

	for i, val := range embedding {
		if val != val { // NaN check
			nanCount++
		}
		if val > 1e308 || val < -1e308 { // Inf check
			infCount++
		}
		if val != 0.0 {
			nonZeroCount++
		}

		// Log first few dimensions
		if i < 5 {
			logger.Debug("Embedding[%d] = %.6f", i, val)
		}
	}

	testutil.AssertEqual(t, 0, nanCount, "should have no NaN values")
	testutil.AssertEqual(t, 0, infCount, "should have no Inf values")
	testutil.AssertTrue(t, nonZeroCount > 0, "should have at least some non-zero values")

	logger.Metric("non_zero_dims", nonZeroCount, "count")
	logger.Metric("non_zero_percentage", float64(nonZeroCount)/float64(len(embedding))*100, "%")
	logger.Success("Embedding quality validated: %d/%d non-zero dims (%.1f%%)",
		nonZeroCount, len(embedding), float64(nonZeroCount)/float64(len(embedding))*100)
	logger.SectionEnd("Validate Embedding Quality")
}

// TestONNXService_Generate_MultiplePrompts tests consistency across multiple prompts.
func TestONNXService_Generate_MultiplePrompts(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Real ONNX Model")
	modelPath := loadTestONNXModel(t)
	logger.SectionEnd("Load Real ONNX Model")

	logger.SectionStart("Create ONNX Service")
	svc, err := NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "ONNX service creation")
	defer svc.Close()
	logger.SectionEnd("Create ONNX Service")

	prompts := []string{
		"hello world",
		"test prompt",
		"another example",
	}

	logger.SectionStart("Test Multiple Prompts")
	for i, prompt := range prompts {
		logger.Step("Processing prompt %d/%d: %q", i+1, len(prompts), prompt)

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)

		var tokens []string
		startTime := time.Now()
		err := svc.Generate(ctx, prompt, GenerateOptions{MaxTokens: 5}, func(token string) bool {
			tokens = append(tokens, token)
			return len(tokens) < 5
		})
		duration := time.Since(startTime)
		cancel()

		testutil.AssertNoError(t, err, "generation for prompt %d", i+1)
		logger.Success("Prompt %d: Generated %d tokens in %v", i+1, len(tokens), duration)
		logger.Debug("  Output: %q", strings.Join(tokens, ""))
		logger.Metric("prompt_"+string(rune('A'+i))+"_tokens", len(tokens), "count")
		logger.Metric("prompt_"+string(rune('A'+i))+"_time_ms", duration.Milliseconds(), "ms")
	}
	logger.SectionEnd("Test Multiple Prompts")
}

// TestONNXService_Generate_StopSequence tests generation with stop sequences.
func TestONNXService_Generate_StopSequence(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Real ONNX Model")
	modelPath := loadTestONNXModel(t)
	logger.SectionEnd("Load Real ONNX Model")

	logger.SectionStart("Create ONNX Service")
	svc, err := NewONNXService(modelPath)
	testutil.AssertNoError(t, err, "ONNX service creation")
	defer svc.Close()
	logger.SectionEnd("Create ONNX Service")

	logger.SectionStart("Generate with Stop Sequence")
	ctx := context.Background()
	prompt := "count to ten"

	var tokens []string
	stoppedEarly := false

	err = svc.Generate(ctx, prompt, GenerateOptions{
		MaxTokens:     20,
		StopSequences: []string{"five", "5"},
	}, func(token string) bool {
		tokens = append(tokens, token)
		logger.Step("Token %d: %q", len(tokens), token)

		// Check if we hit stop sequence
		output := strings.Join(tokens, "")
		if strings.Contains(output, "five") || strings.Contains(output, "5") {
			stoppedEarly = true
			logger.Warning("Stop sequence detected: %q", output)
			return false
		}

		return len(tokens) < 20
	})

	testutil.AssertNoError(t, err, "generation with stop sequence")
	logger.Success("Generated %d tokens (stopped early: %v)", len(tokens), stoppedEarly)
	logger.Step("Full output: %q", strings.Join(tokens, ""))
	logger.SectionEnd("Generate with Stop Sequence")
}

// BenchmarkONNXService_Generate benchmarks token generation performance.
func BenchmarkONNXService_Generate(b *testing.B) {
	// Load model once
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")

	data, err := os.ReadFile(b64Path)
	if err != nil {
		b.Skipf("Skipping benchmark: %v", err)
	}

	raw, _ := base64.StdEncoding.DecodeString(string(data))
	tmpDir := b.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	_ = os.WriteFile(modelPath, raw, 0o644)

	svc, err := NewONNXService(modelPath)
	if err != nil {
		b.Skipf("Skipping benchmark: %v", err)
	}
	defer svc.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := context.Background()
		_ = svc.Generate(ctx, "benchmark test", GenerateOptions{MaxTokens: 10}, func(token string) bool {
			return true
		})
	}
}

// BenchmarkONNXService_Embed benchmarks embedding generation performance.
func BenchmarkONNXService_Embed(b *testing.B) {
	// Load model once
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")

	data, err := os.ReadFile(b64Path)
	if err != nil {
		b.Skipf("Skipping benchmark: %v", err)
	}

	raw, _ := base64.StdEncoding.DecodeString(string(data))
	tmpDir := b.TempDir()
	modelPath := filepath.Join(tmpDir, "trivial.onnx")
	_ = os.WriteFile(modelPath, raw, 0o644)

	svc, err := NewONNXService(modelPath)
	if err != nil {
		b.Skipf("Skipping benchmark: %v", err)
	}
	defer svc.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = svc.Embed("benchmark embedding test")
	}
}
