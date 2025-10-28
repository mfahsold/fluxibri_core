#!/bin/bash
# PQ Cache Capacity Sweep Benchmark
# Tests different cache capacities to find optimal hit rate / memory tradeoff

set -e

RESULTS_FILE="benchmark_results_pq_cache_$(date +%Y%m%d_%H%M%S).txt"
echo "PQ Cache Capacity Sweep Benchmark" > "$RESULTS_FILE"
echo "Date: $(date)" >> "$RESULTS_FILE"
echo "System: $(uname -a)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"

# Test capacities: 0 (disabled), 64, 128, 256, 512, 1024
for CAPACITY in 0 64 128 256 512 1024; do
    echo "========================================" | tee -a "$RESULTS_FILE"
    echo "Testing WARP_PQ_CACHE_CAPACITY=$CAPACITY" | tee -a "$RESULTS_FILE"
    echo "========================================" | tee -a "$RESULTS_FILE"
    
    # Set capacity
    export WARP_PQ_CACHE_CAPACITY=$CAPACITY
    
    # Run benchmarks
    echo "" >> "$RESULTS_FILE"
    echo "--- Compression Ratio Benchmark ---" >> "$RESULTS_FILE"
    go test -bench=BenchmarkPQCompressionRatio -benchmem -benchtime=10s \
        ./pkg/warpstore/compress/ 2>&1 | tee -a "$RESULTS_FILE" || echo "SKIP: Benchmark not found" | tee -a "$RESULTS_FILE"
    
    echo "" >> "$RESULTS_FILE"
    echo "--- Distance Table Benchmark ---" >> "$RESULTS_FILE"
    go test -bench=BenchmarkPQDistanceTables -benchmem -benchtime=10s \
        ./pkg/warpstore/compress/ 2>&1 | tee -a "$RESULTS_FILE" || echo "SKIP: Benchmark not found" | tee -a "$RESULTS_FILE"
    
    echo "" >> "$RESULTS_FILE"
    echo "--- End-to-End Query Benchmark ---" >> "$RESULTS_FILE"
    go test -bench=BenchmarkQuery -benchmem -benchtime=1000x \
        ./pkg/warpstore/ 2>&1 | tee -a "$RESULTS_FILE" || echo "SKIP: Benchmark not found" | tee -a "$RESULTS_FILE"
    
    # Extract hit rate from logs (if available)
    echo "" >> "$RESULTS_FILE"
    echo "--- Cache Stats ---" >> "$RESULTS_FILE"
    if [ "$CAPACITY" -gt 0 ]; then
        # Run a quick test to warm up cache and capture stats
        go test -run TestPQStatsReportsCache -v ./pkg/warpstore/ 2>&1 | \
            grep -E "hit rate|cache size|evictions" | tee -a "$RESULTS_FILE" || echo "No cache stats available" >> "$RESULTS_FILE"
    else
        echo "Cache disabled (capacity=0)" >> "$RESULTS_FILE"
    fi
    
    echo "" >> "$RESULTS_FILE"
    
    # Sleep to let system stabilize
    sleep 2
done

echo "" | tee -a "$RESULTS_FILE"
echo "Benchmark complete! Results in: $RESULTS_FILE" | tee -a "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"
echo "ANALYSIS GUIDE:" >> "$RESULTS_FILE"
echo "1. Compare ns/op across capacities (lower is better)" >> "$RESULTS_FILE"
echo "2. Look for inflection point (diminishing returns)" >> "$RESULTS_FILE"
echo "3. Calculate memory cost: Capacity × 16 × 16 × 4 bytes" >> "$RESULTS_FILE"
echo "4. Choose capacity where hit rate >70% and memory is acceptable" >> "$RESULTS_FILE"
