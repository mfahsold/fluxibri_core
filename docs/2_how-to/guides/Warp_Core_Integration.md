---
title: "Warp-Core Integration Guide"
updated: 2026-01-09
---

# Warp-Core Integration Guide

This guide provides comprehensive instructions for integrating and using
Fluxibri's Warp-Core retrieval engine, which combines MemVid video
compression with advanced embedding techniques for highly efficient
semantic search.

# # Overview

Warp-Core is Fluxibri's next-generation retrieval engine that achieves
breakthrough efficiency through:

-   **60× storage compression** using YCbCr color space encoding
-   **Sub-linear O(√N) retrieval complexity** via hierarchical context
    trees
-   **GPU-accelerated refinement** for hardware decode when needed
-   **Energy-aware operation** with intelligent power management

# # Architecture

# ## Core Components

1.  **YCbCr Compression**: Embeds high-dimensional vectors into Y
    (luminance) + Cb/Cr (chrominance) components
2.  **√N Context Tree**: Hierarchical structure reducing search space
    from O(N) to O(√N)
3.  **MemVid Storage**: GPU-decodable MP4 format for compressed
    residuals
4.  **Adaptive Thresholding**: Dynamic tau adjustment based on query
    characteristics

# ## Data Flow

    Text Documents → Embeddings → PCA Split → Y Index + Cb/Cr MP4 → Query → Y Search → Optional GPU Refine → Results

# # Configuration

# ## Environment Variables

  --------------------------------------------------------------------------------
  Variable               Default                      Description
  ---------------------- ---------------------------- ----------------------------
  `CTX_STORE`            `warp`                       Backend selection (`warp`,
                                                      `memvid`, `redis`)

  `WARP_STORE_PATH`      `context_builder/warp.gob`   Path to Warp-Core store

  `WARP_MP4_ENABLED`     `true`                       Enable MemVid MP4 storage
                                                      for residuals

  `WARP_TAU_ADAPTIVE`    `true`                       Enable dynamic threshold
                                                      adjustment

  `WARP_TAU_ALPHA`       `0.3`                        Smoothing factor for tau
                                                      updates

  `CUDA_ENABLED`         `false`                      Enable GPU acceleration

  `ENERGY_MODE`          `balanced`                   Power management mode
  --------------------------------------------------------------------------------

# ## Build Tags

-   `warp_core`: Enable Warp-Core backend in retriever service
-   `memvid_cuda`: Enable CUDA-accelerated video decode
-   `memvid_bindings`: Use Rust MemVid binary instead of FFmpeg

# # Integration Steps

# ## 1. Enable Warp-Core Backend

Set the context store preference:

``` bash
export CTX_STORE=warp
export WARP_STORE_PATH="context_builder/warp.gob"
```

# ## 2. Build with Warp-Core Support

``` bash
# Enable Warp-Core backend
go build -tags warp_core ./cmd/fluxibri

# Enable GPU acceleration (optional)
go build -tags "warp_core,memvid_cuda" ./cmd/fluxibri
```

# ## 3. Initialize the Store

The Warp-Core store is automatically initialized when the retriever
service starts. It will:

-   Load existing store from `WARP_STORE_PATH` if available
-   Fall back gracefully to MemVid or Redis if Warp-Core unavailable
-   Build new store from context documents if none exists

# # Usage Examples

# ## Basic Retrieval

``` go
// Using the retriever service
service := retriever.NewService()
results, err := service.Retrieve(ctx, &pb.RetrievalRequest{
    QueryText: "machine learning algorithms",
    TopK: 10,
})
```

# ## Direct Store Access

``` go
// Load Warp-Core store directly
store, err := warpstore.Load("path/to/warp.gob")
if err != nil {
    log.Fatal(err)
}

// Query with embedding
embVec := embedText("your query")
tokenIDs, err := store.RetrieveTokens(embVec, 10)

// Get document content
documents := store.Segments(tokenIDs)
```

# ## GPU-Accelerated Search

``` go
// Enable GPU mode
store.SetEnergyMode("performance")

// Query will use GPU refinement when beneficial
results, err := store.RetrieveTokens(queryEmbedding, k)
```

# # Performance Tuning

# ## Memory Optimization

``` bash
# Reduce cache size for memory-constrained environments
export WARP_CACHE_TTL=5m

# Disable MemVid for faster startup (RAM-only residuals)
export WARP_MP4_ENABLED=false
```

# ## Energy Efficiency

``` bash
# Eco mode - disable GPU, use CPU-only refinement
export ENERGY_MODE=eco

# Performance mode - enable GPU when available
export ENERGY_MODE=performance
export CUDA_ENABLED=true
```

# ## Threshold Tuning

``` bash
# More aggressive refinement (higher precision, slower)
export WARP_TAU_FLOOR=0.2

# More conservative refinement (faster, lower precision)
export WARP_TAU_FLOOR=0.1

# Faster adaptation to query patterns
export WARP_TAU_ALPHA=0.5
```

# # Monitoring

# ## Metrics

Warp-Core exposes Prometheus metrics:

-   `warp_tau_adjust_total`: Threshold adaptation events
-   `warp_gpu_refine_seconds`: GPU refinement latency
-   `warp_gpu_refine_fallback_total`: Fallback to CPU count
-   `warp_context_tree_depth`: Tree traversal depth

# ## Logging

Enable debug logging for troubleshooting:

``` bash
export LOG_LEVEL=debug
# Watch for "warpstore" log entries
```

# # Troubleshooting

# ## Common Issues

1.  **"Warp-Core store not loaded"**
    - Check file permissions on `WARP_STORE_PATH`
    - Ensure context documents exist in `CTX_DOC_DIR`
    - Verify embedding service is available
2.  **GPU acceleration not working**
    - Confirm CUDA installation and drivers
    - Check `nvidia-smi` shows available GPUs
    - Verify build includes `memvid_cuda` tag
3.  **High memory usage**
    - Enable `WARP_MP4_ENABLED=true` for disk-based residuals
    - Reduce `WARP_CACHE_TTL` or disable caching
    - Use energy mode `eco` to limit GPU memory
4.  **Slow queries**
    - Increase `WARP_TAU_FLOOR` for less refinement
    - Enable GPU acceleration with `CUDA_ENABLED=true`
    - Check if context tree cache is populated

# ## Health Checks

``` bash
# Verify Warp-Core is active
curl http://localhost:8080/health

# Check metrics endpoint
curl http://localhost:9090/metrics | grep warp
```

# # Migration from MemVid

Warp-Core is designed as a drop-in replacement for MemVid:

1.  **Automatic Fallback**: System gracefully falls back to MemVid if
    Warp-Core unavailable
2.  **Same API**: Retriever service interface unchanged
3.  **Configuration Compatibility**: Existing `CTX_STORE=memvid`
    continues working

# ## Migration Steps

1.  Set `CTX_STORE=warp` to try Warp-Core
2.  Monitor performance and fallback rates
3.  Gradually enable GPU acceleration if beneficial
4.  Update documentation once stable

# # Best Practices

# ## Production Deployment

1.  **Start Conservative**: Use `ENERGY_MODE=eco` initially
2.  **Monitor Thoroughly**: Track all Warp-Core metrics
3.  **Backup Strategy**: Keep MemVid store as fallback
4.  **Gradual Rollout**: Enable per service instance

# ## Development

1.  **Use Build Tags**: Enable only needed features
2.  **Test Fallbacks**: Verify graceful degradation
3.  **Benchmark Locally**: Use realistic data sizes
4.  **Profile Memory**: Monitor RAM and GPU usage

# ## GPU Environments

1.  **Driver Updates**: Keep NVIDIA drivers current
2.  **Resource Limits**: Set appropriate CUDA memory limits
3.  **Error Handling**: Implement proper GPU error recovery
4.  **Monitoring**: Track GPU utilization and temperature

# # Advanced Configuration

# ## Custom Threshold Logic

``` go
// Implement custom tau adjustment
store.SetRefineThreshold(0.25)
store.SetEnergyMode("custom")
```

# ## Context Tree Customization

``` go
// Access tree for advanced operations
tree := store.ContextTree()
customCandidates := tree.CandidatesWithFilter(query, filterFunc)
```

# ## GPU Memory Management

``` go
// Monitor GPU memory usage
runtime.GC() // Trigger cleanup
store.SetEnergyMode("eco") // Reduce GPU usage
```

This integration guide provides everything needed to successfully deploy
and operate Warp-Core in production environments while maintaining
backward compatibility and graceful fallback mechanisms.
