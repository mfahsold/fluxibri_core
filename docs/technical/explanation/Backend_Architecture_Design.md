# Backend Architecture Design

# # Executive Summary

Fluxibri implements a **3-tier backend architecture** optimized for
ARM64 (Qualcomm Snapdragon X Elite):

1.  **Embedding Layer**: Sentence-transformers via ONNX Runtime
    (ARM64-quantized)
2.  **Inference Layer**: llama.cpp native + llama-server HTTP/embedding
    endpoints
3.  **Latent Computing Layer**: worker_pico (k-NN, clustering) +
    worker_micro (Perceiver refinement)

# # Architecture Overview

    ┌─────────────────────────────────────────────────────────────┐
    │                    Client Layer                              │
    │  context_builder, retriever, worker_pico, orchestrator      │
    └────────────┬────────────────────────────────────────────────┘
                 │
                 ▼
    ┌─────────────────────────────────────────────────────────────┐
    │              Embedding Service (gRPC)                        │
    │  ┌──────────────────────────────────────────────────────┐  │
    │  │  embed_server (Port: dynamic, auto-assigned)         │  │
    │  │  ├─ ONNX Backend (ARM64-optimized, primary)          │  │
    │  │  ├─ llama-server Fallback (/v1/embeddings)           │  │
    │  │  └─ phi-mini HTTP Stub (dev fallback)                │  │
    │  └──────────────────────────────────────────────────────┘  │
    └────────────┬────────────────────────────────────────────────┘
                 │
                 ▼
    ┌─────────────────────────────────────────────────────────────┐
    │           LLM Inference Layer (HTTP)                         │
    │  ┌──────────────────────────────────────────────────────┐  │
    │  │  llama-server (Port: 8081)                           │  │
    │  │  ├─ Native ARM64 binary (third_party/llama.cpp)     │  │
    │  │  ├─ Endpoints: /v1/completions, /v1/embeddings      │  │
    │  │  └─ Model: mistral-7b-instruct-v0.2.Q4_K_M.gguf     │  │
    │  └──────────────────────────────────────────────────────┘  │
    └────────────┬────────────────────────────────────────────────┘
                 │
                 ▼
    ┌─────────────────────────────────────────────────────────────┐
    │         Latent Space Computing (gRPC)                        │
    │  ┌──────────────────────────────────────────────────────┐  │
    │  │  worker_pico (Port: 9103)                            │  │
    │  │  ├─ Panel Building (Warp chunks + embeddings)        │  │
    │  │  ├─ k-NN Hops (latent space navigation)             │  │
    │  │  ├─ JL Projection (dimensionality reduction)        │  │
    │  │  └─ Clustering (semantic grouping)                  │  │
    │  └──────────────────────────────────────────────────────┘  │
    │  ┌──────────────────────────────────────────────────────┐  │
    │  │  worker_micro (Port: dynamic)                        │  │
    │  │  ├─ Perceiver-Lite (latent refinement)              │  │
    │  │  ├─ ONNX Runtime (CPU EP, Snapdragon-optimized)     │  │
    │  │  └─ Model: deepmind/language-perceiver (ONNX)       │  │
    │  └──────────────────────────────────────────────────────┘  │
    └─────────────────────────────────────────────────────────────┘

# # Component Details

# ## 1. Embedding Service (`embed_server`)

**Purpose**: Unified gRPC endpoint for text→vector embeddings

**Backend Selection Logic**:

``` go
1. If EMBED_ONNX_MODEL or --model flag set → ONNX Runtime (ARM64-quantized)
2. Else if FLUXIBRI_BACKEND=localai → localai_service.Embed()
3. Else if FLUXIBRI_BACKEND=llama-server → llama-server /v1/embeddings
4. Else if FLUXIBRI_BACKEND=llama.cpp → llama_service.Embed()
5. Else → phi-mini HTTP stub (dev fallback)
```

**ONNX Configuration**: - **Model**:
sentence-transformers/all-MiniLM-L6-v2 (ONNX export) - **Quantization**:
ARM64 static quantization (`optimum-cli --arm64`) - **Execution
Provider**: CPU EP (fallback to QNN EP when Qualcomm SDK available) -
**Path**: `${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2-arm64-q8.onnx`

**Environment Variables**:

``` bash
EMBED_GRPC_ADDR=127.0.0.1:8125      # Auto-assigned by fluxibri up
EMBED_INSECURE=0                     # TLS enabled by default (set 1 to disable)
EMBED_ONNX_MODEL=${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2-arm64-q8.onnx
```

**Build Tags**: - `embed_grpc`: Enable gRPC embedding server - `onnx`:
Enable ONNX Runtime backend (requires libonnxruntime)

# ## 2. LLM Inference (`llama-server`)

**Purpose**: HTTP OpenAI-compatible API for completions + embeddings

**Startup**:

``` bash
third_party/llama.cpp/build/arm64/install/bin/llama-server \
  -m ${BIG_MODEL_PATH} \
  --host 0.0.0.0 \
  --port 8081 \
  --embedding \
  --n-gpu-layers 0 \
  --ctx-size 4096
```

**Endpoints**: - `POST /v1/completions` → Text generation -
`POST /v1/embeddings` → Embedding generation (fallback for
embed_server) - `GET /health` → Health check

**Docker Compose** (native binary, not Docker image due to ARM64
limitations):

``` yaml
llama_server:
  profiles: ["llm", "single"]
  image: ${REGISTRY:-localhost:5000}/fluxibri-base:${TAG:-latest}
  container_name: llama_server
  command: ["/llama-server", "-m", "/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf", "--host", "0.0.0.0", "--port", "8080", "--embedding"]
  volumes:
    - ${MODEL_CACHE}:/models
    - ../../third_party/llama.cpp/build/arm64/install/bin:/llama-bin
  ports:
    - "8081:8080"
  networks:
    - fluxibri_net
  healthcheck:
    test: ["CMD", "curl", "-f", "http://localhost:8080/health"]
    interval: 10s
    timeout: 5s
    retries: 5
```

# ## 3. Latent Space Computing

# ### worker_pico (Ultra-Low Latency Operations)

**Purpose**: CPU-only latent space navigation

**Operations**: 1. **BuildPanel**: Populate panel with Warp chunks +
question embedding - Retrieves chunks via `retriever:9001` - Embeds via
`embedClient` (embed_server gRPC) - Stores in `latent.PanelStore`
(in-memory, session-based)

2.  **KNNHop**: Navigate latent space via k-nearest neighbors
    - Uses FAISS CPU index (no GPU required)
    - \~100μs-1ms latency per hop
3.  **JLProject**: Johnson-Lindenstrauss random projection
    - Dimensionality reduction (256D → 32D typical)
    - Preserves distances probabilistically
4.  **Cluster**: Group similar vectors
    - k-means clustering on latent panel
    - Summarization hints for LLM

**Docker Compose**:

``` yaml
worker_pico:
  profiles: ["workers", "single"]
  image: ${REGISTRY:-localhost:5000}/fluxibri-worker_pico:${TAG:-latest}
  container_name: worker_pico
  command: ["--insecure"]
  env_file:
    - ../../.env
  environment:
    - REDIS_URL=${REDIS_URL}
    - ORCHESTRATOR_HOST=orchestrator
    - RETRIEVER_ADDR=retriever:9001
    - EMBED_GRPC_ADDR=embed_server:8125
    - EMBED_INSECURE=0
    - LATENT_PANEL_SIZE=64
    - LATENT_VECTOR_DIM=256
  depends_on:
    redis:
      condition: service_healthy
    retriever:
      condition: service_healthy
  networks:
    - fluxibri_net
```

# ### worker_micro (Perceiver Refinement)

**Purpose**: Latent panel → refined latent → short answer decode

**Model**: deepmind/language-perceiver (ONNX export)

**ONNX Configuration**: - **Execution Provider**: CPU EP
(ARM64-optimized) - **Quantization**: Dynamic INT8 quantization -
**Path**: `${MODEL_CACHE}/latent/perceiver/model.onnx`

**Pipeline**:

    Panel (64×256) → Perceiver Encoder → Latent (32×256) → Decoder → Short Answer

**Environment Variables**:

``` bash
LATENT_MODEL_PROVIDER=cpu           # cpu|cuda|tensorrt
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
LATENT_MODEL_THREADS=4              # ONNX intra-op parallelism
```

# # ONNX Model Preparation

# ## Embedding Model Export

``` bash
# Export sentence-transformers to ONNX
python3 scripts/export_embedding_onnx.py \
  --model sentence-transformers/all-MiniLM-L6-v2 \
  --output ${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2.onnx \
  --opset 14

# Quantize for ARM64
optimum-cli onnxruntime quantize \
  --onnx_model ${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2.onnx \
  --arm64 \
  --per_channel \
  -o ${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2-arm64-q8.onnx
```

# ## Latent Model Export

``` bash
# Export Perceiver to ONNX (handled by quickstart.sh)
python3 scripts/export_perceiver_onnx.py \
  --model deepmind/language-perceiver \
  --output ${MODEL_CACHE}/latent/perceiver/model.onnx \
  --validate

# Quantization
optimum-cli onnxruntime quantize \
  --onnx_model ${MODEL_CACHE}/latent/perceiver/model.onnx \
  --arm64 \
  -o ${MODEL_CACHE}/latent/perceiver/model-q8.onnx
```

# # Docker Compose Integration

**New Services to Add**:

1.  **embed_server** (gRPC embedding service)
2.  **llama_server** (HTTP LLM + embedding endpoint)
3.  **worker_pico** (latent space operations)

**Service Dependencies**:

    embed_server → llama_server (fallback)
    worker_pico → embed_server, retriever
    context_builder → embed_server
    retriever → (memvid uses embed_server internally)

# # Testing Strategy

# ## Unit Tests

``` bash
# ONNX embedding backend
go test -tags onnx,embed_grpc ./cmd/embed_server/...

# worker_pico operations
go test ./cmd/worker_pico/...

# ONNX latent model
go test -tags onnx ./pkg/latent/...
```

# ## Integration Tests

``` bash
# Full pipeline: docs → embed → warp → retrieve → pico panel → micro refine
./scripts/test_latent_pipeline.sh

# Embedding service
curl -X POST http://localhost:8125/embed \
  -H "Content-Type: application/json" \
  -d '{"text": "test embedding"}'

# llama-server embedding
curl -X POST http://localhost:8081/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"input": "test", "model": "mistral-7b"}'
```

# ## Performance Benchmarks

``` bash
# Embedding latency (target: <10ms on Snapdragon X Elite)
go run ./cmd/benchmark_tokens/main.go --mode embed

# Latent panel build (target: <100ms for 8 chunks)
go run ./cmd/worker_pico/main.go --benchmark --operation build_panel
```

# # Migration Plan

# ## Phase 1: ONNX Embedding Setup (Priority 1)

1.  Export sentence-transformers model to ONNX
2.  Quantize for ARM64
3.  Test embed_server with ONNX backend
4.  Update `.env` with `EMBED_ONNX_MODEL` path

# ## Phase 2: llama-server Integration (Priority 1)

1.  Uncomment llama_server service in docker-compose.yml
2.  Configure native ARM64 binary (not Docker image)
3.  Enable `--embedding` flag
4.  Test health endpoint + embeddings API

# ## Phase 3: worker_pico Activation (Priority 2)

1.  Create Docker service in compose file
2.  Wire up gRPC clients (embed_server, retriever)
3.  Test BuildPanel with TransLog demo docs
4.  Verify k-NN hop navigation

# ## Phase 4: worker_micro Latent Refinement (Priority 2)

1.  Export Perceiver model to ONNX (quickstart auto-export)
2.  Configure ONNX Runtime CPU EP
3.  Test panel → latent → decode pipeline
4.  Integrate with orchestrator

# ## Phase 5: Integration Testing (Priority 1)

1.  End-to-end test: query → warp → pico → micro → LLM
2.  Measure latencies at each stage
3.  Validate answer quality vs. baseline
4.  Document performance characteristics

# # Performance Targets (Snapdragon X Elite)

  Component      Operation              Target Latency   Notes
  -------------- ---------------------- ---------------- --------------------------
  embed_server   Single embedding       \<10ms           ONNX ARM64-quantized
  embed_server   Batch (8 texts)        \<50ms           Parallelized
  llama-server   Embedding (fallback)   \<100ms          Native llama.cpp
  worker_pico    BuildPanel             \<100ms          8 chunks + question
  worker_pico    KNNHop                 \<1ms            FAISS CPU index
  worker_micro   Perceiver encode       \<50ms           ONNX CPU EP
  End-to-end     Query → Answer         \<2s             Including LLM generation

# # Known Limitations

1.  **Qualcomm QNN EP**: Not available in standard ONNX Runtime builds
    - Workaround: Use CPU EP with ARM64 NEON optimizations
    - Future: Custom ONNX Runtime build with QNN support
2.  **llama.cpp Docker Images**: Official images don't support ARM64
    - Workaround: Use native binary from local build
    - Alternative: Build custom ARM64 Docker image
3.  **BitNet Integration**: Currently experimental
    - Status: `cmd/bitnet_cli` exists but not integrated with workers
    - Future: Add bitnet backend to embed_server when stable

# # Environment Variables Summary

``` bash
# Embedding Service
EMBED_GRPC_ADDR=127.0.0.1:8125
EMBED_INSECURE=0
EMBED_ONNX_MODEL=${MODEL_CACHE}/embeddings/all-MiniLM-L6-v2-arm64-q8.onnx

# LLM Service
FLUXIBRI_BACKEND=llama-server
LLAMA_SERVER_ENDPOINT=http://localhost:8081
LLAMA_SERVER_MODEL=/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf

# Latent Computing
LATENT_MODEL_PROVIDER=cpu
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
LATENT_PANEL_SIZE=64
LATENT_VECTOR_DIM=256

# Warp-Core
CTX_STORE=warp
CTX_BUILD_WARP=1
WARP_MP4_ENABLED=1
```

# # References

-   ONNX Runtime Execution Providers:
    https://onnxruntime.ai/docs/execution-providers/
-   Optimum Quantization Guide:
    https://huggingface.co/docs/optimum/onnxruntime/usage_guides/quantization
-   llama.cpp Server README:
    https://github.com/ggerganov/llama.cpp/tree/master/examples/server
-   Fluxibri Latent Space Computing:
    `docs/technical/concepts/Latent_Space_Computing.md`

------------------------------------------------------------------------

**Next Steps**: Implement Phase 1 (ONNX Embedding Setup) and Phase 2
(llama-server Integration) in parallel.
