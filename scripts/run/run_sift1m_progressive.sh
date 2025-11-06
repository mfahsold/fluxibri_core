#!/usr/bin/env bash
# Quick SIFT1M benchmarks with different corpus sizes

set -euo pipefail

cd "$(dirname "$0")/.."

# Configuration
export SIFT1M_PATH=testdata/sift
export WARP_IVF_ENABLED=1
export WARP_Y_INDEX_MODE=quantised
export WARP_CANDIDATE_MULTIPLIER=15
export WARP_CANDIDATE_INFLATE=10

echo "=== SIFT1M Progressive Benchmarks ==="
echo ""

# Test 1: 10k vectors (fast, ~5 sec build)
echo "📊 Test 1: 10k vectors (baseline)"
export WARP_Y_INDEX_NLIST=400    # 4×√(10k) ≈ 400
export WARP_Y_INDEX_NPROBE=50    # 12.5%
unset WARP_BENCH_FULL
go test -v -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x -timeout=10m ./tests/ \
    2>&1 | tee sift1m_10k_results.log

echo ""
echo "📊 Test 2: 100k vectors (medium, ~30 sec build)"
export WARP_Y_INDEX_NLIST=1265   # 4×√(100k) ≈ 1265
export WARP_Y_INDEX_NPROBE=158   # 12.5%
export WARP_BENCH_SIZE=100000
go test -v -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x -timeout=15m ./tests/ \
    2>&1 | tee sift1m_100k_results.log

echo ""
echo "📊 Test 3: 1M vectors (full, ~5 min build)"
export WARP_Y_INDEX_NLIST=4000   # 4×√(1M) ≈ 4000
export WARP_Y_INDEX_NPROBE=512   # 12.5%
export WARP_BENCH_FULL=1
go test -v -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x -timeout=30m ./tests/ \
    2>&1 | tee sift1m_1m_results.log

echo ""
echo "=== Benchmark Summary ==="
grep -A5 "=== Benchmark Results" sift1m_*_results.log | head -30
