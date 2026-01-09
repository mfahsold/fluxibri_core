---
title: "Development Testing & Benchmarking Guide"
updated: 2026-01-09
---

# Development Testing & Benchmarking Guide

This guide covers the comprehensive testing and benchmarking suite for
Fluxibri development, including performance analysis, profiling, and
latest feature validation.

# # Quick Start

``` bash
# 1. Activate development environment with latest features
cp .env.dev .env

# 2. Edit .env to add your tokens
nano .env  # Add HF_TOKEN and BRAVE_API_KEY

# 3. Run quick validation tests
./scripts/dev_test_bench.sh --quick

# 4. Run full test suite with coverage
./scripts/dev_test_bench.sh --full

# 5. Benchmark performance
./scripts/dev_test_bench.sh --bench --profile
```

# # Development Environment (.env.dev)

The `.env.dev` file activates **all latest features** for testing:

# ## Enabled Features

  -------------------------------------------------------------------------
  Feature                 Status             Description
  ----------------------- ------------------ ------------------------------
  **Warp-Core Retrieval** ✓                  GPU-accelerated embeddings
                                             with residual video

  **Cross-Encoder         ✓                  llama-server reranking for
  Reranking**                                accuracy

  **Web Research**        ✓                  Brave/SearxNG integration for
                                             knowledge gaps

  **Self-Verification**   ✓                  Quality assurance with retry
                                             logic

  **Backchannel**         ✓                  Real-time streaming updates

  **KV Cache**            ✓                  Faster inference with
                                             key-value caching

  **Prompt                ✓                  Planner summaries + retrieval
  Preprocessing**                            hints

  **Pyramid Context**     ✓                  Optimal context ordering
                                             (background→specifics)

  **PII Filtering**       ✓                  Drop snippets with emails/SSNs

  **Moderation**          ✓                  Basic keyword filtering

  **pprof Profiling**     ✓                  CPU/memory profiling on :6060

  **Debug Logging**       ✓                  Maximum verbosity (DEBUG
                                             level)
  -------------------------------------------------------------------------

# ## Key Configuration Values

``` bash
# Retrieval
CTX_STORE=warp                      # Warp-Core backend
RERANK_ENABLE=1                     # Cross-encoder reranking
RERANK_PROVIDER=llama-server        # Most accurate option
PROMPT_PREPROCESSOR=1               # Enhanced prompts
PYRAMID_CONTEXT=1                   # Optimal ordering

# Web Research
WEB_RESEARCH_ENABLED=1              # Internet-augmented RAG
WEB_RESEARCH_DEFAULT_TIER=balanced  # Quality tier
WEB_RESEARCH_ENABLE_PII_FILTER=1    # Safety
WEB_RESEARCH_ENABLE_MODERATION=1    # Content filtering

# Performance
ENABLE_KV_CACHE=1                   # Faster inference
ENABLE_BACKCHANNEL=true             # Real-time updates
ENERGY_MODE=performance             # Maximum performance

# Debugging
LOG_LEVEL=DEBUG                     # Verbose logging
FLUXIBRI_DEBUG=1                    # Debug output
ENABLE_PPROF=true                   # Profiling enabled
PPROF_PORT=6060                     # Profiling endpoint
```

# # Testing Modes

# ## 1. Quick Tests (Fastest)

**Purpose:** Rapid validation without CGO compilation

``` bash
./scripts/dev_test_bench.sh --quick
```

**What it runs:** - `make test-quick` - Core package tests - No CGO
dependencies - \~30-60 seconds

**When to use:** - Before every commit - Rapid feedback loop -
Documentation changes - Pure Go code modifications

# ## 2. Full Tests (Comprehensive)

**Purpose:** Complete test suite with CGO and coverage

``` bash
./scripts/dev_test_bench.sh --full
```

**What it runs:** - All Go tests with `-tags llama` - CGO-gated packages
(llm_service, simpleworker) - Coverage analysis - HTML coverage report
generation

**Output:** - `test-reports/coverage_TIMESTAMP.out` - Coverage data -
`test-reports/coverage_TIMESTAMP.html` - Visual report

**When to use:** - Before creating PR - After significant changes -
Weekly comprehensive validation - Release candidate testing

# ## 3. Smoke Tests (Integration)

**Purpose:** End-to-end integration validation

``` bash
./scripts/dev_test_bench.sh --smoke
```

**What it runs:** - `make smoke` - Integration scenarios - Real service
interactions - Docker stack validation (when running)

**When to use:** - After stack deployment - Before production
deployment - Major feature integration - Docker compose changes

# ## 4. Benchmarks (Performance)

**Purpose:** Measure performance and identify bottlenecks

``` bash
./scripts/dev_test_bench.sh --bench
```

**What it runs:** - `go test -bench=.` on key packages: -
`pkg/orchestrator` - Job routing performance - `pkg/retriever` - Context
retrieval speed - `pkg/voice` - Audio processing latency -
`pkg/simpleworker` - Worker throughput - `pkg/warp` - Warp-Core
operations

**Output:** - `test-reports/bench_PACKAGE_TIMESTAMP.txt` - Detailed
results - Operations per second (ops/s) - Memory allocations (B/op,
allocs/op) - Execution time (ns/op)

**When to use:** - Performance optimization work - Before/after
comparisons - Hardware validation - Regression detection

# ## 5. Profiling (Advanced)

**Purpose:** Deep performance analysis with CPU/memory profiles

``` bash
./scripts/dev_test_bench.sh --bench --profile
```

**What it generates:** - `test-reports/cpu_PACKAGE_TIMESTAMP.prof` - CPU
profile - `test-reports/mem_PACKAGE_TIMESTAMP.prof` - Memory profile

**Analysis commands:**

``` bash
# Interactive CPU profile analysis
go tool pprof -http=:8080 test-reports/cpu_orchestrator_*.prof

# Interactive memory profile analysis
go tool pprof -http=:8080 test-reports/mem_retriever_*.prof

# Top functions by CPU time
go tool pprof -top test-reports/cpu_*.prof

# Flamegraph view
go tool pprof -http=:8080 -no_browser test-reports/cpu_*.prof
```

**When to use:** - Optimizing hot paths - Memory leak investigation -
Goroutine leak detection - Algorithmic improvements

# # Live Profiling (pprof)

When `.env.dev` is active, pprof runs on `:6060`:

``` bash
# Start the stack with dev config
cp .env.dev .env
./fluxibri up

# Access profiling UI
open http://localhost:6060/debug/pprof/

# Capture heap snapshot
curl http://localhost:6060/debug/pprof/heap > heap.prof
go tool pprof -http=:8080 heap.prof

# Capture 30-second CPU profile
curl "http://localhost:6060/debug/pprof/profile?seconds=30" > cpu.prof
go tool pprof -http=:8080 cpu.prof

# Goroutine analysis
curl http://localhost:6060/debug/pprof/goroutine > goroutine.prof
go tool pprof -http=:8080 goroutine.prof

# Memory allocation tracking
curl http://localhost:6060/debug/pprof/allocs > allocs.prof
go tool pprof -http=:8080 allocs.prof
```

# ## pprof Endpoints

  Endpoint                   Description
  -------------------------- -----------------------------
  `/debug/pprof/`            Index of available profiles
  `/debug/pprof/profile`     30-second CPU profile
  `/debug/pprof/heap`        Memory heap snapshot
  `/debug/pprof/goroutine`   Goroutine stack traces
  `/debug/pprof/allocs`      Memory allocation sampling
  `/debug/pprof/mutex`       Mutex contention profiling
  `/debug/pprof/block`       Blocking profiling

# # Report Analysis

All reports are saved to `test-reports/` with timestamps.

# ## Directory Structure

    test-reports/
    ├── test_report_20251001_143052.txt    # Main summary report
    ├── coverage_20251001_143052.out       # Coverage data
    ├── coverage_20251001_143052.html      # Coverage visualization
    ├── bench_orchestrator_20251001_143052.txt
    ├── bench_retriever_20251001_143052.txt
    ├── cpu_orchestrator_20251001_143052.prof
    └── mem_retriever_20251001_143052.prof

# ## Reading Benchmark Results

    BenchmarkJobRouting-8          1000000        1245 ns/op      512 B/op       8 allocs/op

  Field                     Meaning
  ------------------------- -------------------------------
  `BenchmarkJobRouting-8`   Function name and GOMAXPROCS
  `1000000`                 Iterations run
  `1245 ns/op`              Nanoseconds per operation
  `512 B/op`                Bytes allocated per operation
  `8 allocs/op`             Allocations per operation

**Optimization targets:** - **Reduce ns/op:** Faster execution -
**Reduce B/op:** Lower memory usage - **Reduce allocs/op:** Less GC
pressure

# ## Coverage Metrics

Open HTML report:

``` bash
open test-reports/coverage_*.html
```

**Target coverage:** - Core packages (pkg/orchestrator, pkg/retriever):
\>80% - Worker packages: \>70% - Utility packages: \>60%

**Focus areas:** - Red/uncovered lines indicate missing tests - Hover
for line-by-line coverage - Focus on critical paths first

# # Performance Baselines

# ## Expected Metrics (Development Machine)

  Operation                   Target          Notes
  --------------------------- --------------- -----------------------
  Job routing                 \<100µs         Orchestrator dispatch
  Context retrieval           \<50ms          Without web research
  Embedding generation        \<10ms          Per document (GPU)
  Reranking (cross-encoder)   \<20ms          Per query
  Token generation            20-50 tok/s     CPU mode
  Token generation (GPU)      100-200 tok/s   CUDA/ROCm

# ## Memory Targets

  Component        Peak RSS   Notes
  ---------------- ---------- -----------------
  Orchestrator     \<500MB    No KV cache
  Worker (small)   \<1GB      Single model
  Retriever        \<2GB      With Warp cache
  API server       \<200MB    Stateless

# # Troubleshooting

# ## Tests Fail with "llama not found"

**Problem:** CGO tests fail due to missing llama.cpp

**Solution:**

``` bash
# Build llama.cpp
./scripts/setup_llama_cpp.sh

# Source CGO flags
source local_env/llama_env.sh

# Rerun tests
./scripts/dev_test_bench.sh --full
```

# ## Benchmarks Show Poor Performance

**Checklist:** 1. ✓ Check energy mode: `echo $ENERGY_MODE` (should be
`performance`) 2. ✓ Disable other workloads 3. ✓ Check CPU governor:
`cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor` 4. ✓ Run on
AC power (not battery) 5. ✓ Close background applications

# ## Coverage Report Missing

**Problem:** `coverage_*.html` not generated

**Possible causes:** - Go version \<1.16 (missing `-coverprofile`) -
Permission issues in `test-reports/`

**Solution:**

``` bash
# Manual coverage generation
go test -coverprofile=cover.out ./...
go tool cover -html=cover.out -o coverage.html
```

# ## pprof Not Accessible

**Problem:** `http://localhost:6060/debug/pprof/` returns 404

**Checklist:** 1. ✓ `.env` has `ENABLE_PPROF=true` 2. ✓ Service is
running: `pgrep orchestrator` 3. ✓ Port not blocked:
`netstat -tuln | grep 6060` 4. ✓ Reload config: Restart service

# # Integration with CI/CD

# ## GitHub Actions Example

``` yaml
name: Test & Benchmark

on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3

      - name: Setup Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.23'

      - name: Run quick tests
        run: ./scripts/dev_test_bench.sh --quick

      - name: Run full tests
        run: ./scripts/dev_test_bench.sh --full

      - name: Upload coverage
        uses: codecov/codecov-action@v3
        with:
          files: ./test-reports/coverage_*.out

      - name: Archive reports
        uses: actions/upload-artifact@v3
        with:
          name: test-reports
          path: test-reports/
```

# # Best Practices

# ## Development Workflow

1.  **Before starting work:**

    ``` bash
    cp .env.dev .env
    ./scripts/dev_test_bench.sh --quick
    ```

2.  **During development:**

    - Run `make test-quick` frequently
    - Check logs: `tail -f logs/fluxi.log`

3.  **Before committing:**

    ``` bash
    make precommit
    ./scripts/dev_test_bench.sh --quick
    ```

4.  **Before creating PR:**

    ``` bash
    ./scripts/dev_test_bench.sh --full
    ./scripts/dev_test_bench.sh --smoke
    ```

5.  **Performance optimization:**

    ``` bash
    ./scripts/dev_test_bench.sh --bench --profile
# Analyze profiles, make changes
    ./scripts/dev_test_bench.sh --bench --profile
# Compare results
    ```

# ## Continuous Benchmarking

Track performance over time:

``` bash
# Baseline
./scripts/dev_test_bench.sh --bench > baseline_bench.txt

# After changes
./scripts/dev_test_bench.sh --bench > current_bench.txt

# Compare
benchstat baseline_bench.txt current_bench.txt
```

Install `benchstat`:

``` bash
go install golang.org/x/perf/cmd/benchstat@latest
```

# # Related Documentation

-   [Common Commands](CommonCommands.md) - Quick command reference
-   [Troubleshooting Guide](Troubleshooting.md) - Issue resolution
-   [Warp-Core Performance](Warp_Core_Performance.md) - GPU optimization
-   [Environment Variables](../../3_reference/Environment_Variables_Complete.md) -
    Config reference
-   [CONTRIBUTING.md](../../CONTRIBUTING.md) - Contribution guidelines

# # Summary

The development testing suite provides: - ✓ **Fast feedback:** Quick
tests in \<1 minute - ✓ **Comprehensive validation:** Full coverage
analysis - ✓ **Performance insights:** Detailed benchmarking - ✓
**Profiling tools:** CPU/memory analysis - ✓ **Report generation:**
Timestamped results - ✓ **Latest features:** All innovations enabled

Use `.env.dev` to activate all latest features and run comprehensive
tests to validate performance and identify issues early in development.
