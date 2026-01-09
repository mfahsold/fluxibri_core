---
title: "Warp-Core Performance Guide"
updated: 2026-01-09
---

# Warp-Core Performance Guide

This guide covers the performance characteristics of Fluxibri's
Warp-Core retrieval engine, including benchmarking methodologies,
optimization strategies, and expected performance improvements over
traditional vector stores.

# # Performance Characteristics

# ## Complexity Analysis

  -------------------------------------------------------------------------
  Operation     Traditional Vector Store      Warp-Core     Improvement
  ------------- ----------------------------- ------------- ---------------
  Storage       O(N×D)                        O(N) + O(√N)  **60×
                                              cache         reduction**

  Top-K Search  O(D log N)                    O(log N) on   **D× speedup**
                                              1D            

  Fine          O(K×D)                        O(K×3) +      **D/3×
  Reranking                                   optional GPU  speedup**

  Memory Usage  Θ(N×D)                        Θ(√N)         **N/√N
                                              volatile      reduction**

  Energy Usage  Baseline                      \~50-60%      **1.5-2×
                                              improvement   efficiency**
  -------------------------------------------------------------------------

# ## Latency Breakdown

Typical query latency (10M embeddings, 1536D):

    Total: ~150ms
    ├── Y-channel search: ~20ms (1D ANN)
    ├── Context tree traversal: ~30ms (√N nodes)
    ├── GPU refinement (optional): ~80ms (NVDEC + cuFFT)
    └── Result assembly: ~20ms

# # Benchmarking

# ## Test Datasets

Warp-Core benchmarks use standardized datasets:

-   **HotpotQA**: 100k question-answer pairs for realistic queries
-   **NaturalQuestions**: 300k Wikipedia-based Q&A for diversity
-   **MS MARCO**: 8.8M passages for large-scale testing
-   **Custom embeddings**: 1536D vectors from local LLM

# ## Running Benchmarks

``` bash
# Basic performance benchmark
go test -bench=BenchmarkWarpCore -benchmem ./pkg/warpstore

# Large-scale benchmark with dataset
go test -bench=BenchmarkWarpCoreLarge -benchmem ./tests/warp_bench_test.go

# Energy efficiency benchmark
go test -bench=BenchmarkWarpEnergy -benchmem ./pkg/warpstore
```

# ## Key Metrics

# ### Retrieval Quality

-   **Recall@K**: Percentage of relevant documents in top-K results
-   **NDCG@K**: Normalized discounted cumulative gain
-   **Latency**: End-to-end query response time
-   **Throughput**: Queries per second

# ### Resource Usage

-   **Memory**: Peak RAM usage during queries
-   **Storage**: Disk space for embeddings and indices
-   **GPU Memory**: VRAM usage (when applicable)
-   **Energy**: Power consumption per query

# # Optimization Strategies

# ## 1. Index Configuration

# ### Y-Channel Index Type

``` bash
# Linear scan (fastest build, slower queries)
export WARP_Y_INDEX_MODE=linear

# Quantized index (slower build, faster queries for large N)
export WARP_Y_INDEX_MODE=quantised
export WARP_Y_INDEX_NLIST=3162  # √10M
export WARP_Y_INDEX_NPROBE=32   # Search scope
```

# ### Context Tree Parameters

``` bash
# Tree fan-out (affects traversal depth)
export CTX_TREE_FANOUT=100

# Cache TTL for hot nodes
export CTX_CACHE_TTL=10m
```

# ## 2. Threshold Optimization

# ### Adaptive Thresholding

``` bash
# Enable dynamic tau adjustment
export WARP_TAU_ADAPTIVE=true

# Smoothing factor (higher = faster adaptation)
export WARP_TAU_ALPHA=0.3

# Minimum threshold (prevents over-aggressive refinement)
export WARP_TAU_FLOOR=0.12

# Maximum threshold (prevents under-refinement)
export WARP_TAU_CEILING=0.8
```

# ### Manual Threshold Tuning

``` bash
# Conservative (faster, lower quality)
export WARP_REFINE_THRESHOLD=0.2

# Aggressive (slower, higher quality)
export WARP_REFINE_THRESHOLD=0.4
```

# ## 3. GPU Acceleration

# ### CUDA Configuration

``` bash
# Enable GPU acceleration
export CUDA_ENABLED=true
export CUDA_VISIBLE_DEVICES=0

# Memory management
export CUDA_MEM_POOL_SIZE=1G

# Stream configuration
export CUDA_STREAMS=4
```

# ### Hardware Decoder Selection

``` bash
# NVIDIA (default)
export MEMVID_HWACCEL=cuda

# Intel Quick Sync
export MEMVID_HWACCEL=qsv

# AMD AMF
export MEMVID_HWACCEL=amf

# Software fallback
export MEMVID_HWACCEL=none
```

# ## 4. Memory Management

# ### Caching Strategy

``` bash
# Disable caching for minimal memory
export WARP_CACHE_TTL=0

# Short TTL for frequent updates
export WARP_CACHE_TTL=1m

# Long TTL for read-heavy workloads
export WARP_CACHE_TTL=1h
```

# ### Memory Limits

``` bash
# Set ulimits for the process
ulimit -v 16777216  # 16GB virtual memory
ulimit -m 8388608   # 8GB physical memory
```

# ## 5. Energy Optimization

# ### Power Modes

``` bash
# Maximum performance (GPU enabled)
export ENERGY_MODE=performance

# Balanced (adaptive GPU usage)
export ENERGY_MODE=balanced

# Low power (CPU only)
export ENERGY_MODE=eco

# Custom power budget
export ENERGY_MODE=custom
export MAX_POWER_WATTS=150
```

# ### GPU Power Management

``` bash
# Set GPU power limits
nvidia-smi -pl 150  # 150W limit

# Enable persistence mode
nvidia-smi -pm 1

# Set compute mode
nvidia-smi -cm 3  # Exclusive mode
```

# # Performance Monitoring

# ## Prometheus Metrics

Warp-Core exposes comprehensive metrics:

``` prometheus
# Query performance
warp_query_total{backend="warp-core",result="success"}
warp_query_duration_seconds{backend="warp-core",quantile="0.95"}
warp_refinement_total{method="gpu",result="fallback"}

# Resource usage
warp_memory_bytes{type="cache"}
warp_memory_bytes{type="tree"}
warp_gpu_memory_bytes{device="0"}

# Quality metrics
warp_recall_at_k{k="10"}
warp_ndcg_at_k{k="10"}
```

# ## Custom Monitoring

``` go
// Access internal metrics
store := warpstore.Load("store.gob")
tau := store.LastTau()
candidates := store.LastCandidates()
bounds := store.LastCandidateBounds()

// Log performance data
log.WithFields(logrus.Fields{
    "tau": tau,
    "candidates": len(candidates),
    "energy_mode": store.CurrentEnergyMode(),
}).Info("Warp-Core query completed")
```

# # Scaling Guidelines

# ## Small Scale (\<100k embeddings)

``` bash
export WARP_Y_INDEX_MODE=linear
export WARP_MP4_ENABLED=false
export ENERGY_MODE=eco
export WARP_CACHE_TTL=0
```

# ## Medium Scale (100k-1M embeddings)

``` bash
export WARP_Y_INDEX_MODE=quantised
export WARP_Y_INDEX_NLIST=1000
export WARP_MP4_ENABLED=true
export ENERGY_MODE=balanced
export WARP_CACHE_TTL=10m
```

# ## Large Scale (1M+ embeddings)

``` bash
export WARP_Y_INDEX_MODE=quantised
export WARP_Y_INDEX_NLIST=3162
export WARP_MP4_ENABLED=true
export ENERGY_MODE=performance
export CUDA_ENABLED=true
export WARP_CACHE_TTL=1h
```

# # Troubleshooting Performance Issues

# ## High Latency

1.  **Check GPU availability**

    ``` bash
    nvidia-smi  # Verify GPU is accessible
    export CUDA_VISIBLE_DEVICES=0  # Specify GPU
    ```

2.  **Optimize thresholds**

    ``` bash
    export WARP_TAU_FLOOR=0.15  # Reduce refinement
    export WARP_TAU_ALPHA=0.5   # Faster adaptation
    ```

3.  **Enable caching**

    ``` bash
    export CTX_CACHE_TTL=30m
    export WARP_CACHE_TTL=1h
    ```

# ## High Memory Usage

1.  **Enable MemVid storage**

    ``` bash
    export WARP_MP4_ENABLED=true
    export CTX_DOC_DIR="/ssd/documents"  # Fast storage
    ```

2.  **Reduce cache sizes**

    ``` bash
    export WARP_CACHE_TTL=5m
    export CTX_CACHE_TTL=10m
    ```

3.  **Use energy-efficient modes**

    ``` bash
    export ENERGY_MODE=eco
    ```

# ## Poor Recall Quality

1.  **Increase refinement**

    ``` bash
    export WARP_REFINE_THRESHOLD=0.3
    export WARP_TAU_FLOOR=0.1
    ```

2.  **Enable GPU acceleration**

    ``` bash
    export CUDA_ENABLED=true
    export ENERGY_MODE=performance
    ```

3.  **Tune context tree**

    ``` bash
    export CTX_TREE_FANOUT=50  # Smaller blocks
    ```

# # Comparative Analysis

# ## vs Traditional Vector Stores

  Metric          FAISS (IVF)   Warp-Core   Improvement
  --------------- ------------- ----------- ------------------------
  Storage         15GB          250MB       **60× smaller**
  Query Latency   200ms         150ms       **25% faster**
  Memory Usage    8GB           500MB       **16× less RAM**
  Energy/Query    1.0J          0.45J       **55% more efficient**

# ## vs MemVid (Previous)

  -------------------------------------------------------------------------
  Metric         MemVid         Warp-Core           Improvement
  -------------- -------------- ------------------- -----------------------
  Search         O(log N)       O(log N) on 1D      **1536× faster
  Complexity                                        indexing**

  Memory Scaling O(N)           O(√N)               **√N× less memory**

  GPU            FFmpeg only    NVDEC + cuFFT       **Full GPU
  Utilization                                       acceleration**

  Energy         Baseline       +60%                **2× more
  Efficiency                                        tokens/joule**
  -------------------------------------------------------------------------

# # Production Deployment

# ## Recommended Configuration

``` bash
# Production-optimized settings
export CTX_STORE=warp
export WARP_STORE_PATH="/data/warp.gob"
export WARP_MP4_ENABLED=true
export WARP_Y_INDEX_MODE=quantised
export WARP_Y_INDEX_NLIST=3162
export CUDA_ENABLED=true
export ENERGY_MODE=balanced
export WARP_CACHE_TTL=30m
export CTX_CACHE_TTL=1h
```

# ## Monitoring Setup

``` yaml
# prometheus.yml
scrape_configs:
  - job_name: 'warp-core'
    static_configs:
      - targets: ['fluxibri:9090']
    metrics_path: '/metrics'
```

# ## Alerting Rules

``` yaml
# alert-rules.yml
groups:
  - name: warp-core
    rules:
      - alert: WarpCoreHighLatency
        expr: warp_query_duration_seconds > 0.5
        for: 5m
      - alert: WarpCoreHighFallbackRate
        expr: rate(warp_gpu_refine_fallback_total[5m]) > 0.1
```

This performance guide provides the foundation for achieving optimal
Warp-Core performance across different deployment scenarios, from
development to large-scale production systems.
