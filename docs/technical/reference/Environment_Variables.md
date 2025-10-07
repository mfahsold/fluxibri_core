---
title: "Environment Variable Reference"
summary: Complete reference for all Fluxibri environment variables and configuration options
updated: 2025-10-08
---

# Environment Variable Reference

This document provides a complete reference for all environment variables used across Fluxibri services. Variables are organized by subsystem.

## Core Configuration

### General Settings

```bash
# Environment Mode
ENVIRONMENT=development            # development, staging, production
FLUXIBRI_LOG_LEVEL=info           # debug, info, warn, error
FLUXIBRI_BACKEND=llama.cpp        # llama.cpp, bitnet, llama-server, onnx, tensorrt, vllm

# Paths
MODEL_CACHE=/home/user/fluxibri-models
FLUXIBRI_HOME=/home/user/.fluxibri
```

### Redis Configuration

```bash
# Connection
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=                    # Optional password
REDIS_DB=0                         # Database number (0-15)
REDIS_CONTAINER_NAME=redis-stack  # For compose mode

# Pool Settings
REDIS_POOL_SIZE=50                 # Connection pool size
REDIS_POOL_TIMEOUT_MS=2000        # Pool timeout in milliseconds

# Sentinel (optional)
REDIS_SENTINEL_ENABLED=false
REDIS_SENTINEL_MASTER=mymaster
REDIS_SENTINEL_ADDRS=localhost:26379,localhost:26380
```

## LLM Configuration

### Model Paths

```bash
# Primary Models
MICRO_MODEL_PATH=${MODEL_CACHE}/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf
SMALL_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
BIG_MODEL_PATH=${MODEL_CACHE}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
LLAMA31_MODEL_PATH=${MODEL_CACHE}/meta-llama-3.1-8b-instruct/Meta-Llama-3.1-8B-Instruct-Q4_K_M.gguf
QWEN25_MODEL_PATH=${MODEL_CACHE}/qwen2.5-7b-instruct/Qwen2.5-7B-Instruct-Q4_K_M.gguf
CODER_MODEL_PATH=${MODEL_CACHE}/qwen2.5-coder-7b-instruct/Qwen2.5-Coder-7B-Instruct-Q4_K_M.gguf
CODER_ALT_MODEL_PATH=${MODEL_CACHE}/deepseek-coder-6.7b-instruct/deepseek-coder-6.7b-instruct.Q4_K_M.gguf

# Model Repositories (Hugging Face)
MICRO_MODEL_REPO=TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF
SMALL_MODEL_REPO=lm-kit/phi-3.5-mini-3.8b-instruct-gguf
BIG_MODEL_REPO=TheBloke/Mistral-7B-Instruct-v0.2-GGUF
LLAMA31_MODEL_REPO=bartowski/Meta-Llama-3.1-8B-Instruct-GGUF
QWEN25_MODEL_REPO=bartowski/Qwen2.5-7B-Instruct-GGUF
CODER_MODEL_REPO=bartowski/Qwen2.5-Coder-7B-Instruct-GGUF
CODER_ALT_MODEL_REPO=TheBloke/deepseek-coder-6.7B-instruct-GGUF

# Embedding Model
EMBEDDING_MODEL_PATH=${MODEL_CACHE}/bge-small-en-v1.5-q8_0.gguf
EMBEDDING_DIM=384
```

### Inference Settings

```bash
# Context and Generation
MAX_CONTEXT_LENGTH=4096
MAX_TOKENS=512
TEMPERATURE=0.7
TOP_P=0.95
TOP_K=40
REPEAT_PENALTY=1.1

# Performance
N_THREADS=8                        # CPU threads
N_GPU_LAYERS=32                    # GPU offload layers
BATCH_SIZE=512                     # Batch size for prompt processing
```

### Hugging Face

```bash
# Authentication
HF_TOKEN=hf_xxxxxxxxxxxxx          # Required for gated models
HUGGINGFACE_TOKEN=${HF_TOKEN}     # Alternate name

# Downloads
HF_HUB_CACHE=${MODEL_CACHE}       # Cache directory
HF_HUB_OFFLINE=false              # Offline mode
```

## Retrieval & Search

### Warp-Core

```bash
# Backend Selection
CTX_STORE=warp                     # redis, memvid, warp, hybrid

# Store Configuration
WARP_STORE_PATH=context_builder/warp.gob  # Primary Warp metadata file (auto-derived).
WARP_MEMVID_PATH=context_builder/warp.mp4 # Residual video container (auto-derived).
WARP_SEGMENT_DIR=context_builder/warp_segments  # Residual segment directory (auto-derived).
WARP_Y_INDEX_PATH=context_builder/warp.y.bin    # Serialized Y-index snapshot (auto-derived).
WARP_MP4_ENABLED=true              # Enable MemVid MP4 storage for residuals

# PCA Dimensionality (NEW: configurable for recall tuning)
WARP_PCA_COMPONENTS=8              # Number of PCA components (3=fastest, 8=balanced, 16=best quality)

# IVF Index Configuration (NEW: for coarse search)
WARP_IVF_ENABLED=true              # Enable IVF index for >10k vectors (100× speedup)
WARP_Y_INDEX_MODE=quantised        # linear, quantised, ivfpq
WARP_Y_INDEX_NLIST=400             # Number of clusters for quantized index (tuned for mid-size corpora)
WARP_Y_INDEX_NPROBE=400            # Search scope: how many clusters to probe (higher = better recall, default: max(32, NLIST/8))
WARP_Y_INDEX_MAX_ERROR=1024        # Learned index positional error bound (ε). Lower = tighter anchor spacing.
WARP_Y_INDEX_WINDOW=2048           # Learned index base window span before widening (controls scan radius).

# Candidate Pool Configuration (NEW: for recall optimization)
WARP_CANDIDATE_MULTIPLIER=25       # Base IVF fan-out (tuned for high recall in ANN benchmarks)
WARP_CANDIDATE_INFLATE=16          # Candidate inflation factor for hierarchical search (higher = more fallback headroom)

# Multi-Stage Refinement (NEW: PQ + Vector refinement)
WARP_REFINEMENT_MODE=ycbr          # ycbr_only|pq_only|pq_then_ycbr|vector_only|vector_then_pq
WARP_REFINE_ENABLED=true           # Enable GPU-accelerated refinement (requires CUDA)
WARP_REFINE_THRESHOLD=0.7          # Tau threshold for triggering refinement
WARP_RAW_VECTORS_ENABLED=false     # Persist full embeddings to enable exact reranking

# PQ (Product Quantization) Refinement (NEW: 8-16 bytes per vector)
WARP_PQ_ENABLED=0                  # Disable PQ stage by default (prefer full YCbCr refinement for top recall)
WARP_PQ_M=16                       # Number of PQ subspaces (M); 16 recommended for 512-D embeddings
WARP_PQ_K=256                      # Centroids per subspace (K); 256 = 8-bit codebooks
WARP_PQ_OPQ=0                      # Enable OPQ rotation (set to 1 to reduce quantisation error)
WARP_ANN_RECALL_TARGET=0.95        # Expected Recall@K used by regression harnesses and dashboards
# Legacy aliases: WARP_PQ_REFINEMENT, WARP_PQ_SUBSPACES, WARP_PQ_BITS (prefer values above)

# Vector Refinement (NEW: highest quality, higher memory)
WARP_REFINEMENT_DIM=32             # Store partial vectors for refinement (0=disabled, 32D recommended)
WARP_REFINEMENT_MULT=2             # Candidate inflation multiplier for vector refinement
WARP_EXACT_MAX_CANDIDATES=128      # Prefer exact rerank when candidate set ≤ this size
WARP_EXACT_MAX_K=32                # Prefer exact rerank when requested k ≤ this bound

# Adaptive Tau & Energy Management
WARP_TAU_ADAPTIVE=true             # Enable dynamic threshold adjustment
WARP_PCA_AUTOREBUILD=false         # Enable streaming PCA monitor to log rebuild suggestions
WARP_PCA_CHECK_SECONDS=60          # Poll interval for PCA variance checks (seconds)
WARP_PCA_MIN_MINUTES=15            # Minutes variance must stay below floor before signalling
WARP_PCA_COOLDOWN_MINUTES=180      # Cooldown before re-emitting rebuild suggestion (minutes)
WARP_TAU_ALPHA=0.3                 # Smoothing factor for tau updates (0.0-1.0)
WARP_TAU_FLOOR=0.12                # Minimum refinement threshold
WARP_TAU_CEILING=0.8               # Maximum refinement threshold
WARP_TAU_SCALE=1.5                 # Dynamic threshold scaling factor
WARP_ADAPT_TAU=true                # Legacy alias for WARP_TAU_ADAPTIVE

# GPU Decode Optimisation
WARP_NVJPEG_FUSED=false            # Enable fused residual scoring (uses quantised NV12 atlas; works with CUDA or Adreno/Vulkan profiles)

# Graph Front-End Prototype
WARP_GRAPH_FRONTEND=disabled       # Prototype ANN front-end (disabled|hnsw)
WARP_GRAPH_HNSW_M=16               # HNSW neighbor degree (higher = quality, slower ingest)
WARP_GRAPH_HNSW_EF_CONSTRUCTION=200 # HNSW construction breadth (efConstruction)
WARP_GRAPH_HNSW_EF_SEARCH=64       # Base efSearch; runtime scales to >= 2×k automatically
WARP_GRAPH_HNSW_SEED=0             # Optional deterministic seed (0 = random)

# Compression Settings (legacy, now mostly handled by PQ/Vector refinement)
WARP_RESIDUAL_CODEC=h264           # Video codec for residuals (h264, hevc, av1)
WARP_RESIDUAL_QUALITY=18           # MP4 quality (10-51, lower = better compression)
WARP_RESIDUAL_DOWNSAMPLE=4:2:0     # Chroma subsampling (4:2:0, 4:2:2, 4:4:4)

# Context Tree
CTX_TREE_FANOUT=100                # Tree branching factor (affects √N calculation)
CTX_CACHE_ENABLED=true             # Enable Redis-backed context cache
CTX_CACHE_TTL=1h                   # Context cache TTL
CTX_CACHE_REDIS=true               # Use Redis for context cache

# GPU Acceleration
CUDA_ENABLED=true                  # Enable CUDA GPU acceleration
CUDA_VISIBLE_DEVICES=0             # GPU device selection
CUDA_MEM_POOL_SIZE=1G              # CUDA memory pool size
CUDA_STREAMS=4                     # Number of CUDA streams
WARP_GPU_MAX_INFLIGHT=4            # Maximum concurrent GPU refinement tasks (0 = unlimited)
WARP_GPU_SCRATCH_MB=1024           # Shared GPU scratch workspace capacity (MB)
WARP_GPU_SCRATCH_PER_OP_MB=0       # Optional per-query reservation (MB); 0 auto-distributes capacity

# Hardware Decoding
MEMVID_HWACCEL=cuda                # Hardware acceleration (cuda, vulkan, qsv, amf, vaapi)
MEMVID_CUDA_DEVICE=0               # CUDA device for video decode
MEMVID_FASTSTART=true              # Enable fast start for MP4
MEMVID_INTRA_ONLY=true             # Intra-only frames for random access

# Caching & Memory
WARP_CACHE_TTL=30m                 # Residual cache TTL
WARP_CACHE_SIZE_MB=512             # Maximum cache size in MB
WARP_WARM_CACHE=true               # Warm cache on startup

### Embedding Service

```bash
EMBED_GRPC_ADDR=127.0.0.1:8125     # Preferred gRPC embedding endpoint
EMBED_INSECURE=0                   # Set to 1 to force plaintext (dev override)
EMBED_CA_FILE=certs/embed_ca.crt   # CA bundle for TLS verification
EMBED_TLS_CERT=certs/embed.crt     # Client certificate when mutual TLS is required
EMBED_TLS_KEY=certs/embed.key      # Client key for mutual TLS
EMBED_ONNX_MODEL=${ONNX_MODEL_PATH}  # Override ONNX embedding model consumed by cmd/embed_server
```

# Energy Management
ENERGY_MODE=balanced               # eco, balanced, performance, custom
WARP_ENERGY_BUDGET=100             # Power budget for Warp-Core operations (watts)
WARP_GPU_REFINE_THRESHOLD=0.2      # Threshold for GPU vs CPU refinement

# Monitoring & Debug
WARP_METRICS_ENABLED=true          # Enable Prometheus metrics
WARP_DEBUG_VERBOSE=false           # Verbose debug logging
WARP_LOG_SLOW_QUERIES=true         # Log queries slower than threshold
WARP_SLOW_QUERY_THRESHOLD=200ms    # Slow query threshold
```

### RedisSearch (Legacy/Fallback)

```bash
# Index Configuration
REDIS_INDEX_NAME=fluxibri_contexts
REDIS_VECTOR_ALGORITHM=FLAT       # FLAT, HNSW
REDIS_VECTOR_DIM=384              # Match embedding model
REDIS_HNSW_M=16                   # HNSW parameter
REDIS_HNSW_EF_CONSTRUCTION=200   # HNSW build quality
```

## Web Research

### SearxNG Client

```bash
# Instance Configuration
SEARXNG_BASE_URL=https://searx.work
SEARXNG_API_KEY=                   # Optional API key
SEARXNG_TIMEOUT=10s
SEARXNG_USER_AGENT=FluxibriWebResearch/1.0

# Request Limits
SEARXNG_MAX_RESULTS=20
SEARXNG_RATE_LIMIT=100ms          # Min delay between requests
SEARXNG_RETRY_ATTEMPTS=3
SEARXNG_RETRY_DELAY=1s

# Search Defaults
SEARXNG_DEFAULT_LANGUAGE=en
SEARXNG_DEFAULT_COUNTRY=US
SEARXNG_SAFE_SEARCH=1             # 0=off, 1=moderate, 2=strict

# Startup Demo (Dev Up) — Local Endpoint & Fallbacks
SEARXNG_ENDPOINT=                 # If empty, Dev Up will point the startup demo to a local endpoint
SEARXNG_FALLBACKS=                # CSV list of public instances tried in order if the primary fails
SEARXNG_DISCOVER=1                # Append a few public instances discovered via searx.space (set 0 to disable)
WEB_RESEARCH_LOCAL=1              # Start local Go search endpoint (cmd/search_endpoint) for the demo
SEARCH_ENDPOINT_PORT=8077         # Port for the local endpoint
WEB_RESEARCH_DEBUG=0              # Print attempted endpoints during the startup demo when set to 1
```

### Content Extraction

```bash
# Extraction Limits
MAX_CONTENT_LENGTH=50000          # Max content size (bytes)
EXTRACTION_TIMEOUT=5s
MIN_TEXT_RATIO=0.1                # Min text-to-tag ratio

# Security Settings
STRIP_SCRIPTS=true                 # Remove JavaScript
STRIP_STYLES=true                  # Remove CSS
STRIP_IMAGES=false                 # Keep images
STRIP_LINKS=false                  # Keep links

# Allowed URL Schemes
ALLOWED_URL_SCHEMES=http,https,ftp
```

### Web Research Service

```bash
# Integration
WEB_RESEARCH_TIER=small           # micro, small, big
WEB_RESEARCH_ENABLED=true
WEB_RESEARCH_CACHE_TTL=3600       # Cache TTL in seconds

# Archive
WEB_ARCHIVE_ENABLED=true
WEB_ARCHIVE_DIR=/data/web_archive
```

## Reranking

### Provider Selection

```bash
# Reranking Provider
WEB_RESEARCH_RERANK_PROVIDER=llama-server  # overlap, rrf, onnx, llama-server
```

### Reciprocal Rank Fusion (RRF)

```bash
RRF_K=60                           # RRF constant (40-100)
RRF_WEIGHTS=0.7,0.3               # Source weights (local, web)
```

### ONNX Cross-Encoder

```bash
# Model Configuration
ONNX_MODEL_PATH=/models/ms-marco-MiniLM-L-6-v2/model.onnx
ONNX_MAX_SEQ_LENGTH=512
ONNX_BATCH_SIZE=32

# Scoring
ONNX_SCORE_THRESHOLD=0.0          # Min score to keep
ONNX_NORMALIZE_SCORES=true        # Normalize to [0,1]

# Performance
ONNX_TIMEOUT=5s
ONNX_USE_GPU=true                 # Require GPU support
```

### Llama-Server Reranking

```bash
LLAMA_RERANK_ENDPOINT=http://localhost:8080/rerank
LLAMA_RERANK_TIMEOUT=10s
LLAMA_RERANK_MAX_DOCS=50
```

## Latent Reasoning

### Core Settings

```bash
# Enable System
USE_LATENT_REASONING=true

# Steering Vector
LATENT_STEERING_VECTOR=/models/cot_steering_vector.bin

# Steering Parameters
LATENT_DEFAULT_GAIN=0.1           # Steering strength (0.0-1.0)
LATENT_MIN_LAYER=16               # First steering layer
LATENT_MAX_LAYER=31               # Last steering layer
```

### Model Configuration

```bash
# Model Dimensions (must match your model)
LATENT_HIDDEN_SIZE=4096           # 7B: 4096, 13B: 5120, 70B: 8192
LATENT_MAX_LAYERS=32              # 7B: 32, 13B: 40, 70B: 80
```

### Latent Model Runner (worker_micro)

```bash
# Hugging Face repository and download target
LATENT_MODEL_REPO=deepmind/language-perceiver
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
WORKER_MICRO_LATENT_MODEL=${LATENT_MODEL_PATH}
LATENT_DECODE_MODEL_PATH=

# Runtime configuration
LATENT_MODEL_PROVIDER=cpu          # cpu|cuda|tensorrt (requires matching build)
LATENT_MODEL_THREADS=0             # override intra-op threads (0 = runtime default)
LATENT_MODEL_LATENT_SIZE=32        # expected latent array length from the model
LATENT_MODEL_VECTOR_DIM=256        # input vector dimension expected by the model

# Tensor names (override when your ONNX graph differs from defaults)
LATENT_MODEL_PANEL_INPUT=panel
LATENT_MODEL_LATENT_OUTPUT=latent
LATENT_MODEL_DECODE_INPUT=latent
LATENT_MODEL_DECODE_OUTPUT=short_answer
LATENT_MODEL_DECODE_QUESTION=      # optional question tensor name
```

### Debug & Monitoring

```bash
LATENT_DEBUG=true
LATENT_LOG_ADVICE=true            # Log steering decisions
LATENT_METRICS_ENABLED=true
```

## Services

### Orchestrator

```bash
# gRPC Server
ORCHESTRATOR_PORT=9000
ORCHESTRATOR_HOST=0.0.0.0
ORCHESTRATOR_MAX_WORKERS=10

# Retrieval
RETRIEVER_ADDR=localhost:9001
RETRIEVER_TIMEOUT=5s
TOP_K_DOCUMENTS=10

# Worker Selection
SCHEDULER_STRATEGY=dynamic        # static, dynamic, auction
ENERGY_MODE=balanced              # economy, balanced, performance
```

### Retriever

```bash
# gRPC Server
RETRIEVER_PORT=9001
RETRIEVER_HOST=0.0.0.0

# Backends
CTX_STORE=warp                    # redis, warp, hybrid
FALLBACK_TO_REDIS=true           # Fall back if Warp fails
```

### Latent Reasoner

```bash
# gRPC Server
LATENT_REASONER_PORT=5001
LATENT_STORE_MAX_SESSIONS=1000         # Maximum latent panel sessions cached in memory

# Retriever integration (optional)
RETRIEVER_ENDPOINT=localhost:5004      # Warp-Core retriever target; set to "disabled" to skip
RETRIEVER_INSECURE=true                # Accept insecure gRPC when running locally (true|1)

# Graceful shutdown
LATENT_REASONER_GRACEFUL_STOP_SEC=10   # Seconds to wait before forcing stop after SIGINT/SIGTERM
```

### Workers

```bash
# Worker Tiers
WORKER_TIER=small                  # micro, small, big
WORKER_ID=worker-small-001
WORKER_POOL_SIZE=4

# Model Loading
WORKER_MODEL_PATH=${SMALL_MODEL_PATH}
WORKER_WARMUP_ON_START=true       # Preload model

# Resource Limits
WORKER_MAX_MEMORY_MB=8192
WORKER_MAX_GPU_MEMORY_MB=4096
```

### API Server

```bash
# HTTP Server
API_PORT=8100
API_HOST=0.0.0.0
API_BASE_PATH=/v1

# OpenAI Compatibility
OPENAI_API_BASE=http://localhost:8100/v1
OPENAI_API_KEY=                   # Optional (not enforced locally)

# Rate Limiting
API_RATE_LIMIT=100                # Requests per minute
API_BURST=20                       # Burst allowance
```

### Voice Service

```bash
# gRPC Server
VOICE_SERVICE_PORT=9003
VOICE_SERVICE_HOST=0.0.0.0

# WebRTC Signaling
VOICE_SIGNAL_ADDR=127.0.0.1:59100          # HTTP server for SDP offer/answer exchange
VOICE_SIGNAL_URL=http://127.0.0.1:59100   # Base URL for kiosk signaling (auto-configured when VOICE_SIGNAL_ADDR set)

# Whisper Model
WHISPER_MODEL_PATH=${MODEL_CACHE}/ggml-small.en.bin
WHISPER_LANGUAGE=en

# TTS (optional)
TTS_ENABLED=false
TTS_MODEL_PATH=${MODEL_CACHE}/tts_model.onnx
```

## Networking & Security

### gRPC

```bash
# TLS Configuration
GRPC_CERT_FILE=/path/to/server.crt
GRPC_KEY_FILE=/path/to/server.key
GRPC_CA_FILE=/path/to/ca.crt
WORKER_INSECURE=false             # Skip TLS verification (dev only)

# Connection Settings
GRPC_MAX_RECV_MSG_SIZE=10485760  # 10MB
GRPC_MAX_SEND_MSG_SIZE=10485760  # 10MB
GRPC_KEEPALIVE_TIME=30s
GRPC_KEEPALIVE_TIMEOUT=10s
```

### TLS (HTTP)

```bash
TLS_ENABLED=true
TLS_CERT=/path/to/server.crt
TLS_KEY=/path/to/server.key
TLS_AUTO_CERT=false               # Use Let's Encrypt
TLS_CERT_DOMAIN=fluxibri.example.com
```

### Firewall & Ports

```bash
# Service Ports (examples)
ORCHESTRATOR_PORT=9000
RETRIEVER_PORT=9001
WORKER_MICRO_PORT=9002
WORKER_SMALL_PORT=9003
WORKER_BIG_PORT=9004
VOICE_SERVICE_PORT=9003
API_PORT=8100
```

## Monitoring & Observability

### Prometheus

```bash
# Metrics Export
PROM_PORT=9090                     # Prometheus metrics port
PROM_ENABLED=true
PROM_PATH=/metrics
```

### Logging

```bash
# Log Configuration
FLUXIBRI_LOG_LEVEL=info           # debug, info, warn, error
FLUXIBRI_LOG_FORMAT=json          # json, text
FLUXIBRI_LOG_FILE=/var/log/fluxibri/service.log
FLUXIBRI_LOG_ROTATE=true

# Component Logging
RETRIEVER_LOG_LEVEL=debug
ORCHESTRATOR_LOG_LEVEL=info
WORKER_LOG_LEVEL=warn
```

### Tracing

```bash
# OpenTelemetry
OTEL_ENABLED=true
OTEL_EXPORTER=otlp                # otlp, jaeger, zipkin
OTEL_ENDPOINT=localhost:4317
OTEL_SERVICE_NAME=fluxibri

# Flight Recorder
ENABLE_FLIGHT_RECORDER=true
FLIGHT_RECORDER_DURATION=30s
FLIGHT_RECORDER_PATH=/tmp/traces
```

### Health Checks

```bash
# Health Endpoints
HEALTH_CHECK_ENABLED=true
HEALTH_CHECK_PORT=8080
HEALTH_CHECK_PATH=/health
```

## Development & Testing

### Build Configuration

```bash
# CGO for llama.cpp
CGO_ENABLED=1
PKG_CONFIG_PATH=/path/to/llama.cpp/install/lib/pkgconfig

# Build Tags
BUILD_TAGS=llama,warp_core,latentpb

# Cross-Compilation
GOOS=linux
GOARCH=arm64
LLAMA_ARM_BASELINE=armv8-a        # ARM architecture baseline
```

### Testing

```bash
# Test Configuration
TEST_REDIS_HOST=localhost
TEST_REDIS_PORT=6380              # Use separate DB for tests
TEST_MODEL_PATH=${MODEL_CACHE}/test-model-q4.gguf

# Integration Tests
RUN_INTEGRATION_TESTS=true
INTEGRATION_TEST_TIMEOUT=300s

# Smoke Tests
RUN_SMOKE_TESTS=true
SMOKE_TEST_QUICK=true             # Skip heavy tests
```

### TUI & CLI

```bash
# TUI Configuration
FLUXIBRI_NONINTERACTIVE=false     # Headless mode
FLUXIBRI_TUI_DEBUG=true          # TUI debug logs
FLUXIBRI_TUI_NO_ALTSCREEN=false  # Keep output on main screen

# Preflight
FLUXIBRI_SKIP_PREFLIGHT=false
FLUXIBRI_PREFLIGHT_ONLY=false
```

## Docker & Compose

### Compose Configuration

```bash
# Compose Files
COMPOSE_FILE=docker-compose.yml:docker-compose.override.yml
COMPOSE_PROJECT_NAME=fluxibri

# Build Args
DOCKER_BUILDKIT=1
BUILDKIT_PROGRESS=plain

# Registry
REGISTRY_URL=registry.example.com
REGISTRY_USER=fluxibri
REGISTRY_PASSWORD=
```

### Container Settings

```bash
# Resource Limits
CONTAINER_MEMORY_LIMIT=8g
CONTAINER_CPU_LIMIT=4

# Volumes
FLUXIBRI_DATA_DIR=/data/fluxibri
FLUXIBRI_LOGS_DIR=/var/log/fluxibri
FLUXIBRI_MODELS_DIR=/models
```

## Advanced Features

### Energy Management

```bash
# Energy Mode
ENERGY_MODE=balanced              # economy, balanced, performance

# Honey Badger
HONEY_BADGER_ENABLED=true
HONEY_BADGER_POWER_BUDGET=100    # Watts
HONEY_BADGER_STRATEGY=dynamic
```

### Distributed Setup

```bash
# FluxShare Network
FLUXSHARE_ENABLED=true
FLUXSHARE_MOUNT=/mnt/fluxibri-models
FLUXSHARE_PROTOCOL=nfs            # nfs, smb

# Node Registry
NODE_REGISTRY_ENABLED=true
NODE_REGISTRY_BACKEND=redis
NODE_DISCOVERY=mdns               # mdns, static

# Hardware Configuration
HARDWARE_FILE=infra/hardware.yaml # Path to hardware inventory YAML file
```

### Cooperative Operations

```bash
# FluxiCollab
FLUXICOLLAB_ENABLED=true
FLUXICOLLAB_HUB_ADDR=localhost:9100

# Maintenance Mode
MAINTENANCE_MODE=false
MAINTENANCE_MESSAGE="Scheduled maintenance in progress"
```

## Migration & Compatibility

### Legacy Variables (Deprecated)

```bash
# Old → New
OLD_REDIS_ADDR → REDIS_HOST:REDIS_PORT
OLD_MODEL_DIR → MODEL_CACHE
OLD_LOG_LEVEL → FLUXIBRI_LOG_LEVEL
```

### Version-Specific

```bash
# Feature Flags
ENABLE_WARP_CORE=true             # v0.9+
ENABLE_WEB_RESEARCH=true          # v0.10+
ENABLE_LATENT_REASONING=true      # v0.11+
```

## References

- [Quickstart Guide](../technical/guides/Quickstart_Installation_Guide.md)
- [Environment Setup](../technical/guides/Environment.md)
- [Web Research Integration](../technical/guides/Web_Research_Integration.md)
- [Reranking Integration](../technical/guides/Reranking_Integration.md)
- [Latent Reasoning System](../technical/guides/Latent_Reasoning_System.md)

## Validation

Check your configuration:

```bash
# Validate environment
fluxibri validate-env

# Check prerequisites
make check-prereqs

# Test configuration
fluxibri self-check
```
