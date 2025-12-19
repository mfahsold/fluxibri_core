---
title: "Backend Routing Strategy (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# Backend Routing & Multi-Model Architecture

# # Executive Summary

Fluxibri uses a **multi-backend, multi-tier architecture** where
different models and execution engines are optimized for specific tasks:

-   **Latent Models** (ONNX Perceiver): Ultra-low latency reasoning,
    vector operations
-   **Micro Worker** (Q3_K_M via llama-server): Intent detection, FAQ
    lookup, simple queries
-   **Small Worker** (Q3_K_M via llama-server): RAG tasks,
    medium-complexity queries
-   **Big Worker** (Q3_K_M via llama-server): Comprehensive answers,
    complex reasoning
-   **Embedding Services**: ONNX (primary), llama-server (fallback)
-   **Retrieval Backends**: Warp-Core → Memvid → Redis (fallback chain)

**Key Design Principle**: Share expensive resources (models in memory)
via HTTP, use native CGO for single-worker deployments.

------------------------------------------------------------------------

# # Architecture Overview

    ┌─────────────────────────────────────────────────────────────────────┐
    │                         FLUXIBRI STACK                              │
    ├─────────────────────────────────────────────────────────────────────┤
    │                                                                     │
    │  ┌──────────────┐                                                  │
    │  │   Client     │                                                  │
    │  │   (CLI/API)  │                                                  │
    │  └──────┬───────┘                                                  │
    │         │ gRPC Ask()                                               │
    │         ▼                                                          │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │              ORCHESTRATOR                                 │     │
    │  │  ┌────────────────────────────────────────────────────┐  │     │
    │  │  │  Query Complexity Analysis                         │  │     │
    │  │  │  → micro (0-50 tokens, FAQ, intent)               │  │     │
    │  │  │  → small (50-150 tokens, RAG, summaries)          │  │     │
    │  │  │  → big (150-500 tokens, comprehensive answers)    │  │     │
    │  │  └────────────────────────────────────────────────────┘  │     │
    │  │                                                           │     │
    │  │  ┌────────────────────────────────────────────────────┐  │     │
    │  │  │  Worker Cascade Logic                              │  │     │
    │  │  │  1. Try micro (10s timeout)                        │  │     │
    │  │  │  2. If timeout → escalate to small (30s timeout)  │  │     │
    │  │  │  3. If timeout → escalate to big (180s timeout)   │  │     │
    │  │  └────────────────────────────────────────────────────┘  │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │         │                                                          │
    │         │ Enqueue to Redis Streams                                │
    │         ▼                                                          │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │                    REDIS                                  │     │
    │  │  Streams: jobs.micro, jobs.small, jobs.big              │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │         │         │           │                                    │
    │    ┌────┘    ┌────┘      ┌────┘                                   │
    │    │         │           │                                         │
    │    ▼         ▼           ▼                                         │
    │  ┌────────┐ ┌────────┐ ┌────────┐                                │
    │  │ WORKER │ │ WORKER │ │ WORKER │                                │
    │  │  MICRO │ │  SMALL │ │  BIG   │                                │
    │  └────┬───┘ └────┬───┘ └────┬───┘                                │
    │       │          │          │                                      │
    │       └──────────┴──────────┘                                      │
    │                  │                                                 │
    │                  │ HTTP /v1/completions                            │
    │                  ▼                                                 │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │              LLAMA-SERVER                                 │     │
    │  │  ┌────────────────────────────────────────────────────┐  │     │
    │  │  │  Model: Gemma-3n-E2B-it-Q3_K_M (2.48GB)           │  │     │
    │  │  │  Backend: llama.cpp (Vulkan GPU acceleration)     │  │     │
    │  │  │  Config: 16 parallel slots, continuous batching    │  │     │
    │  │  └────────────────────────────────────────────────────┘  │     │
    │  │                                                           │     │
    │  │  Endpoints:                                               │     │
    │  │  • /v1/completions (text generation)                     │     │
    │  │  • /v1/embeddings (vector embeddings)                    │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │                                                                     │
    └─────────────────────────────────────────────────────────────────────┘

    ┌─────────────────────────────────────────────────────────────────────┐
    │                    SUPPORTING SERVICES                              │
    ├─────────────────────────────────────────────────────────────────────┤
    │                                                                     │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │              EMBED_SERVER (gRPC)                          │     │
    │  │  Primary: ONNX (all-MiniLM-L6-v2, ARM64 INT8 quantized)  │     │
    │  │  Fallback: llama-server /v1/embeddings                   │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │                  │                                                 │
    │                  │ Vectors (384-dim)                               │
    │                  ▼                                                 │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │              RETRIEVER (gRPC)                             │     │
    │  │  Backend Chain: Warp-Core → Memvid → Redis               │     │
    │  │  ┌────────────────────────────────────────────────────┐  │     │
    │  │  │  1. Warp-Core (IVF-PQ + MP4 residuals)            │  │     │
    │  │  │     • PCA 8D → Y-channel IVF index                │  │     │
    │  │  │     • Chrominance stored in MP4 frames            │  │     │
    │  │  │     • GPU-accelerated decoding                     │  │     │
    │  │  │                                                     │  │     │
    │  │  │  2. Memvid (fallback if Warp unavailable)         │  │     │
    │  │  │     • Legacy MP4 frame storage                     │  │     │
    │  │  │     • ffmpeg decoding                              │  │     │
    │  │  │                                                     │  │     │
    │  │  │  3. Redis (final fallback)                         │  │     │
    │  │  │     • RediSearch vector similarity                 │  │     │
    │  │  └────────────────────────────────────────────────────┘  │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │                                                                     │
    │  ┌──────────────────────────────────────────────────────────┐     │
    │  │         LATENT REASONER (experimental)                    │     │
    │  │  Model: Perceiver (ONNX, CPU EP)                         │     │
    │  │  Purpose: Panel vectors → refined latents → reasoning    │     │
    │  └──────────────────────────────────────────────────────────┘     │
    │                                                                     │
    └─────────────────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Backend Types & Routing Logic

# ## 1. LLM Backends (Text Generation)

Fluxibri supports **5 LLM backends**, selected via `FLUXIBRI_BACKEND`:

  ----------------------------------------------------------------------------------
  Backend            When to Use       Memory       Latency      Throughput
  ------------------ ----------------- ------------ ------------ -------------------
  **llama-server**   **DEFAULT** -     1× model     +10-30ms     **Best** (parallel
  (HTTP)             Multi-worker      (shared)     HTTP         slots, batching)
                     deployments                                 

  **llama.cpp**      Single-worker,    1× model per **Lowest**   Good
  (native CGO)       low-latency       worker                    (single-threaded)

  **ONNX**           ARM64 INT8        Lower than   Medium       Good (XNNPACK)
                     quantized         GGUF                      

  **BitNet**         Experimental      **Lowest**   Medium       Medium
                     1.58-bit          (200MB)                   

  **vLLM**           GPU inference     Highest      Low (GPU)    **Highest**
                     (CUDA)                                      (continuous
                                                                 batching)
  ----------------------------------------------------------------------------------

# ### Current Configuration (`.env`)

``` bash
FLUXIBRI_BACKEND=llama-server  # ← Workers use HTTP to llama-server
LLAMA_SERVER_ENDPOINT=http://llama_server:8080
LLAMA_SERVER_MODEL=/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
```

**Why llama-server for your setup?** 1. **3 worker processes** (micro,
small, big) need to share the model 2. **Native llama.cpp**: Each worker
loads model → 3× 2.48GB = **7.4GB RAM** 3. **llama-server**: Single
model instance → **2.48GB RAM** (workers share via HTTP) 4.
**Concurrency**: llama-server handles 16 parallel requests with
continuous batching

# ### When to Switch Backends

**Switch to native CGO (`FLUXIBRI_BACKEND=llama.cpp`):** - Single-worker
deployment (no micro/small/big tiers) - Need absolute minimum latency
(save 10-30ms HTTP overhead) - Have sufficient RAM for multiple model
instances

**Switch to ONNX (`FLUXIBRI_BACKEND=onnx`):** - ARM64 devices with
limited RAM - Need INT8 quantization (smaller than Q3_K_M) - Using
Phi-3-mini or similar ONNX-exported models

**Switch to vLLM (`FLUXIBRI_BACKEND=vllm`):** - NVIDIA GPU available
(A100, H100, RTX series) - Need maximum throughput (100+ requests/sec) -
Production deployment with high load

------------------------------------------------------------------------

# ## 2. Embedding Backends (Vector Embeddings)

Embeddings used for: - **Retrieval** (semantic search in
Warp-Core/Memvid/Redis) - **Latent operations** (worker_pico panel
vectors) - **Reranking** (similarity scoring)

# ### Backend Priority Chain

    embed_server (ONNX) → llama-server (/v1/embeddings) → Failure

**1. Primary: embed_server (ONNX)**

``` bash
EMBED_GRPC_ADDR=embed_server:8125
EMBED_ONNX_MODEL=${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2_quantized.onnx
```

**Advantages:** - **ARM64-optimized**: INT8 quantization via XNNPACK -
**Fast**: 5-10ms per embedding on ARM64 - **Low memory**: \~50MB model
size - **gRPC**: Native binary protocol (lower overhead than HTTP)

**2. Fallback: llama-server**

``` bash
LLAMA_SERVER_ENDPOINT=http://llama_server:8080
# Uses /v1/embeddings endpoint
```

**When used:** - embed_server unavailable or crashes - ONNX runtime not
available - Development/testing without ONNX dependencies

**3. Retrieval Backend Selection**

Configured via `CTX_STORE`:

``` bash
CTX_STORE=warp  # Default: Warp-Core with fallback chain
```

  -----------------------------------------------------------------------
  Setting            Priority Chain                  Use Case
  ------------------ ------------------------------- --------------------
  `warp` (default)   Warp-Core → Memvid → Redis      **Production** -
                                                     best recall/latency

  `memvid`           Memvid → Redis                  Legacy deployments

  `redis`            Redis only                      Development, no MP4
                                                     compression

  `disable_warp`     Memvid → Redis                  Debugging Warp
                                                     issues
  -----------------------------------------------------------------------

**Warp-Core Pipeline:**

    Query Embedding (384-dim)
      ↓
    PCA Projection (8D: Y + chrominance)
      ↓
    IVF Index Search (Y-channel, nlist=4096, nprobe=32)
      ↓
    Top-K Candidates (e.g., 100)
      ↓
    PQ Refinement (8 subspaces, 256 codebook)
      ↓
    YCbCr Residual Decoding (MP4 frame lookup via GPU)
      ↓
    Final Top-K Results (e.g., 8)

**Environment Variables:**

``` bash
# IVF Index
WARP_Y_INDEX_MODE=quantised      # linear|quantised|ivfpq
WARP_Y_INDEX_NLIST=4096          # Number of clusters
WARP_Y_INDEX_NPROBE=32           # Search scope

# Refinement
WARP_REFINEMENT_MODE=pq_then_ycbr  # ycbr_only|pq_only|pq_then_ycbr
WARP_PQ_REFINEMENT=1               # Enable PQ reranking
WARP_PQ_SUBSPACES=8                # M=8 subspaces
WARP_PQ_BITS=8                     # K=256 codebook

# Adaptive Thresholds
WARP_TAU_ADAPTIVE=1                # Dynamic threshold adjustment
WARP_REFINE_THRESHOLD=0.7          # Tau threshold for refinement
```

------------------------------------------------------------------------

# # Worker Tier Routing Strategy

# ## Complexity-Based Routing

The orchestrator analyzes query complexity and routes to appropriate
tiers:

``` go
// pkg/orchestrator/worker_cascade.go

func (s *Server) executeWorkerCascade(...) {
    // 1. Analyze query complexity
    complexity := s.analyzeComplexity(query)

    // 2. Select initial tier
    tier := selectTierForComplexity(complexity)
    // → "micro" (0-50 tokens)
    // → "small" (50-150 tokens)
    // → "big" (150-500 tokens)

    // 3. Cascade on timeout
    for attempt := 1; attempt <= maxAttempts; attempt++ {
        result, err := s.awaitJobResult(attemptCtx, jobID)

        if err == context.DeadlineExceeded {
            // Escalate to next tier
            tier = escalateTier(tier)  // micro → small → big
            continue
        }

        return result, nil
    }
}
```

# ## Tier Configuration

**Environment Variables:**

``` bash
# Tier-specific timeouts (based on 2.34 tok/s Vulkan performance)
JOB_TIMEOUT_MICRO=10     # Simple queries (~23 tokens)
JOB_TIMEOUT_SMALL=30     # Medium queries (~70 tokens)
JOB_TIMEOUT_BIG=180      # Complex queries (~420 tokens)

# Client timeout (must exceed cascade sum: 10+30+180=220s)
ASK_TIMEOUT=600          # 10 minutes for full cascade completion
```

**Queue Mapping:**

``` bash
JOB_QUEUE_MICRO=jobs.micro   # worker_micro listens here
JOB_QUEUE_SMALL=jobs.small   # worker_small listens here
JOB_QUEUE_BIG=jobs.big       # worker_big listens here
JOB_QUEUE_PICO=jobs.pico     # worker_pico (latent ops)
```

# ## Cascade Flow Example

**Query**: "Explain Redis persistence mechanisms in detail"

        1. Orchestrator analyzes complexity:
       - Length: 46 chars
       - Keywords: "explain", "detail" → medium complexity
       - Decision: Start at SMALL tier

        2. Enqueue to jobs.small (timeout: 30s)
       ↓
        3. worker_small picks up job
       ↓
        4. HTTP POST to llama_server:8080/v1/completions
       {
         "prompt": "Explain Redis persistence...",
         "max_tokens": 150,
         "temperature": 0.7,
         "stream": true
       }
       ↓
        5. llama_server processes (slot 3/16 used)
       ↓
        6. Result: 142 tokens generated in 28s
       ✅ SUCCESS - No cascade needed

    Alternative Flow (Timeout):
        3. worker_small timeout after 30s
       ↓
        4. Orchestrator detects timeout
       ↓
        5. Extract partial output (if available)
       ↓
        6. Enqueue to jobs.big (timeout: 180s)
       ↓
        7. worker_big completes task

------------------------------------------------------------------------

# # Specialized Backends

# ## 1. Latent Reasoning (worker_pico, Latent Reasoner)

**Purpose**: Ultra-low latency vector operations, reasoning hints

**Model**: Perceiver (ONNX, CPU EP)

**Pipeline**:

    Panel Vectors (64×256-dim)
      ↓
    Perceiver Encoder (ONNX)
      ↓
    Refined Latent (32×256-dim)
      ↓
    Decoder (ONNX)
      ↓
    Short Answer / Reasoning Hint

**Configuration:**

``` bash
LATENT_REASONER_ENABLED=1
LATENT_MODEL_PROVIDER=cpu            # cpu|cuda|tensorrt
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
LATENT_MODEL_THREADS=4               # ONNX intra-op parallelism
LATENT_PANEL_SIZE=64                 # Panel capacity
LATENT_VECTOR_DIM=256                # Embedding dimension
```

**Use Cases:** - Intent detection (panel of user query embeddings) -
Reasoning effort estimation - Activation steering vectors - Quick answer
lookup (FAQ-style)

------------------------------------------------------------------------

# ## 2. Reranking

**Purpose**: Refine retrieval results before LLM generation

**Backend Options** (via `RERANK_PROVIDER`):

  --------------------------------------------------------------------------
  Provider           Latency          Quality          Use Case
  ------------------ ---------------- ---------------- ---------------------
  **rrf**            **1-2ms**        Good             **DEFAULT** - fast,
  (Reciprocal Rank                                     no model
  Fusion)                                              

  **overlap** (Token \<1ms            Fair             Development/testing
  Overlap)                                             

  **onnx**           50-100ms         **Best**         Production (with GPU)
  (Cross-Encoder)                                      

  **llama-server**   100-500ms        Very Good        Fallback when ONNX
                                                       unavailable
  --------------------------------------------------------------------------

**Configuration:**

``` bash
RERANK_ENABLE=1
RERANK_PROVIDER=rrf                  # overlap|rrf|onnx|llama-server
RANKER_MODEL_NAME=cross-encoder/ms-marco-MiniLM-L-6-v2  # For ONNX
```

**RRF (Reciprocal Rank Fusion) - Recommended:**

``` python
# Combines scores from multiple retrieval backends
def rrf_score(ranks, k=60):
    score = 0
    for rank in ranks:
        score += 1 / (k + rank)
    return score

# Example:
# Document A: rank 1 in Warp, rank 3 in Redis → score = 1/61 + 1/63 = 0.032
# Document B: rank 2 in Warp, rank 1 in Redis → score = 1/62 + 1/61 = 0.032
```

------------------------------------------------------------------------

# # Backend Selection Decision Tree

    START: Task arrives at orchestrator
      │
      ├─> Is this a retrieval task?
      │   ├─> YES → Use Retriever Service
      │   │         ├─> Check CTX_STORE
      │   │         ├─> Try Warp-Core
      │   │         ├─> Fallback to Memvid
      │   │         └─> Final fallback: Redis
      │   │
      │   └─> NO → Continue to LLM routing
      │
      ├─> Need vector embedding?
      │   ├─> YES → Use embed_server (ONNX)
      │   │         └─> Fallback: llama-server /v1/embeddings
      │   │
      │   └─> NO → Continue to LLM routing
      │
      ├─> Analyze query complexity
      │   ├─> Simple (0-50 tokens)   → micro tier (10s timeout)
      │   ├─> Medium (50-150 tokens) → small tier (30s timeout)
      │   └─> Complex (150-500 tokens) → big tier (180s timeout)
      │
      ├─> Enqueue to Redis Stream (jobs.{tier})
      │
      ├─> Worker picks up job
      │   │
      │   ├─> Check FLUXIBRI_BACKEND
      │   │   ├─> llama-server → HTTP POST to llama_server:8080
      │   │   ├─> llama.cpp   → Direct CGO call (NewLLama)
      │   │   ├─> onnx        → ONNX Runtime (NewONNXService)
      │   │   ├─> bitnet      → BitNet CLI or native (NewBitNetService)
      │   │   └─> vllm        → HTTP to vLLM server
      │   │
      │   └─> Stream tokens back via Redis
      │
      └─> If timeout → Cascade to next tier
          └─> Preserve partial output

------------------------------------------------------------------------

# # Performance Characteristics

# ## Current Setup (ARM64, Q3_K_M, llama-server)

**Hardware**: Snapdragon X Elite (12 cores), Adreno X1-85 GPU

**Model**: Gemma-3n-E2B-it-Q3_K_M (2.48GB)

**Backend**: llama-server (Vulkan GPU acceleration)

**Measured Performance**:

    TTFT (Time to First Token): ~500ms
    Throughput: 2.34 tok/s (CPU), 3-5 tok/s (with Vulkan)
    Latency:
      - micro queries (23 tokens): ~10s
      - small queries (70 tokens): ~30s
      - big queries (420 tokens): ~180s

**llama-server Configuration**:

``` bash
--parallel 16           # Handle 16 concurrent requests (micro/small/big workers)
--threads-http 18       # HTTP thread pool (prevent queueing)
--cont-batching         # Share KV cache across requests
-c 8192                 # Context size (8192 ÷ 16 = 512 tokens/slot)
-ngl 99                 # Offload all layers to GPU (Vulkan)
--timeout 60            # Abort orphaned requests after 60s
```

**Expected Improvement** (Q3_K_M vs Q4_K_M):

    Model Size: 2.48GB → 2.9GB (15% smaller)
    Throughput: 2-5x faster on CPU (less computation per token)
    Quality: Minimal degradation (Q3_K_M vs Q4_K_M)

------------------------------------------------------------------------

# # Best Practices

# ## 1. Development Workflow

``` bash
# Use llama-server for multi-worker testing
FLUXIBRI_BACKEND=llama-server
docker compose --profile llm up -d llama_server

# Test cascade behavior
./fluxibri ask "What is Redis?"
```

# ## 2. Production Deployment

``` bash
# High-load: Use vLLM with GPU
FLUXIBRI_BACKEND=vllm
VLLM_ENDPOINT=http://vllm-server:8000

# Low-load ARM64: Use llama-server with Vulkan
FLUXIBRI_BACKEND=llama-server
LLAMA_ARG_N_GPU_LAYERS=99  # Offload to GPU
```

# ## 3. Memory Constraints

``` bash
# Limited RAM: Use ONNX INT8 quantized models
FLUXIBRI_BACKEND=onnx
ONNX_MODEL_PATH=${MODEL_CACHE}/phi-3-mini-4k-instruct-int4.onnx

# OR: Use BitNet (200MB models)
FLUXIBRI_BACKEND=bitnet
BITNET_CLI=/usr/local/bin/bitnet-lut
```

# ## 4. Debugging Backend Issues

``` bash
# Check which backend is active
docker logs worker_small --tail 50 | grep "backend\|service"

# Test llama-server directly
curl -X POST http://localhost:8081/v1/completions \
  -H "Content-Type: application/json" \
  -d '{"prompt":"Hello","max_tokens":10,"stream":false}'

# Check embed_server
grpcurl -plaintext -d '{"text":"test"}' \
  embed_server:8125 fluxibri.embedding.EmbedService/Embed
```

------------------------------------------------------------------------

# # Migration Paths

# ## From llama-server to Native CGO

**When**: Single-worker deployment, need minimum latency

**Steps**:

``` bash
# 1. Stop llama_server
docker compose stop llama_server

# 2. Change backend
echo "FLUXIBRI_BACKEND=llama.cpp" >> .env

# 3. Rebuild workers (CGO required)
./scripts/quickstart.sh --force-build --prebuild-all

# 4. Restart stack
./fluxibri up --quick
```

**Trade-offs**: - **Latency**: -10-30ms (no HTTP overhead) - **Memory**:
+5GB (3 workers × 2.48GB each, no sharing) - **Throughput**: Lower (no
parallel slots, no batching)

# ## From ONNX to llama-server

**When**: Need better quality than INT8 quantization

**Steps**:

``` bash
# 1. Change backend
sed -i 's/FLUXIBRI_BACKEND=onnx/FLUXIBRI_BACKEND=llama-server/' .env

# 2. Start llama_server
docker compose --profile llm up -d llama_server

# 3. Restart workers
docker compose restart worker_micro worker_small worker_big
```

**Trade-offs**: - **Quality**: Better (Q3_K_M \> INT8 quantized) -
**Memory**: +2GB (2.48GB Q3_K_M vs \~300MB ONNX) - **Latency**: Similar
(both CPU-based)

------------------------------------------------------------------------

# # Summary Table

  -------------------------------------------------------------------------------------------
  Component        Primary Backend       Fallback       Configuration
  ---------------- --------------------- -------------- -------------------------------------
  **LLM            llama-server (HTTP)   llama.cpp      `FLUXIBRI_BACKEND=llama-server`
  Generation**                           (CGO)          

  **Embeddings**   embed_server (ONNX)   llama-server   `EMBED_GRPC_ADDR=embed_server:8125`

  **Retrieval**    Warp-Core             Memvid → Redis `CTX_STORE=warp`

  **Reranking**    RRF                   Overlap → ONNX `RERANK_PROVIDER=rrf`

  **Latent Ops**   Perceiver (ONNX)      None           `LATENT_MODEL_PROVIDER=cpu`
  -------------------------------------------------------------------------------------------

**Memory Budget** (current setup):

    llama_server:     2.48GB (Q3_K_M model)
    embed_server:     0.05GB (ONNX embedding model)
    retriever:        0.5GB  (Warp-Core index + cache)
    worker processes: 0.3GB  (3 workers × 100MB each)
    Redis:            0.2GB  (streams + cache)
    ─────────────────────────
    Total:            ~3.5GB

------------------------------------------------------------------------

# # Next Steps

1.  **Test cascade with llama_server running** (see TODO list)
2.  **Benchmark Q3_K_M performance** (measure tok/s improvement)
3.  **Optimize llama-server config** (tune parallel slots, context size)
4.  **Implement specialized routing** (use latent models for intent
    detection)
5.  **Add BitNet backend** (for ultra-low memory deployments)

------------------------------------------------------------------------

# # References

-   llama.cpp server performance:
    https://github.com/ggml-org/llama.cpp/discussions/5827
-   Continuous batching:
    https://github.com/ggml-org/llama.cpp/discussions/4225
-   ONNX Runtime ARM64:
    https://onnxruntime.ai/docs/execution-providers/cpu
-   Warp-Core architecture:
    `docs/4_explanation/concepts/Warp_Core_Retrieval.md`
-   Cascade implementation: `pkg/orchestrator/worker_cascade.go`
