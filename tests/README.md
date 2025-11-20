---
title: Test Suite Documentation
summary: Organization, categories, benchmarks, and helpers for Fluxibri tests.
updated: 2025-10-03
---

# Fluxibri Test Suite Documentation

This directory contains all integration tests, benchmarks, and smoke tests for Fluxibri.

## 📁 Test File Organization

### By Category

#### 🔬 **Unit Tests** (`pkg/*/`)
- **Location:** Co-located with source code (`pkg/<package>/*_test.go`)
- **Purpose:** Test individual functions/methods in isolation
- **Run:** `go test ./pkg/...`
- **Examples:** `pkg/warpstore/store_test.go`, `pkg/config/config_test.go`

#### 🔗 **Integration Tests** (`tests/` + `pkg/*/integration_test.go`)
- **Location:** `tests/` directory or `pkg/<package>/integration_test.go`
- **Purpose:** Test multiple components working together
- **Run:** `go test -tags integration ./tests`
- **Examples:**
  - `tests/warp_integration_test.go` - End-to-end Warp-Core workflows
  - `tests/check_llama_env_all_test.go` - Llama.cpp environment validation (8 subtests)
  - `pkg/warpstore/integration_test.go` - Three-stage refinement with SIFT1M subset
  - `pkg/retriever/warp_integration_test.go` - Retriever + Warp-Core integration

#### 🏎️ **Benchmarks** (`tests/warp_*_benchmark_test.go`)
- **Location:** `tests/` directory
- **Purpose:** Measure performance, memory, latency, throughput
- **Run:** `go test -bench=. -benchtime=10x ./tests`
- **Key files:**
  - **`warp_sift1m_benchmark_test.go`** (589 lines) - **PRODUCTION BENCHMARKS**
    - Real SIFT1M dataset (1M vectors, 10k queries, ground truth)
    - Measures: Recall@1/10/100, latency (P50/P95/P99), QPS, GPU decodes
    - ANN-Benchmarks.com compatible output
    - Run: `go test -bench=BenchmarkWarpSIFT1M_ThreeStage -benchtime=100x ./tests`
  - **`warp_performance_test.go`** (626 lines) - A/B testing framework
    - Synthetic data for controlled experiments
    - Compares old vs new implementations
    - Energy/compute metrics
  - **`warp_build_benchmark_test.go`** (262 lines) - Build-time analysis
    - Parallelization efficiency
    - Component timing breakdown
    - Dataset scaling

#### 💨 **Smoke Tests** (`tests/*_smoke_test.go` or `smoke/`)
- **Location:** `tests/` with `smoke_` prefix or `//go:build smoke` tag
- **Purpose:** Quick sanity checks (should complete in <30s)
- **Run:** `go test -tags smoke ./tests`
- **Examples:**
  - `tests/smoke_startup_test.go` - Dev stack startup
  - `tests/warp_gpu_refine_smoke_test.go` - GPU interface availability

#### 🎯 **Regression Tests** (`tests/warp_recall_test.go`)
- **Location:** `tests/` directory
- **Purpose:** Ensure specific bugs don't reappear
- **Examples:** `warp_recall_test.go` - Validates recall improvements after parameter tuning

### By Component

| Component | Files | Purpose |
|-----------|-------|---------|
| **Warp-Core** | `warp_*_test.go` | Vector retrieval system |
| **Orchestrator** | `orchestrator_*_test.go` | Job coordination |
| **LLM Service** | `phi_*_test.go`, `llm_*_test.go` | Model loading/inference |
| **Build System** | `check_*_test.go`, `setup_*_test.go` | Prerequisites, deps |
| **DevStack** | `devstack_*_test.go` | Docker compose dev environment |

## 🚀 How to Run Tests

### Quick Commands

```bash
# Run all tests (fast, ~2 min)
make test-quick

# Run full test suite with CGO/llama (slower, ~5 min)
make test

# Run only integration tests
go test -tags integration ./tests

# Run benchmarks (10 iterations)
go test -bench=. -benchtime=10x ./tests

# Run smoke tests (very fast, <30s)
go test -tags smoke ./tests

# Run specific test
go test -v -run=TestWarpCoreIntegration ./tests

# Run specific benchmark
go test -bench=BenchmarkWarpSIFT1M_ThreeStage -benchtime=100x ./tests
```

### SIFT1M Benchmarks (Production Validation)

```bash
# 1. Download SIFT1M dataset (~500MB)
bash scripts/download_sift1m.sh

# 2. Quick test (10k subset, 100 queries, ~30s)
export SIFT1M_PATH="./testdata/sift"
go test -bench=BenchmarkWarpSIFT1M_ThreeStage -benchtime=100x ./tests

# 3. Full benchmark (1M corpus, 100 queries, ~15 min)
export WARP_BENCH_FULL=1
go test -bench=BenchmarkWarpSIFT1M_ThreeStage -benchtime=100x -timeout=30m ./tests

# 4. All SIFT1M benchmarks (Baseline, PQOnly, AVQOnly, Optimized, ThreeStage)
go test -bench=BenchmarkWarpSIFT1M -benchtime=100x -timeout=60m ./tests
```

### Environment Setup

```bash
# Set maximum CPU utilization for benchmarks
export GOMAXPROCS=$(nproc)

# Point to SIFT1M dataset
export SIFT1M_PATH="/path/to/testdata/sift"

# Configure Warp-Core parameters
export WARP_Y_INDEX_NLIST=4096  # IVF clusters
export WARP_Y_INDEX_NPROBE=32   # Search scope

# Enable full corpus benchmarks
export WARP_BENCH_FULL=1

# Source llama.cpp environment (for CGO tests)
source config/env/llama_env.sh
```

## 📊 Test Metrics & Targets

### Warp-Core Performance Targets (SIFT1M)

| Metric | Target | Baseline | Improvement |
|--------|--------|----------|-------------|
| **Recall@10** | ≥94% | 90% | +4% |
| **Latency P95** | <200µs | 680µs | **5× faster** |
| **GPU Decodes** | <100/query | 300/query | **85% reduction** |
| **Energy** | <1.5mJ/query | 9mJ/query | **85% savings** |
| **Index Size** | <100MB | 493MB | **5× compression** |

### Test Coverage Targets

- **Unit tests:** >80% coverage (per package)
- **Integration tests:** All critical paths
- **Benchmarks:** Regression detection (<10% variance)
- **Smoke tests:** <30s total runtime

## 🧹 Recent Cleanup (2025-10-03)

### Consolidated Files

**Before:**
- 7 separate `check_llama_env_*_test.go` files (fragmented error cases)
- `warp_bench_test.go` (322 lines, duplicate benchmarks)

**After:**
- `check_llama_env_all_test.go` (211 lines, 8 subtests)
- `warp_integration_test.go` (145 lines, 2 integration tests)

**Savings:** ~400 lines, improved organization

### Removed Duplicates

- Deleted `warp_bench_test.go` benchmarks (duplicated in `warp_performance_test.go`)
- Removed deprecated `update-llama` Makefile target
- Cleaned up TODOs (converted to documented decisions)

## 🐛 Troubleshooting

### Common Issues

**"llama_model_load: error loading model"**
- **Cause:** Test tries to load LLM model (for orchestrator/worker tests)
- **Impact:** ⚠️ Harmless for Warp-Core benchmarks (no LLM dependency)
- **Fix:** Configure `SMALL_MODEL_PATH` in `.env` or skip LLM tests

**"Recall@10 only 43% (expected 94%)"**
- **Cause:** Test uses 10k subset but SIFT1M ground truth is for 1M corpus
- **Impact:** ✅ Expected behavior (IVF optimized for larger datasets)
- **Fix:** Run with `WARP_BENCH_FULL=1` for accurate recall measurement

**"WARP_Y_INDEX_NLIST=# Invalid integer"**
- **Cause:** `.env` had empty value with inline comment
- **Impact:** ❌ IVF index creation fails
- **Fix:** Set `WARP_Y_INDEX_NLIST=4096` (fixed in commit e4a72b9)

### Debug Mode

```bash
# Verbose test output
go test -v -run=TestName ./tests

# Show all logs
go test -v -run=TestName ./tests 2>&1 | tee test.log

# Run single benchmark with profiling
go test -bench=BenchmarkName -benchtime=10x -cpuprofile=cpu.prof ./tests

# Show benchmark memory allocations
go test -bench=. -benchmem ./tests
```

## 📝 Adding New Tests

### Naming Conventions

- **Unit tests:** `TestFunctionName` (same file as source)
- **Integration tests:** `TestComponentIntegration` (tests/ or *_integration_test.go)
- **Benchmarks:** `BenchmarkComponent_Scenario` (tests/warp_*_benchmark_test.go)
- **Smoke tests:** `TestComponentSmoke` (tests/*_smoke_test.go)

### Test Structure Template

```go
func TestMyFeature(t *testing.T) {
    // Setup
    data := setupTestData(t)
    defer cleanup(data)
    
    // Execute
    result, err := MyFeature(data.input)
    
    // Assert
    require.NoError(t, err)
    assert.Equal(t, expected, result)
}
```

### Benchmark Template

```go
func BenchmarkMyFeature(b *testing.B) {
    data := setupBenchData()
    b.ResetTimer()
    
    for i := 0; i < b.N; i++ {
        MyFeature(data.input)
    }
}
```

## 🛠️ Test Helpers

A collection of small helpers keeps the test suite humming.

### Package `testhelpers`

- `EnsureTool(t, name)` – skip the test if an executable is missing.
- `LoadConfig(t)` – load configuration with defaults for tests.
- `UnsetAliases(t)` – clear path alias environment variables.
- `SkipIfCI(t)` – skip when the `CI` variable is set.

### Package `tests/testhelpers`

- `EnsureTool(t, name)` – version used within the `tests` module.
- `UseTestMetrics(t)` – start the metrics exporter on an ephemeral port.
- `WaitForMetricsAddr(t)` – block until the metrics address is available.

Additional helpers like `RequireLlamaLib` and `RequireLlamaEnv` live in
`tests/llama_env.go` and validate the LlamaCPP setup.

## 🔗 Related Documentation

- [Writing Style Guide](../docs/technical/guides/Writing_Style_Guide.md)
- [Contributing Guidelines](../CONTRIBUTING.md)
- [Phase 5 Implementation Summary](../docs/optimization/Phase_5_Implementation_Summary.md)
- [AGENTS.md](../AGENTS.md) - Test requirements for AI contributors
