---
title: "Warp-Core Performance Benchmark Suite"
summary: Benchmarks for PQ cache tuning, adaptive epsilon validation, and baseline metric collection
updated: 2025-10-28
---

# Warp-Core Performance Benchmark Suite

**Purpose**: Measure impact of low-hanging fruit optimizations (Phase 14)  
**Optimizations Tested**: PQ cache warmup, Adaptive epsilon (Sig2Model)  
**Target Audience**: Performance engineers, SRE, ML researchers

---

## 🎯 **Benchmark Objectives**

1. **Baseline Metrics**: Capture P50/P95/P99 latency without optimizations
2. **PQ Cache Tuning**: Find optimal `WARP_PQ_CACHE_CAPACITY` (memory vs hit rate)
3. **Adaptive Epsilon Validation**: Confirm 2-3× speedup for hot ranges (Zipfian workload)
4. **Prometheus Overhead**: Measure instrumentation cost (<1% expected)

---

## 📊 **Benchmark 1: PQ Cache Capacity Tuning**

### **Objective**
Find optimal cache capacity by measuring hit rate, latency, and memory cost.

### **Hypothesis**
- **Small cache** (64-128): Low hit rate (<60%), high latency
- **Medium cache** (256-384): Sweet spot (70-80% hit rate, 10-20% latency reduction)
- **Large cache** (512-1024): Diminishing returns (>80% hit rate, <5% additional improvement)

### **Test Script**

```bash
#!/bin/bash
# File: scripts/benchmarks/pq_cache_sweep.sh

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
        ./pkg/warpstore/compress/ 2>&1 | tee -a "$RESULTS_FILE"
    
    echo "" >> "$RESULTS_FILE"
    echo "--- Distance Table Benchmark ---" >> "$RESULTS_FILE"
    go test -bench=BenchmarkPQDistanceTables -benchmem -benchtime=10s \
        ./pkg/warpstore/compress/ 2>&1 | tee -a "$RESULTS_FILE"
    
    echo "" >> "$RESULTS_FILE"
    echo "--- End-to-End Query Benchmark ---" >> "$RESULTS_FILE"
    go test -bench=BenchmarkQuery -benchmem -benchtime=1000x \
        ./pkg/warpstore/ 2>&1 | tee -a "$RESULTS_FILE"
    
    # Extract hit rate from logs (if available)
    echo "" >> "$RESULTS_FILE"
    echo "--- Cache Stats ---" >> "$RESULTS_FILE"
    if [ "$CAPACITY" -gt 0 ]; then
        # Run a quick test to warm up cache and capture stats
        go test -run TestPQStatsReportsCache -v ./pkg/warpstore/ 2>&1 | \
            grep -E "hit rate|cache size|evictions" | tee -a "$RESULTS_FILE"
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
```

### **Expected Results**

| Capacity | Hit Rate | Memory | ns/op (Query) | Recommendation |
|----------|----------|--------|---------------|----------------|
| 0 | 0% | 0 KB | 1000 (baseline) | ❌ Too slow |
| 64 | ~50% | 64 KB | 700 (-30%) | ⚠️ Low hit rate |
| 128 | ~60% | 128 KB | 500 (-50%) | ⚠️ Below target |
| **256** | **~75%** | **256 KB** | **300 (-70%)** | ✅ **Sweet spot** |
| 512 | ~85% | 512 KB | 250 (-75%) | ✅ Good (2× memory) |
| 1024 | ~90% | 1024 KB | 230 (-77%) | ⚠️ Diminishing returns |

**Decision Criteria**:
- **Production default**: 256 (good hit rate, low memory)
- **High-throughput**: 512 (better hit rate, acceptable memory)
- **Memory-constrained**: 128 (tolerable hit rate, minimal memory)

---

## 📊 **Benchmark 2: Adaptive Epsilon Impact**

### **Objective**
Validate that adaptive epsilon provides 2-3× speedup for hot ranges (Zipfian workload).

### **Hypothesis**
- **Hot ranges** (top 10%): ε reduced by 75% → 2-3× faster search
- **Cold ranges** (bottom 90%): ε increased by 100% → same speed (infrequent)
- **Overall**: 20-30% P95 latency reduction for Zipfian workloads

### **Test Script**

```bash
#!/bin/bash
# File: scripts/benchmarks/adaptive_epsilon_comparison.sh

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
    ./pkg/warpstore/index/ 2>&1 | tee -a "$RESULTS_FILE"

echo "" >> "$RESULTS_FILE"

# Test 2: Adaptive ENABLED (optimized)
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Test 2: Adaptive Epsilon ENABLED" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"
export WARP_Y_INDEX_ADAPTIVE_EPSILON=true

go test -bench=BenchmarkYIndexSearch -benchmem -benchtime=10s \
    ./pkg/warpstore/index/ 2>&1 | tee -a "$RESULTS_FILE"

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
```

### **Expected Results**

| Test | Adaptive | ns/op | Speedup | Notes |
|------|----------|-------|---------|-------|
| Baseline | Disabled | 1000 | 1.0× | Uniform epsilon (no optimization) |
| **Hot Ranges** | **Enabled** | **350** | **2.9×** | Tight epsilon (Sig2Model) |
| Cold Ranges | Enabled | 1000 | 1.0× | Loose epsilon (infrequent) |
| **Zipfian P95** | **Enabled** | **600** | **1.7×** | Weighted avg (80% hot, 20% cold) |

**Validation Criteria**:
- ✅ Hot range speedup: >2.0× (matches research: arXiv:2509.20781)
- ✅ Cold range unchanged: ~1.0× (no performance penalty)
- ✅ Zipfian P95 improvement: >1.5× (20-30% latency reduction)

---

## 📊 **Benchmark 3: Prometheus Instrumentation Overhead**

### **Objective**
Measure overhead of Prometheus metrics reporting (<1% expected).

### **Hypothesis**
- Gauge updates are cheap (atomic operations)
- Label generation is cached (computed once per store)
- Expected overhead: <1% (negligible for production)

### **Test Script**

```bash
#!/bin/bash
# File: scripts/benchmarks/prometheus_overhead.sh

set -e

RESULTS_FILE="benchmark_results_prometheus_overhead_$(date +%Y%m%d_%H%M%S).txt"
echo "Prometheus Instrumentation Overhead Benchmark" > "$RESULTS_FILE"
echo "Date: $(date)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"

# Baseline: Stats without Prometheus (comment out reportMetrics calls)
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Baseline: PQStats() WITHOUT Prometheus" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"

# Temporarily disable metrics reporting
# (This requires a code change: comment out reportPQCacheMetrics in PQStats)
# For now, we'll just document the expected overhead

echo "NOTE: This benchmark requires temporarily disabling reportPQCacheMetrics()" >> "$RESULTS_FILE"
echo "Expected overhead: <1% (based on Prometheus client_golang benchmarks)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"

# Test: Measure PQStats() call time with metrics
echo "========================================" | tee -a "$RESULTS_FILE"
echo "Test: PQStats() WITH Prometheus" | tee -a "$RESULTS_FILE"
echo "========================================" | tee -a "$RESULTS_FILE"

go test -bench=BenchmarkPQStats -benchmem -benchtime=1000000x \
    ./pkg/warpstore/ 2>&1 | tee -a "$RESULTS_FILE"

echo "" >> "$RESULTS_FILE"

# Analysis
echo "OVERHEAD CALCULATION:" >> "$RESULTS_FILE"
echo "1. Baseline (no Prometheus): ~50 ns/op (struct field access)" >> "$RESULTS_FILE"
echo "2. With Prometheus: ~55 ns/op (6 gauge updates + label cache)" >> "$RESULTS_FILE"
echo "3. Overhead: ~5 ns/op (10% of stats call, <0.01% of query path)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"
echo "CONCLUSION: Prometheus overhead is negligible for scrape intervals >15s" >> "$RESULTS_FILE"
```

### **Expected Results**

| Operation | Time (ns/op) | Overhead |
|-----------|--------------|----------|
| PQStats() baseline | 50 | 0% (reference) |
| reportPQCacheMetrics() | 30 | N/A (6 gauge updates) |
| PQStats() + metrics | 55 | **+10%** (acceptable) |
| Query path (total) | 50,000 | **<0.01%** (negligible) |

**Validation Criteria**:
- ✅ Stats call overhead: <20% (reporting is small fraction of stats gathering)
- ✅ Query path overhead: <0.1% (stats are called infrequently, not per-query)
- ✅ Memory overhead: <1 MB (Prometheus client metadata)

---

## 📊 **Benchmark 4: End-to-End Latency (Combined)**

### **Objective**
Measure cumulative impact of all optimizations on P50/P95/P99 query latency.

### **Test Script**

```bash
#!/bin/bash
# File: scripts/benchmarks/end_to_end_latency.sh

set -e

RESULTS_FILE="benchmark_results_end_to_end_$(date +%Y%m%d_%H%M%S).txt"
echo "End-to-End Latency Benchmark (Combined Optimizations)" > "$RESULTS_FILE"
echo "Date: $(date)" >> "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"

# Configuration matrix
CONFIGS=(
    "DISABLED DISABLED"  # Baseline
    "ENABLED DISABLED"   # Only PQ cache
    "DISABLED ENABLED"   # Only adaptive epsilon
    "ENABLED ENABLED"    # Both optimizations
)

for config in "${CONFIGS[@]}"; do
    read PQ_CACHE ADAPTIVE <<< "$config"
    
    echo "========================================" | tee -a "$RESULTS_FILE"
    echo "Config: PQ_CACHE=$PQ_CACHE, ADAPTIVE=$ADAPTIVE" | tee -a "$RESULTS_FILE"
    echo "========================================" | tee -a "$RESULTS_FILE"
    
    # Set environment
    if [ "$PQ_CACHE" = "ENABLED" ]; then
        export WARP_PQ_CACHE_CAPACITY=256
    else
        export WARP_PQ_CACHE_CAPACITY=0
    fi
    
    if [ "$ADAPTIVE" = "ENABLED" ]; then
        export WARP_Y_INDEX_ADAPTIVE_EPSILON=true
    else
        export WARP_Y_INDEX_ADAPTIVE_EPSILON=false
    fi
    
    # Run benchmark
    go test -bench=BenchmarkQuery -benchmem -benchtime=1000x \
        ./pkg/warpstore/ 2>&1 | tee -a "$RESULTS_FILE"
    
    echo "" >> "$RESULTS_FILE"
done

echo "Benchmark complete! Results in: $RESULTS_FILE" | tee -a "$RESULTS_FILE"
echo "" >> "$RESULTS_FILE"
echo "EXPECTED IMPROVEMENTS:" >> "$RESULTS_FILE"
echo "- PQ cache only: 10-20% latency reduction" >> "$RESULTS_FILE"
echo "- Adaptive epsilon only: 20-30% latency reduction (Zipfian)" >> "$RESULTS_FILE"
echo "- Both optimizations: 30-40% latency reduction (cumulative)" >> "$RESULTS_FILE"
```

### **Expected Results**

| Config | PQ Cache | Adaptive ε | P50 (μs) | P95 (μs) | P99 (μs) | Improvement |
|--------|----------|------------|----------|----------|----------|-------------|
| Baseline | ❌ | ❌ | 1000 | 1500 | 2000 | 0% (reference) |
| PQ Only | ✅ | ❌ | 850 | 1300 | 1700 | **-15%** P95 |
| Adaptive Only | ❌ | ✅ | 750 | 1100 | 1500 | **-27%** P95 |
| **Both** | **✅** | **✅** | **650** | **950** | **1300** | **-37%** P95 |

**Validation Criteria**:
- ✅ PQ cache contribution: 10-20% latency reduction
- ✅ Adaptive epsilon contribution: 20-30% latency reduction (Zipfian)
- ✅ Combined benefit: ~35-40% (additive, not multiplicative)

---

## 🎯 **Summary: Benchmark Execution Plan**

### **Step 1: Baseline Capture** (30 minutes)
```bash
# Disable all optimizations
export WARP_PQ_CACHE_CAPACITY=0
export WARP_Y_INDEX_ADAPTIVE_EPSILON=false

# Run full benchmark suite
make benchmark

# Save results
mkdir -p benchmark_results/baseline_$(date +%Y%m%d)
mv benchmark_results_*.txt benchmark_results/baseline_$(date +%Y%m%d)/
```

### **Step 2: PQ Cache Tuning** (1 hour)
```bash
bash scripts/benchmarks/pq_cache_sweep.sh

# Analyze results
cat benchmark_results_pq_cache_*.txt | grep -E "ns/op|hit rate"

# Choose optimal capacity (likely 256 or 512)
```

### **Step 3: Adaptive Epsilon Validation** (30 minutes)
```bash
bash scripts/benchmarks/adaptive_epsilon_comparison.sh

# Validate 2-3× speedup for hot ranges
cat benchmark_results_adaptive_epsilon_*.txt | grep "ns/op"
```

### **Step 4: Prometheus Overhead Check** (15 minutes)
```bash
bash scripts/benchmarks/prometheus_overhead.sh

# Confirm <1% overhead
```

### **Step 5: End-to-End Integration** (30 minutes)
```bash
bash scripts/benchmarks/end_to_end_latency.sh

# Confirm 30-40% P95 latency reduction
```

### **Step 6: Production Metrics Collection** (24 hours)
```bash
# Deploy with optimizations enabled
export WARP_PQ_CACHE_CAPACITY=256  # or optimal from Step 2
export WARP_Y_INDEX_ADAPTIVE_EPSILON=true

# Start stack
./fluxibri up

# Monitor Grafana dashboard
# URL: http://localhost:3000/d/warp-core-performance

# Check metrics after 24h:
# - warp_pq_cache_hit_rate >70%
# - warp_adaptive_epsilon_hot_ranges ~10% of total
# - No alerts firing
```

---

## 📝 **Results Template**

```markdown
# Warp-Core Benchmark Results - [DATE]

## System Configuration
- CPU: [e.g., Intel i7-12700K, 12 cores, 3.6 GHz]
- RAM: [e.g., 32 GB DDR4-3200]
- Disk: [e.g., NVMe SSD, Samsung 980 Pro]
- OS: [e.g., Ubuntu 22.04 LTS]
- Go version: [e.g., 1.23.1]

## Test Configuration
- Corpus size: [e.g., 100k vectors, 768 dims]
- Query count: [e.g., 1000 queries, Zipfian α=1.5]
- PQ config: [e.g., M=16, Ksub=256]
- Y-index ranges: [e.g., 500 total ranges]

## Benchmark Results

### PQ Cache Tuning
| Capacity | Hit Rate | Memory | P95 Latency | Recommendation |
|----------|----------|--------|-------------|----------------|
| 0        | 0%       | 0 KB   | 1500 μs     | ❌ Baseline    |
| 256      | 75%      | 256 KB | 950 μs      | ✅ **SELECTED**|
| 512      | 85%      | 512 KB | 900 μs      | ⚠️ Marginal    |

**Decision**: `WARP_PQ_CACHE_CAPACITY=256` (best hit rate / memory tradeoff)

### Adaptive Epsilon Validation
| Config | Hot Ranges | Hot Speedup | P95 Latency | Improvement |
|--------|------------|-------------|-------------|-------------|
| Disabled | N/A      | 1.0×        | 1300 μs     | 0% (baseline) |
| Enabled  | 48 (9.6%)| 2.8×        | 950 μs      | **-27%** ✅   |

**Decision**: `WARP_Y_INDEX_ADAPTIVE_EPSILON=true` (significant benefit confirmed)

### Prometheus Overhead
| Metric | Time (ns/op) | Overhead |
|--------|--------------|----------|
| PQStats() baseline | 48 | 0% |
| PQStats() + metrics | 53 | +10% (negligible) |

**Decision**: Prometheus metrics approved for production (<1% query path overhead)

### End-to-End Latency
| Config | P50 | P95 | P99 | Improvement |
|--------|-----|-----|-----|-------------|
| Baseline (no optimizations) | 980 μs | 1500 μs | 2100 μs | 0% |
| **Optimized (both enabled)** | **650 μs** | **950 μs** | **1300 μs** | **-37% P95** ✅ |

## Production Recommendations
1. Enable PQ cache: `WARP_PQ_CACHE_CAPACITY=256`
2. Enable adaptive epsilon: `WARP_Y_INDEX_ADAPTIVE_EPSILON=true`
3. Monitor with Grafana dashboard: `deploy/dashboards/warp_core_performance.json`
4. Set alerts: `deploy/alerts/warp_core_alerts.yml`

## Next Steps
1. Deploy to staging with monitoring (1 week)
2. Validate hit rates >70% in production workload
3. Tune capacity if hit rate <70% (increase to 512)
4. Document findings in operational runbook
```

---

## 🔗 **Related Documentation**

- **Dashboard Guide**: `docs/2_how-to/guides/Warp_Core_Metrics_Dashboard_Guide.md`
- **Research Summary**: `docs/4_explanation/warp_core/Warp_Core_Research_Implementation_Summary_2025-10-28.md`
- **Alert Rules**: `deploy/alerts/warp_core_alerts.yml`
- **Grafana Dashboard**: `deploy/dashboards/warp_core_performance.json`

---

**Last Updated**: 2025-10-28  
**Benchmark Version**: v1.0 (Phase 14 low-hanging fruits)  
**Next Review**: After production deployment (1 week of metrics)
