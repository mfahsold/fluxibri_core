---
title: "Documentation Update Summary"
summary: Running log of documentation updates and outstanding gaps.
updated: 2025-10-30
---

# Documentation Update Summary

# # Overview

This document summarizes the major documentation updates completed on
October 1, 2025, to reflect recent codebase changes and new features.

# # New Documentation

# ## 1. Web Research Integration Guide

**File**: `docs/technical/guides/Web_Research_Integration.md`

Comprehensive guide covering: - SearxNG client configuration and usage -
Content extraction with readability algorithms - Security features
(script filtering, URL validation) - Caching and performance
optimization - Troubleshooting and monitoring

**Key Features Documented**: - Privacy-respecting metasearch via
SearxNG - Intelligent HTML parsing and cleaning - Automatic
query-triggered web research - Integration with orchestrator and
retrieval pipeline

# ## 2. Reranking Integration Guide

**File**: `docs/technical/guides/Reranking_Integration.md`

Detailed coverage of reranking strategies: - **Overlap Reranking**: Fast
lexical scoring (default) - **RRF (Reciprocal Rank Fusion)**:
Multi-source ranking combination - **ONNX Cross-Encoder**: Deep semantic
relevance with MS MARCO models - **Llama-Server**: LLM-based reranking

**Includes**: - Performance comparison matrix - Configuration examples
for each provider - Hybrid two-stage reranking approaches - Tuning
guidelines and best practices

# ## 3. Latent Reasoning System Guide

**File**: `docs/technical/guides/Latent_Reasoning_System.md`

Complete documentation for activation steering: - Architecture and
steering formula - C hooks integration with llama.cpp - Steering vector
creation and loading - Query-adaptive steering advice generation -
Performance impact and monitoring

**Key Concepts**: - Activation steering: `h' = h + α * v_steer` -
Dynamic layer selection based on query complexity - Minimal latency
overhead (\<0.1ms/token) - Model-specific configuration (7B, 13B, 70B)

# ## 4. Environment Variable Reference

**File**: `docs/technical/reference/Environment_Variables.md`

Comprehensive reference organized by subsystem: - Core configuration
(Redis, logging, paths) - LLM configuration (models, inference, Hugging
Face) - Retrieval & search (Warp-Core, RedisSearch) - Web research
(SearxNG, content extraction) - Reranking (RRF, ONNX, Llama-server) -
Latent reasoning (steering, model dimensions) - Services (orchestrator,
retriever, workers, API) - Networking & security (gRPC, TLS) -
Monitoring (Prometheus, logging, tracing) - Development & testing

**Total Variables Documented**: 150+

# # Updated Documentation

# ## 1. GitHub Copilot Instructions

**File**: `.github/copilot-instructions.md`

**Changes**: - Added web research integration notes - Documented
reranking providers (RRF, ONNX) - Added latent reasoning system
overview - Updated with new environment variables

**Purpose**: Guide AI coding agents with project-specific conventions

# ## 2. README.md

**File**: `README.md`

**Updates**: - Added "Key Features" section highlighting new
capabilities - Documented web research integration - Added reranking
system overview - Included latent space reasoning highlights - Added
links to new guide documents

# # New Codebase Features Documented

# ## Web Research (`pkg/web/`)

**New Packages**: - `pkg/web/searxng`: SearxNG metasearch client -
`pkg/web/extract`: HTML content extraction with readability -
`pkg/webresearch`: Orchestration layer with caching

**Key Features**: - Rate limiting and retry logic - Security filtering
(script removal, URL validation) - Configurable content extraction
limits - Result caching with TTL

# ## Reranking (`pkg/rerank/`, `pkg/retriever/`)

**New Capabilities**: - RRF fusion in `pkg/retriever/rrf.go` - ONNX
cross-encoder in `pkg/rerank/onnx_ce.go` - Provider selection via
`RERANK_PROVIDER` env var - Fallback mechanisms for robustness

**Methods**: 1. **Overlap** (default): Lexical similarity 2. **RRF**:
Reciprocal Rank Fusion for multi-source 3. **ONNX**: Deep semantic
scoring with cross-encoders 4. **Llama-Server**: LLM-based reranking

# ## Latent Reasoning (`pkg/orchestrator/`, `internal/llama/hooks/`)

**Components**: - `pkg/orchestrator/latent_reasoner.go`: Policy engine -
`internal/llama/hooks/steer.{c,h}`: C integration for llama.cpp -
Dynamic steering advice generation - Pre-computed steering vector
support

**Capabilities**: - Query complexity analysis - Adaptive layer range
selection - Mathematical/reasoning indicator detection - Confidence
scoring

# # Configuration Changes

# ## New Environment Variables

**Web Research**:

``` bash
SEARXNG_BASE_URL=https://searx.work
SEARXNG_MAX_RESULTS=20
SEARXNG_RATE_LIMIT=100ms
WEB_RESEARCH_TIER=small
MAX_CONTENT_LENGTH=50000
STRIP_SCRIPTS=true
```

**Reranking**:

``` bash
RERANK_PROVIDER=llama-server               # overlap, llama-server (WEB_RESEARCH_RERANK_PROVIDER)
```

**Latent Reasoning**:

``` bash
USE_LATENT_REASONING=true
LATENT_STEERING_VECTOR=/models/cot_steering_vector.bin
LATENT_DEFAULT_GAIN=0.1
LATENT_HIDDEN_SIZE=4096
LATENT_MAX_LAYERS=32
```

**Warp-Core GPU Scratch Pool**:

``` bash
WARP_GPU_MAX_INFLIGHT=4           # Upper bound for concurrent GPU refinement tasks
WARP_GPU_SCRATCH_MB=1024          # Shared GPU scratch capacity (MB)
WARP_GPU_SCRATCH_PER_OP_MB=0      # Optional per-query reservation (MB); 0 auto-balances capacity
```

Added Prometheus metrics (`warp_gpu_scratch_in_use_bytes`,
`warp_gpu_scratch_high_water_bytes`, `warp_gpu_scratch_requests_total`)
to monitor pool usage and documented the new defaults in the Warp-Core
foundations guide.

**Warp-Core HNSW Front-End**:

``` bash
WARP_GRAPH_FRONTEND=hnsw          # Enable the HNSW front-end (disabled|linear|hnsw)
WARP_GRAPH_HNSW_M=16              # Graph degree (M)
WARP_GRAPH_HNSW_EF_CONSTRUCTION=200 # Construction breadth (efConstruction)
WARP_GRAPH_HNSW_EF_SEARCH=64      # Base efSearch (runtime scales to >= 2×k)
WARP_GRAPH_HNSW_SEED=0            # Optional deterministic seed (0 = random)
```

Documented the new HNSW-backed graph front-end, default parameters, and
how to tune recall/latency trade-offs via environment variables.

# # Documentation Gaps Addressed

# ## Before Update

-   No documentation for web research integration
-   Reranking mentioned but not detailed
-   Latent reasoning system undocumented
-   Environment variables scattered across docs
-   New packages not explained

# ## After Update

✅ Complete web research guide with examples ✅ Comprehensive reranking
documentation ✅ Full latent reasoning system coverage ✅ Centralized
environment variable reference ✅ Updated README with feature highlights
✅ AI agent instructions current

# # Architecture Updates Reflected

# ## Data Flow (Updated)

    User Query
        ↓
    Orchestrator (with latent reasoning)
        ↓
    Parallel Retrieval:
      - Local (Warp-Core/Redis)
      - Web Research (SearxNG + extraction)
        ↓
    Reranking (RRF/ONNX/overlap)
        ↓
    Top-K Documents
        ↓
    LLM Generation (with steering)
        ↓
    Response

# ## Service Interactions (Updated)

    API Server ← → Orchestrator ← → Retriever
                        ↓                ↓
                  Web Research      Warp-Core
                  (SearxNG)         Redis
                        ↓
                  Reranker
                  (RRF/ONNX)

# # Testing & Validation

# ## Documentation Quality Checks

-   ✅ All new docs have required front matter (title, summary, updated)
-   ✅ Code examples include proper imports
-   ✅ Environment variables follow naming conventions
-   ✅ Internal links verified
-   ✅ Consistent formatting and structure

# ## Coverage Verification

-   ✅ All new packages documented
-   ✅ Configuration options explained
-   ✅ Integration patterns covered
-   ✅ Troubleshooting sections included
-   ✅ Performance considerations noted

# # Next Steps

# ## Recommended Follow-ups

1.  **Add Diagrams**: Create architecture diagrams for web research and
    reranking flows
2.  **Video Tutorials**: Record screencast demos of key features
3.  **API Examples**: Add more code examples for common use cases
4.  **Benchmarks**: Document performance benchmarks for reranking
    methods
5.  **Migration Guide**: Create upgrade guide for existing deployments

# ## Documentation Maintenance

-   Update docs when adding new features
-   Keep environment variable reference current
-   Add real-world usage examples as they emerge
-   Collect user feedback on documentation clarity

# # Files Modified

# ## Created

-   `docs/technical/guides/Web_Research_Integration.md` (new)
-   `docs/technical/guides/Reranking_Integration.md` (new)
-   `docs/technical/guides/Latent_Reasoning_System.md` (new)
-   `docs/technical/reference/Environment_Variables.md` (new)
-   `docs/Documentation_Update_Summary.md` (this file)

# ## Updated

-   `.github/copilot-instructions.md`
-   `README.md`

# # Metrics

-   **New Documentation Pages**: 5
-   **Total Words Added**: \~15,000
-   **Environment Variables Documented**: 150+
-   **Code Examples**: 40+
-   **New Features Documented**: 8 major features

# # References

For users and developers, start with:

1.  [Web Research
    Integration](docs/technical/guides/Web_Research_Integration.md) -
    For web search features
2.  [Reranking
    Integration](docs/technical/guides/Reranking_Integration.md) - For
    improving retrieval quality
3.  [Latent Reasoning
    System](docs/technical/guides/Latent_Reasoning_System.md) - For
    activation steering
4.  [Environment
    Variables](docs/technical/reference/Environment_Variables.md) - For
    configuration

# # Changelog Entry

Add to `CHANGELOG.md` under `[Unreleased]`:

``` markdown
# ## Added
- Comprehensive web research documentation (SearxNG, content extraction)
- Reranking integration guide (RRF, ONNX cross-encoders)
- Latent reasoning system documentation (activation steering)
- Complete environment variable reference (150+ variables)
- Updated README with new feature highlights

# ## Changed
- Updated GitHub Copilot instructions with latest architecture
- Refreshed quick start examples in documentation
```

------------------------------------------------------------------------

**Document Prepared**: 2025-10-01 **Author**: AI Documentation Agent
**Review Status**: Ready for review **Next Review Date**: 2025-11-01
