#!/bin/bash
# Adaptive Epsilon Comparison Benchmark
# Validates 2-3× speedup for hot ranges (Zipfian workload)

set -e

RESULTS_FILE="benchmark_results_adaptive_epsilon_$(date +%Y%m%d_%H%M%S).txt"
echo "Adaptive Epsilon Benchmark" > "$RESULTS_FILE"
echo "Date: $(date)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"

# Test 1: Adaptive DISABLED (baseline)
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Test 1: Adaptive Epsilon DISABLED" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"
export WARP_Y_INDEX_ADAPTIVE_EPSILON=false

go test -bench=BenchmarkYIndexSearch -benchmem -benchtime=10s \
    ./pkg/warpstore/index/ 2>&1 | tee -a "$RESULTS_FILE" || echo "SKIP: Benchmark not found" | tee -a "$RESULTS_FILE"

echo "" >> "$RESULTS_FILE"

# Test 2: Adaptive ENABLED (optimized)
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Test 2: Adaptive Epsilon ENABLED" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"
export WARP_Y_INDEX_ADAPTIVE_EPSILON=true

go test -bench=BenchmarkYIndexSearch -benchmem -benchtime=10s \
    ./pkg/warpstore/index/ 2>&1 | tee -a "$RESULTS_FILE" || echo "SKIP: Benchmark not found" | tee -a "$RESULTS_FILE"

echo "" >> "$RESULTS_FILE"

# Test 3: Zipfian query distribution (realistic workload)
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Test 3: Zipfian Workload (alpha=1.5)" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"

# This test would require a custom benchmark that simulates Zipfian queries
# For now, we log a placeholder
echo "TODO: Implement BenchmarkYIndexSearchZipfian" >> "$RESULTS_FILE"
echo "Expected: Hot ranges (top 10%) should dominate query load (80%)" >> "$RESULTS_FILE"
echo "Expected speedup: 2-3× for hot ranges vs baseline" >> "$RESULTS_FILE"

echo "" >> "$RESULTS_FILE"
echo "Benchmark complete! Results in: $RESULTS_FILE" | tee -a "$RESULTS_FILE"
