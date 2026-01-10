---
title: "Warp-Core Metrics Dashboard Guide"
summary: Prometheus metrics, Grafana dashboards, and alerts for adaptive epsilon and PQ cache monitoring
updated: 2025-10-28
---

# Warp-Core Metrics Dashboard Guide

**Purpose**: Configure observability for Warp-Core low-hanging fruit optimizations (Phase 14)  
**Target Audience**: SRE, DevOps, Performance Engineers  
**Metrics Available**: Adaptive epsilon (hot/cold ranges), PQ cache (hit rate, evictions)

---

## 📊 **Available Prometheus Metrics**

### **Adaptive Epsilon Metrics** (Y-Index Optimization)

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `warp_adaptive_epsilon_hot_ranges` | Gauge | `store` | Number of hot Y-index ranges (tight epsilon bounds) |
| `warp_adaptive_epsilon_cold_ranges` | Gauge | `store` | Number of cold Y-index ranges (loose epsilon bounds) |
| `warp_adaptive_epsilon_total_ranges` | Gauge | `store` | Total tracked Y-index ranges |
| `warp_adaptive_epsilon_avg_hot_hits` | Gauge | `store` | Average query count for hot ranges |
| `warp_adaptive_epsilon_avg_cold_hits` | Gauge | `store` | Average query count for cold ranges |
| `warp_adaptive_epsilon_last_update_timestamp` | Gauge | `store` | Unix timestamp of last adaptation cycle |

**Research Foundation**: Sig2Model (arXiv:2509.20781) - Dynamic error bounds for learned indexes

**Performance Impact**:
- Hot ranges: 2-3× query speedup (ε ↓ 75%)
- Cold ranges: Memory savings (ε ↑ 100%)
- Adaptation window: 1000 queries (rolling statistics)

---

### **PQ Cache Metrics** (Centroid Warmup Cache)

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `warp_pq_cache_size` | Gauge | `store` | Current number of cached centroids |
| `warp_pq_cache_capacity` | Gauge | `store` | Maximum cache capacity |
| `warp_pq_cache_hit_rate` | Gauge | `store` | Cache hit rate (0.0-1.0) |
| `warp_pq_cache_hits_total` | Gauge | `store` | Total cache hits since process start |
| `warp_pq_cache_misses_total` | Gauge | `store` | Total cache misses since process start |
| `warp_pq_cache_evictions_total` | Gauge | `store` | Total LRU evictions since process start |

**Research Foundation**: REIS (arXiv:2506.16444), NDSEARCH (arXiv:2312.03141) - Cache-aware centroid placement

**Performance Impact**:
- Cache hit: ~2 cycles (L1 load)
- Cache miss: ~200 cycles (DRAM load)
- Target hit rate: 70-90% for Zipfian workloads

---

## 🎨 **Grafana Dashboard Configuration**

### **Dashboard: Warp-Core Performance**

**Import JSON**: `deploy/dashboards/warp_core_performance.json` (to be created)

**Panels**:

#### **1. Adaptive Epsilon Hot/Cold Distribution**
```promql
# Panel type: Graph (time series)
# Title: "Y-Index Range Classification"

# Hot ranges (green)
warp_adaptive_epsilon_hot_ranges{store=~"$store"}

# Cold ranges (blue)
warp_adaptive_epsilon_cold_ranges{store=~"$store"}

# Total ranges (grey)
warp_adaptive_epsilon_total_ranges{store=~"$store"}
```

**Expected Pattern**:
- **Zipfian workload**: 10% hot, 90% cold (default threshold)
- **Uniform workload**: ~50% hot, ~50% cold (consider disabling adaptive)
- **Alert**: If hot ranges > 50%, increase `hotThreshold` or tune query distribution

---

#### **2. Adaptive Epsilon Query Distribution**
```promql
# Panel type: Bar gauge
# Title: "Hot vs Cold Range Query Load"

# Hot range load
warp_adaptive_epsilon_avg_hot_hits{store=~"$store"}

# Cold range load
warp_adaptive_epsilon_avg_cold_hits{store=~"$store"}
```

**Expected Ratio**:
- **Healthy**: Hot avg hits >> Cold avg hits (e.g., 100:10)
- **Alert**: If ratio < 2:1, adaptive epsilon not effective (disable it)

---

#### **3. PQ Cache Hit Rate**
```promql
# Panel type: Gauge (single stat)
# Title: "PQ Cache Hit Rate"
# Thresholds: 0.7 (yellow), 0.8 (green)

warp_pq_cache_hit_rate{store=~"$store"}
```

**Target Hit Rates**:
- **Excellent**: >80% (cache is well-sized)
- **Good**: 70-80% (acceptable performance)
- **Poor**: <70% (increase `WARP_PQ_CACHE_CAPACITY`)

---

#### **4. PQ Cache Size vs Capacity**
```promql
# Panel type: Graph (time series)
# Title: "PQ Cache Utilization"

# Current size (filled area)
warp_pq_cache_size{store=~"$store"}

# Configured capacity (dashed line)
warp_pq_cache_capacity{store=~"$store"}
```

**Expected Pattern**:
- Cache fills to capacity quickly (first 1000 queries)
- Plateaus at capacity (LRU eviction kicks in)
- **Alert**: If size never reaches capacity, cache is oversized

---

#### **5. PQ Cache Eviction Rate**
```promql
# Panel type: Graph (time series)
# Title: "PQ Cache Evictions per Second"

rate(warp_pq_cache_evictions_total{store=~"$store"}[5m])
```

**Expected Rates**:
- **Low eviction** (<10/sec): Cache capacity is sufficient
- **High eviction** (>100/sec): Consider increasing capacity
- **Alert**: Sustained >1000/sec evictions → severe cache thrashing

---

#### **6. Adaptive Epsilon Adaptation Lag**
```promql
# Panel type: Graph (time series)
# Title: "Time Since Last Adaptation"

time() - warp_adaptive_epsilon_last_update_timestamp{store=~"$store"}
```

**Expected Lag**:
- **Normal**: <60 seconds (adaptation window = 1000 queries)
- **Slow queries**: 60-300 seconds (low query rate)
- **Alert**: >600 seconds → adaptation stalled (check query load)

---

## 🚨 **Recommended Alerts**

### **Alert: Low PQ Cache Hit Rate**

```yaml
# File: deploy/alerts/warp_core_alerts.yml

groups:
  - name: warp_core_performance
    interval: 60s
    rules:
      - alert: WarpPQCacheHitRateLow
        expr: warp_pq_cache_hit_rate < 0.7
        for: 5m
        labels:
          severity: warning
          component: warp_core
        annotations:
          summary: "PQ cache hit rate below 70% on {{ $labels.store }}"
          description: |
            Current hit rate: {{ $value | humanizePercentage }}
            
            Impact: Queries hitting DRAM instead of L1 cache (~100× slower)
            
            Remediation:
            1. Check current capacity: `WARP_PQ_CACHE_CAPACITY`
            2. Increase to 512 or 1024 centroids
            3. Monitor hit rate improvement
            
            Query to investigate:
            ```
            warp_pq_cache_hits_total{store="{{ $labels.store }}"} /
            (warp_pq_cache_hits_total{store="{{ $labels.store }}"} +
             warp_pq_cache_misses_total{store="{{ $labels.store }}"})
            ```
```

---

### **Alert: High PQ Cache Eviction Rate**

```yaml
      - alert: WarpPQCacheEvictionRateHigh
        expr: rate(warp_pq_cache_evictions_total[5m]) > 100
        for: 10m
        labels:
          severity: warning
          component: warp_core
        annotations:
          summary: "PQ cache eviction rate >100/sec on {{ $labels.store }}"
          description: |
            Current eviction rate: {{ $value | printf "%.1f" }}/sec
            
            Impact: Cache thrashing → reduced hit rate → slower queries
            
            Remediation:
            1. Check cache capacity: `warp_pq_cache_capacity`
            2. Increase by 2× (e.g., 256 → 512)
            3. Monitor eviction rate and hit rate
```

---

### **Alert: Adaptive Epsilon Ineffective**

```yaml
      - alert: WarpAdaptiveEpsilonIneffective
        expr: |
          (warp_adaptive_epsilon_avg_hot_hits /
           warp_adaptive_epsilon_avg_cold_hits) < 2
        for: 15m
        labels:
          severity: info
          component: warp_core
        annotations:
          summary: "Adaptive epsilon not providing benefit on {{ $labels.store }}"
          description: |
            Hot/Cold ratio: {{ $value | printf "%.2f" }}:1 (target: >2:1)
            
            Likely causes:
            - Uniform query distribution (no hot spots)
            - Threshold too aggressive (too many hot ranges)
            
            Remediation:
            1. Check query distribution (should be Zipfian/power-law)
            2. Disable adaptive: `WARP_Y_INDEX_ADAPTIVE_EPSILON=false`
            3. Or tune threshold: Increase from 0.9 to 0.95 (top 5% hot)
```

---

### **Alert: Adaptive Epsilon Adaptation Stalled**

```yaml
      - alert: WarpAdaptiveEpsilonStalled
        expr: (time() - warp_adaptive_epsilon_last_update_timestamp) > 600
        for: 5m
        labels:
          severity: warning
          component: warp_core
        annotations:
          summary: "Adaptive epsilon hasn't adapted in 10min on {{ $labels.store }}"
          description: |
            Time since last update: {{ $value | humanizeDuration }}
            
            Likely causes:
            - Low query rate (<100 queries/10min)
            - Adaptation disabled
            - Internal error
            
            Remediation:
            1. Check query load: Is the store receiving queries?
            2. Check logs for errors in adaptive epsilon module
            3. Verify `WARP_Y_INDEX_ADAPTIVE_EPSILON=true`
```

---

## 🔧 **Tuning Guide**

### **PQ Cache Capacity Tuning**

**Baseline Measurement**:
```bash
# 1. Start with default (256 centroids)
WARP_PQ_CACHE_CAPACITY=256 ./fluxibri up

# 2. Run representative workload (1000+ queries)
for i in {1..1000}; do
    ./fluxibri ask "query $i"
done

# 3. Check hit rate
curl -s http://localhost:9090/metrics | grep warp_pq_cache_hit_rate
# Example output: warp_pq_cache_hit_rate{store="..."} 0.72
```

**Tuning Steps**:

| Hit Rate | Action | Expected Improvement |
|----------|--------|---------------------|
| <60% | Double capacity (256 → 512) | +15-20% hit rate |
| 60-70% | Increase 50% (256 → 384) | +5-10% hit rate |
| 70-80% | **Optimal** - no change | N/A |
| >80% | Consider reducing (save memory) | -5% hit rate, -50% memory |

**Memory Cost**:
```
Memory = Capacity × M × SubDims × sizeof(float32)
       = 256 × 16 × 16 × 4 bytes
       = 256 KB (for typical config)
```

---

### **Adaptive Epsilon Hot Threshold Tuning**

**Default**: 90th percentile (top 10% are hot)

**Workload-Specific Tuning**:

```go
// In Store initialization or runtime
store.yIndexModule.adaptive.SetHotThreshold(0.95) // Top 5% hot (more aggressive)
store.yIndexModule.adaptive.SetHotThreshold(0.80) // Top 20% hot (more relaxed)
```

**Tuning Decision Tree**:

1. **Check hot/cold ratio** (from metrics):
   ```promql
   warp_adaptive_epsilon_hot_ranges / warp_adaptive_epsilon_total_ranges
   ```

2. **If ratio > 0.20** (>20% hot):
   - Too many hot ranges → wasted tight bounds
   - **Action**: Increase threshold to 0.95 (top 5%)

3. **If ratio < 0.05** (<5% hot):
   - Too few hot ranges → missing optimization opportunities
   - **Action**: Decrease threshold to 0.85 (top 15%)

4. **If hot avg hits / cold avg hits < 2**:
   - Uniform distribution → adaptive epsilon not helpful
   - **Action**: Disable with `WARP_Y_INDEX_ADAPTIVE_EPSILON=false`

---

## 📈 **Performance Baseline Benchmarks**

Run these benchmarks to establish baseline metrics before tuning:

```bash
# Benchmark 1: PQ Cache Effectiveness
go test -bench=BenchmarkPQDistance -benchmem ./pkg/warpstore/compress/
# Look for: ~100ns/op with cache, ~1000ns/op without

# Benchmark 2: Adaptive Epsilon Impact
WARP_Y_INDEX_ADAPTIVE_EPSILON=true go test -bench=BenchmarkYIndexSearch \
    -benchtime=10s ./pkg/warpstore/index/
WARP_Y_INDEX_ADAPTIVE_EPSILON=false go test -bench=BenchmarkYIndexSearch \
    -benchtime=10s ./pkg/warpstore/index/
# Compare: Adaptive should be 2-3× faster for hot ranges

# Benchmark 3: End-to-End Query Latency
WARP_PQ_CACHE_CAPACITY=0 go test -bench=BenchmarkQuery -benchtime=1000x \
    ./pkg/warpstore/
WARP_PQ_CACHE_CAPACITY=256 go test -bench=BenchmarkQuery -benchtime=1000x \
    ./pkg/warpstore/
# Compare: Cache should reduce P95 latency by 10-20%
```

---

## 🎯 **Success Criteria**

**Production-Ready Metrics**:
- ✅ PQ cache hit rate: >70% (target: 75-85%)
- ✅ Adaptive epsilon hot/cold ratio: 5-15% hot (default: 10%)
- ✅ Adaptive epsilon avg hot hits: >10× cold avg hits
- ✅ PQ cache eviction rate: <50/sec (sustainable)
- ✅ Adaptive epsilon adaptation lag: <60sec (responsive)

**Alert Coverage**:
- ✅ Low cache hit rate (critical for performance)
- ✅ High eviction rate (indicates capacity issues)
- ✅ Ineffective adaptation (uniform workload detection)
- ✅ Stalled adaptation (monitors query load)

---

## 🔗 **Related Documentation**

- **Research Summary**: `docs/4_explanation/warp_core/Warp_Core_Research_Implementation_Summary_2025-10-28.md`
- **Mathematical Foundation**: `docs/4_explanation/warp_core/warp_core_system_optimizations_mathematical_foundation.md`
- **CHANGELOG**: `CHANGELOG.md` (entries from 2025-10-28)
- **Code Review**: `docs/STRATEGIC_ASSESSMENT_2025-10-28.md` (Performance section)

---

**Last Updated**: 2025-10-28  
**Metrics Version**: v1.0 (Phase 14 low-hanging fruits)  
**Next Review**: After 1 week of production data collection
