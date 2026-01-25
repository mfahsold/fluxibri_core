---
title: "Metadata & Multi-Stage Refinement Quick Start"
updated: 2026-01-09
---

# Metadata & Multi-Stage Refinement Quick Start

# # 🎯 What's New

Two major features are now integrated into the dev stack:

# ## 1. **Document Metadata System**

-   ✅ Filenames automatically extracted and humanized
-   ✅ Sources show meaningful titles instead of `warp_16383`
-   ✅ Example: `2019-02-18_company_history_timeline.txt` →
    `"Company History Timeline"`

# ## 2. **Multi-Stage Refinement Pipeline**

-   ✅ 8D PCA (instead of 3D) for better semantic preservation
-   ✅ IVF index for 100× faster coarse search
-   ✅ PQ (Product Quantization) refinement for 60-75% recall
-   ✅ Optional vector refinement for 85-95% recall
-   ✅ Configurable via environment variables

# # 🚀 Quick Start

# ## Prerequisites

Services should be running:

``` bash
./fluxibri up --non-interactive
```

# ## Option 1: Full Test Suite (Recommended)

Run the complete test pipeline:

``` bash
./scripts/test_metadata_refinement.sh full
```

This will: 1. ✅ Check current configuration 2. ✅ Reset and rebuild
Warp-Core with metadata 3. ✅ Test metadata extraction 4. ✅ Test ask
command with meaningful source titles

# ## Option 2: Individual Commands

``` bash
# Show current configuration
./scripts/test_metadata_refinement.sh config

# Rebuild Warp-Core with new settings
./scripts/test_metadata_refinement.sh rebuild

# Test metadata extraction
./scripts/test_metadata_refinement.sh metadata

# Test ask command (check sources)
./scripts/test_metadata_refinement.sh ask "what is our company history?"

# Benchmark different configurations
./scripts/test_metadata_refinement.sh benchmark
```

# # 📊 Expected Results

# ## Before (without metadata):

    **Sources:**
    [1] Document warp_16383
    [2] Document warp_16384
    [3] Document warp_16385

# ## After (with metadata):

    **Sources:**
    [1] Company History Timeline
    [2] Board Minutes Q1 2020
    [3] Strategy Offsite Summary

# # ⚙️ Configuration

All features are enabled by default in `.env`:

# ## Core Settings (Activated)

``` bash
# PCA Dimensionality: 8D for balanced recall/speed
WARP_PCA_COMPONENTS=8

# IVF Index: Coarse search optimization
WARP_Y_INDEX_MODE=quantised
WARP_Y_INDEX_NPROBE=32

# Multi-Stage Refinement
WARP_REFINEMENT_MODE=pq_then_ycbr
WARP_PQ_REFINEMENT=1
WARP_PQ_SUBSPACES=8
WARP_REFINEMENT_DIM=32
```

# ## Performance Profiles

# ### 🏃 Fast (Current Default)

``` bash
WARP_PCA_COMPONENTS=8
WARP_REFINEMENT_MODE=pq_then_ycbr
WARP_Y_INDEX_NPROBE=32
```

-   **Recall**: \~60-75%
-   **Latency**: \~2-3ms
-   **Memory**: \~50 MB per 1M vectors

# ### ⚖️ Balanced

``` bash
WARP_PCA_COMPONENTS=16
WARP_REFINEMENT_MODE=pq_then_ycbr
WARP_Y_INDEX_NPROBE=64
```

-   **Recall**: \~75-85%
-   **Latency**: \~5-8ms
-   **Memory**: \~100 MB per 1M vectors

# ### 🎯 Best Quality

``` bash
WARP_PCA_COMPONENTS=16
WARP_REFINEMENT_MODE=vector_then_pq
WARP_Y_INDEX_NPROBE=128
```

-   **Recall**: \~85-95%
-   **Latency**: \~10-15ms
-   **Memory**: \~200 MB per 1M vectors

# # 🧪 Testing Specific Features

# ## Test Metadata Only

``` bash
# Check if metadata is stored
go run -tags warp_core ./cmd/warpinspect \
  --path context_builder/llama_index.warp.gob | head -30

# Test ask command
./fluxibri ask "what is our company history?" --no-progress
```

# ## Test Different Refinement Modes

# ### PQ Only (Fast)

``` bash
export WARP_REFINEMENT_MODE=pq_only
./scripts/test_metadata_refinement.sh rebuild
./scripts/test_metadata_refinement.sh ask "test query"
```

# ### Vector Refinement (Best Quality)

``` bash
export WARP_REFINEMENT_MODE=vector_then_pq
./scripts/test_metadata_refinement.sh rebuild
./scripts/test_metadata_refinement.sh ask "test query"
```

# ## Benchmark Configurations

``` bash
# Baseline (3D, no refinement)
export WARP_PCA_COMPONENTS=3
export WARP_PQ_REFINEMENT=0
./scripts/test_metadata_refinement.sh rebuild
# Run your queries and note latency/recall

# Optimized (8D + PQ)
export WARP_PCA_COMPONENTS=8
export WARP_PQ_REFINEMENT=1
./scripts/test_metadata_refinement.sh rebuild
# Compare results
```

# # 🔍 Troubleshooting

# ## Issue: Sources still show IDs instead of titles

**Cause**: Warp-Core not rebuilt with metadata

**Solution**:

``` bash
./scripts/reset_warp_core.sh --dry-run
./scripts/reset_warp_core.sh --rebuild --verbose
```

Run the dry run first to see which cache files will be removed before
you trigger a rebuild.

# ## Issue: Low recall (\< 50%)

**Try these in order**:

1.  **Increase IVF probe count**:

    ``` bash
    export WARP_Y_INDEX_NPROBE=64  # or 128
    ```

2.  **Enable PQ refinement**:

    ``` bash
    export WARP_PQ_REFINEMENT=1
    export WARP_REFINEMENT_MODE=pq_then_ycbr
    ```

3.  **Increase PCA dimensions**:

    ``` bash
    export WARP_PCA_COMPONENTS=16
    ```

4.  **Enable vector refinement** (highest quality):

    ``` bash
    export WARP_REFINEMENT_DIM=32
    export WARP_REFINEMENT_MODE=vector_then_pq
    ```

# ## Issue: Too slow (\> 10ms per query)

**Try these**:

1.  **Reduce IVF probe count**:

    ``` bash
    export WARP_Y_INDEX_NPROBE=16
    ```

2.  **Switch to PQ-only refinement**:

    ``` bash
    export WARP_REFINEMENT_MODE=pq_only
    ```

3.  **Reduce PCA dimensions**:

    ``` bash
    export WARP_PCA_COMPONENTS=3
    ```

# # 📈 Monitoring

# ## Check Current Configuration

``` bash
./scripts/test_metadata_refinement.sh config
```

# ## View Warp-Core Stats

``` bash
# Inspect store details
go run -tags warp_core ./cmd/warpinspect \
  --path context_builder/llama_index.warp.gob

# Check retrieval metrics (if Prometheus enabled)
curl http://localhost:${PROM_PORT:-8000}/metrics | grep warp
```

# # 🎓 Learn More

-   **Architecture**: `docs/4_explanation/concepts/Warp_Core_Performance.md`
-   **Environment Variables**:
    `docs/3_reference/Environment_Variables.md`
-   **Benchmarks**:
    `docs/3_reference/performance/SIFT1M_Benchmark_Performance_Analysis.md`

# # ✅ Verification Checklist

After running the test suite, verify:

-   [ ] Warp-Core rebuilt successfully
-   [ ] Metadata extracted (humanized filenames visible)
-   [ ] Ask command shows source titles (not IDs)
-   [ ] Recall improved (if benchmarked)
-   [ ] Latency acceptable for use case

# # 🚦 Next Steps

1.  **Run full test**: `./scripts/test_metadata_refinement.sh full`
2.  **Verify sources** show meaningful titles
3.  **Tune configuration** based on your recall/latency requirements
4.  **Benchmark** with real queries from your domain
5.  **Adjust settings** iteratively until satisfied

------------------------------------------------------------------------

**Questions?** Check `AGENTS.md` or the technical documentation.
