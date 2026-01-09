---
title: "ONNX Backend Testing Guide"
updated: 2026-01-09
---

# ONNX Backend Testing Guide

This guide covers the complete test suite for the ONNX backend,
including unit tests, end-to-end tests with real token generation, and
performance benchmarks.

# # Quick Start

# ## Prerequisites

``` bash
# Install ONNX Runtime 1.22.0+ (automatically handled by quickstart)
sudo ./scripts/install_onnxruntime.sh 1.22.0

# Or use the newer version for IR v11 model support
sudo ./scripts/install_onnxruntime.sh 1.23.0
```

# ## Running Tests

``` bash
# Run all ONNX tests (Makefile target)
make test-onnx

# Run specific test categories
LD_LIBRARY_PATH=/usr/local/lib CGO_ENABLED=1 go test -v -tags "onnx,cgo" ./pkg/llm_service -run "^TestONNX"          # Unit tests
LD_LIBRARY_PATH=/usr/local/lib CGO_ENABLED=1 go test -v -tags "onnx,cgo" ./pkg/llm_service -run "RealTokens|E2E"    # E2E tests

# Run benchmarks
LD_LIBRARY_PATH=/usr/local/lib CGO_ENABLED=1 go test -bench=ONNX -tags "onnx,cgo" ./pkg/llm_service
```

# # Test Suite Overview

# ## Unit Tests (`onnx_test.go`) - 15 Tests

**Environment & Initialization**: - `TestONNXRuntimeEnvironment`: Verify
environment init/cleanup - `TestNewONNXService_InvalidPath`: Error
handling for non-existent models - `TestNewONNXService_EmptyPath`: Error
handling for empty paths

**Service Lifecycle**: - `TestONNXService_Close`: Proper cleanup and
idempotent Close() - `TestONNXService_GetLastMetrics`: Verify nil
metrics (ONNX doesn't track)

**Context Management**: -
`TestONNXService_Generate_ContextCancellation`: Immediate cancellation -
`TestONNXService_Generate_ContextTimeout`: Timeout handling -
`TestONNXService_Generate_CallbackControl`: Early termination via
callback

**Tokenization**: - `TestONNXService_Tokenization`: Word-based
tokenization - `TestONNXService_Tokenization_Consistency`: Stable token
IDs - `TestONNXService_TokenDecode`: Token ID → string conversion -
`TestONNXService_HashToken`: Hash consistency

**Utility Functions**: - `TestONNXService_ElemSize`: Tensor element size
calculation - `TestONNXService_SampleGreedy`: Greedy sampling logic -
`TestONNXService_ThreadConfiguration`: WORKER_THREADS env var

**Embedding**: - `TestONNXService_Embed_EmptyInput`: Empty input
rejection - `TestONNXService_EmbedDimensions`: Expected dimensions
(384/768/1024)

# ## End-to-End Tests (`onnx_e2e_test.go`) - 5 Tests

**Real Token Generation**:

``` go
TestONNXService_Generate_RealTokens
```

-   Loads `trivial.onnx` test model
-   Generates 10 tokens with real inference
-   Logs each token: `Token 1: "hello "`
-   Metrics: tokens_generated, generation_time, tokens_per_second
-   **Example output**: `Generated 10 tokens in 2.12ms → 4717 tokens/s`

**Embedding Generation**:

``` go
TestONNXService_Embed_RealModel
```

-   Generates embeddings with real model
-   Validates quality (NaN/Inf checks)
-   Metrics: embedding_dimensions, non_zero_percentage
-   **Example output**: `Generated 3-dimensional embedding in 1.5ms`

**Multiple Prompts**:

``` go
TestONNXService_Generate_MultiplePrompts
```

-   Tests consistency across 3 different prompts
-   Logs output for each prompt
-   Metrics per prompt: token count, generation time

**Stop Sequences**:

``` go
TestONNXService_Generate_StopSequence
```

-   Tests early termination with stop sequences
-   Example: stop on "five" or "5"

**Performance Benchmarks**:

``` go
BenchmarkONNXService_Generate
BenchmarkONNXService_Embed
```

-   Measure tokens/second and embedding latency
-   Useful for regression testing

# # Test Model Details

# ## Test Model: `trivial.onnx`

-   **Location**: `tests/onnx_data/trivial.onnx.b64`
-   **Format**: Base64-encoded ONNX model
-   **IR Version**: 11 (requires ONNX Runtime 1.23.0+)
-   **Purpose**: Minimal model for testing infrastructure without heavy
    compute
-   **Outputs**: Simple token repetition ("hello hello hello...")

# ## Model Loading Pattern

``` go
func loadTestONNXModel(t *testing.T) string {
    // Read base64 from testdata
    b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
    data, _ := os.ReadFile(b64Path)

    // Decode and write to temp directory
    raw, _ := base64.StdEncoding.DecodeString(string(data))
    tmpDir := t.TempDir()
    modelPath := filepath.Join(tmpDir, "trivial.onnx")
    os.WriteFile(modelPath, raw, 0o644)

    return modelPath
}
```

# # Test Output Examples

# ## Successful Token Generation

    === RUN   TestONNXService_Generate_RealTokens
    ────────────────────────────────────────────────────────────────────────────────
    📂 Section: Generate Tokens with Real Inference
    ────────────────────────────────────────────────────────────────────────────────
    [ 0.033s] ▶ Token 1: "hello "
    [ 0.033s] ▶ Token 2: "hello "
    [ 0.033s] ▶ Token 3: "hello "
    ...
    [ 0.033s] ▶ Token 10: "hello "
    📊 Metric: tokens_generated = 10 count
    📊 Metric: generation_time = 2 ms
    📊 Metric: tokens_per_second = 4717.439524784012 tokens/s
    [ 0.033s] ✅ Generated 10 tokens in 2.119794ms
    [ 0.033s] ▶ Full output: "hello hello hello hello hello hello hello hello hello hello "
    ────────────────────────────────────────────────────────────────────────────────
    ✓ Section 'Generate Tokens with Real Inference' completed in 0.002s
    ────────────────────────────────────────────────────────────────────────────────
    --- PASS: TestONNXService_Generate_RealTokens (0.03s)

# ## Successful Embedding Generation

    === RUN   TestONNXService_Embed_RealModel
    ────────────────────────────────────────────────────────────────────────────────
    📂 Section: Generate Embeddings
    ────────────────────────────────────────────────────────────────────────────────
    📊 Metric: embedding_dimensions = 3 dims
    📊 Metric: embedding_time = 1 ms
    [ 0.015s] ✅ Generated 3-dimensional embedding in 1.502209ms
    ────────────────────────────────────────────────────────────────────────────────
    📂 Section: Validate Embedding Quality
    ────────────────────────────────────────────────────────────────────────────────
    🔍 Embedding[0] = 0.123456
    🔍 Embedding[1] = 0.234567
    🔍 Embedding[2] = 0.345678
    📊 Metric: non_zero_dims = 3 count
    📊 Metric: non_zero_percentage = 100.0 %
    [ 0.015s] ✅ Embedding quality validated: 3/3 non-zero dims (100.0%)
    --- PASS: TestONNXService_Embed_RealModel (0.02s)

# # Troubleshooting

# ## Version Mismatch Error

**Error**:

    The requested API version [22] is not available, only API versions [1, 21] are supported

**Solution**:

``` bash
# Install ONNX Runtime 1.22.0+
sudo ./scripts/install_onnxruntime.sh 1.22.0

# Verify installation
ls -la /usr/local/lib/libonnxruntime.so*
ldconfig -p | grep onnxruntime
```

# ## IR Version Too New Error

**Error**:

    Unsupported model IR version: 11, max supported IR version: 10

**Solution**:

``` bash
# Upgrade to ONNX Runtime 1.23.0
sudo ./scripts/install_onnxruntime.sh 1.23.0

# Update symlink
sudo ln -sf libonnxruntime.so.1.23.0 /usr/local/lib/libonnxruntime.so.1
sudo ldconfig
```

# ## LD_LIBRARY_PATH Issues

**Symptom**: Tests fail with "old version" errors despite having 1.22.0+
installed

**Cause**: System library path (`/lib/aarch64-linux-gnu`) takes
precedence over `/usr/local/lib`

**Solution**:

``` bash
# Always set LD_LIBRARY_PATH when running tests
LD_LIBRARY_PATH=/usr/local/lib make test-onnx

# Or export for session
export LD_LIBRARY_PATH=/usr/local/lib
make test-onnx
```

# ## Mock Model vs Real Model

**Unit tests** use mock (empty) models - this is **expected**:

    Mock model rejected as expected: ModelProto does not have a graph.

**End-to-end tests** use `trivial.onnx` - these generate real tokens:

    Generated 10 tokens in 2.12ms → "hello hello hello..."

# # Performance Baselines

# ## Token Generation (trivial.onnx)

-   **Throughput**: \~4700 tokens/second
-   **Latency**: \~2ms for 10 tokens
-   **Model**: Minimal test model (not production LLM)

# ## Embedding Generation (trivial.onnx)

-   **Latency**: \~1.5ms per embedding
-   **Dimensions**: 3 (test model, production: 384/768/1024)

# # CI/CD Integration

# ## Makefile Integration

The `test-onnx` target automatically: 1. Checks for ONNX Runtime 1.22.0+
2. Sets `LD_LIBRARY_PATH=/usr/local/lib` 3. Runs all ONNX tests with
proper tags 4. Skips gracefully if runtime not installed

``` makefile
test-onnx:
    @if [ -f /usr/local/lib/libonnxruntime.so.1.22.0 ]; then \
        echo "▶ running ONNX backend tests with ONNX Runtime 1.22.0+"; \
        LD_LIBRARY_PATH=/usr/local/lib CGO_ENABLED=1 NO_DOTENV=1 \
            go test -v -tags "onnx,cgo" ./pkg/llm_service -run "^TestONNX"; \
    else \
        echo "↺ ONNX tests skipped (ONNX Runtime 1.22.0+ not installed)"; \
        echo "   Install with: sudo ./scripts/install_onnxruntime.sh 1.22.0"; \
    fi
```

# ## Quickstart Integration

The quickstart build process automatically installs ONNX Runtime: 1.
Checks for `/usr/local/lib/libonnxruntime.so.1.22.0` 2. Runs
`install_onnxruntime.sh` if missing 3. Updates `llama_env.sh` with
`LD_LIBRARY_PATH` 4. Creates stamp file for caching

# # Best Practices

# ## Writing New ONNX Tests

1.  **Use build tags**: Always add `//go:build onnx && cgo` at the top
2.  **Load real models**: Use `loadTestONNXModel(t)` for E2E tests
3.  **Log tokens**: Use `logger.Step()` to log each generated token
4.  **Add metrics**: Track performance with `logger.Metric()`
5.  **Validate output**: Check for empty, NaN, Inf values
6.  **Use testutil helpers**: `AssertNoError`, `AssertTrue`,
    `AssertEqual`

# ## Example Test Template

``` go
//go:build onnx && cgo

func TestONNXService_MyFeature(t *testing.T) {
    logger := testutil.NewLogger(t)
    perf := testutil.NewPerformanceTracker(t)
    defer func() { logger.Summary(); perf.Report() }()

    logger.SectionStart("Load Real ONNX Model")
    modelPath := loadTestONNXModel(t)
    logger.SectionEnd("Load Real ONNX Model")

    logger.SectionStart("Test My Feature")
    svc, err := NewONNXService(modelPath)
    testutil.AssertNoError(t, err, "service creation")
    defer svc.Close()

    // Test logic here
    var tokens []string
    err = svc.Generate(ctx, "prompt", GenerateOptions{}, func(token string) bool {
        tokens = append(tokens, token)
        logger.Step("Token %d: %q", len(tokens), token)
        return len(tokens) < 10
    })

    testutil.AssertNoError(t, err, "generation")
    logger.Metric("tokens_generated", len(tokens), "count")
    logger.Success("Feature working correctly")
    logger.SectionEnd("Test My Feature")
}
```

# # Related Documentation

-   **Architecture**:
    `docs/4_explanation/architecture/ONNX_Backend_Architecture.md`
-   **Upgrade Guide**:
    `docs/2_how-to/guides/ONNX_Runtime_Upgrade_Guide.md`
-   **Implementation Summary**:
    `docs/7_archive/reports/ONNX_Backend_Implementation_Summary.md`
-   **Phase 2.2 Report**:
    `docs/7_archive/reports/Phase_2.2_Retrieval_Pipeline_Fix_Report.md`

# # Changelog

-   **2025-10-14**: Created comprehensive test suite with 20 tests
    - 15 unit tests (onnx_test.go)
    - 5 end-to-end tests with real token generation (onnx_e2e_test.go)
    - Makefile target: `make test-onnx`
    - All tests pass with ONNX Runtime 1.23.0
    - Performance: 4717 tokens/s with trivial.onnx model
