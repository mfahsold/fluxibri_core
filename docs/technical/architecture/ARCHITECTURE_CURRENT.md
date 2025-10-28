# Fluxibri Architecture (Current State)

**Status**: Phase 2 Complete (llm-d Integration) **Last Updated**:
2025-10-27 **Supersedes**: All previous "v2.0 architecture" references

This document is the **single source of truth** for Fluxibri's
architecture. For historical architecture (Phase 1, CGO workers), see
`docs/archive/architecture_legacy/`.

# # Table of Contents

1.  [Overview](#overview)
2.  [Deployment Modes](#deployment-modes)
    - [Dev/Standalone Mode](#devstandalone-mode)
    - [Kubernetes Mode](#kubernetes-mode)
3.  [Core Components](#core-components)
4.  [Backend Architecture](#backend-architecture)
5.  [Data Flow](#data-flow)
6.  [Storage Architecture](#storage-architecture)

------------------------------------------------------------------------

# # Overview

Fluxibri is an **offline-first AI orchestration platform** with dual
deployment modes:

-   **Dev/Standalone**: Docker Compose with HTTP backends (Ollama, vLLM)
-   **Kubernetes**: llm-d Gateway API with InferencePools (multi-tier
    routing)

**Key Design Principles**: - Offline-first (no mandatory cloud
dependencies) - Warp-Core compression (50-80% token reduction) -
Multi-backend support (HTTP + Gateway API) - Event-based timeouts (ARM64
cold start resilience)

------------------------------------------------------------------------

# # Deployment Modes

# ## Dev/Standalone Mode

**Use Case**: Local development, testing, single-machine deployments

**Architecture**:

    ┌─────────────────────────────────────────────────────────────────┐
    │                         User / Client                           │
    └───────────────────────────────┬─────────────────────────────────┘
                                    │
                        ┌───────────▼──────────┐
                        │   API Server :8100   │
                        │  (OpenAI-compatible) │
                        └───────────┬──────────┘
                                    │
                        ┌───────────▼──────────┐
                        │  Orchestrator :9000  │
                        │  (Job Routing)       │
                        └───────────┬──────────┘
                                    │
                ┌───────────────────┼───────────────────┐
                │                   │                   │
        ┌───────▼────────┐  ┌──────▼──────┐  ┌────────▼────────┐
        │ Ollama :11434  │  │ vLLM :8000  │  │ Whisper (binary)│
        │ (TinyLlama)    │  │ (Mistral-7B)│  │ (Voice-to-Text) │
        └────────────────┘  └─────────────┘  └─────────────────┘
                │                   │
        ┌───────▼──────────────────▼────┐
        │   Retriever :9001             │
        │   (Warp-Core Index)           │
        └───────────┬───────────────────┘
                    │
        ┌───────────▼───────────┐
        │   Redis :6379         │
        │   (Job Queue/State)   │
        └───────────────────────┘

**Backend Selection**: - `FLUXIBRI_BACKEND=ollama` → Ollama (TinyLlama
1.1B) - `FLUXIBRI_BACKEND=vllm` → vLLM (Phi-3.5, Mistral-7B) -
Configured via `.env` / `.env.local`

**Storage**: - Models: `/models` volume (shared across containers) -
Warp-Core: `context_builder/` directory - Redis: Ephemeral (container
restart = data loss)

------------------------------------------------------------------------

# ## Kubernetes Mode

**Use Case**: Production, multi-node clusters, high availability

**Architecture**:

    ┌─────────────────────────────────────────────────────────────────┐
    │                    External Traffic (Users)                     │
    └───────────────────────────────┬─────────────────────────────────┘
                                    │
                        ┌───────────▼──────────┐
                        │  Envoy Gateway       │
                        │  (Gateway API)       │
                        └───────────┬──────────┘
                                    │
                        ┌───────────▼──────────────────────┐
                        │  HTTPRoute (fluxibri-api)        │
                        │  /api/* → API Server             │
                        │  /llmd/micro → InferencePool-micro│
                        │  /llmd/small → InferencePool-small│
                        │  /llmd/big   → InferencePool-big  │
                        └───────────┬──────────────────────┘
                                    │
                ┌───────────────────┼───────────────────┐
                │                   │                   │
        ┌───────▼────────┐  ┌──────▼──────┐  ┌────────▼────────┐
        │ API Server Pod │  │Orchestrator │  │ Retriever Pod   │
        │ :8100          │  │ Pod :9000   │  │ :9001           │
        └────────────────┘  └──────┬──────┘  └─────────────────┘
                                    │
                ┌───────────────────┼───────────────────┐
                │                   │                   │
        ┌───────▼────────┐  ┌──────▼──────┐  ┌────────▼────────┐
        │InferencePool   │  │InferencePool│  │InferencePool    │
        │ micro (2 pods) │  │small (2 pods)  │ big (1 pod)     │
        │ TinyLlama 1.1B │  │Phi-3.5 3.8B │  │ Mistral 7B      │
        │ CPU-only       │  │ CPU/GPU     │  │ GPU-required    │
        │ 2-4GB RAM      │  │ 8-12GB RAM  │  │ 16-24GB + PVC   │
        └────────────────┘  └─────────────┘  └─────────────────┘
                │                   │                   │
                └───────────────────┼───────────────────┘
                                    │
                        ┌───────────▼──────────┐
                        │   vLLM Engine        │
                        │   (Backend Runtime)  │
                        └──────────────────────┘

**Backend Selection** (Cascade Logic): 1. **Query Complexity Analysis**
(0.0-1.0 score) 2. **Tier Selection**: - Simple (0.0-0.3) → `micro`
(TinyLlama 1.1B) - Medium (0.3-0.7) → `small` (Phi-3.5 3.8B) - Complex
(0.7-1.0) → `big` (Mistral 7B) 3. **Fallback**: If tier unavailable,
cascade to next tier

**Persistent Storage** (4 PVCs): - `fluxibri-models` (50Gi): Shared
model files - `fluxibri-warp-core` (10Gi): Compressed embeddings -
`fluxibri-redis` (5Gi): Job queue persistence - `fluxibri-big-model`
(20Gi): Big-tier model cache

------------------------------------------------------------------------

# # Core Components

# ## API Server (Port 8100)

-   **Purpose**: OpenAI-compatible HTTP API
-   **Endpoints**: `/v1/chat/completions`, `/v1/embeddings`
-   **Auth**: Optional API key (`FLUXIBRI_API_KEY`)
-   **Tech**: Go + `gin` framework

# ## Orchestrator (Port 9000)

-   **Purpose**: Job routing, cascade logic, timeout management
-   **Backend Routing**:
    - Dev: HTTP requests to Ollama/vLLM
    - K8s: HTTP requests to llm-d Gateway API → InferencePools
-   **Sliding Window Timeouts**: ARM64 cold start resilient (69s TTFT)
-   **Telemetry**: Prometheus metrics (`cascade_*`, `latent_steering_*`)

# ## Retriever (Port 9001)

-   **Purpose**: Warp-Core index serving
-   **Compression**: 50-80% token reduction
-   **Storage**: `.warp.gob` files + `.mp4` residuals
-   **Interface**: gRPC (mTLS in production)

# ## Redis (Port 6379)

-   **Purpose**: Job queue, backend registry, cascade state
-   **Keys**:
    - `fluxibri:jobs:*` (job metadata)
    - `fluxibri:nodes:*` (backend health)
    - `fluxibri:cascade:*` (tier routing state)

------------------------------------------------------------------------

# # Backend Architecture

# ## HTTP Backends (Dev/Standalone)

**Ollama** (Default): - **Model**: TinyLlama 1.1B - **Port**: 11434 -
**Use Case**: Fast inference, low resource usage - **Config**:
`FLUXIBRI_BACKEND=ollama`

**vLLM** (Optional): - **Models**: Phi-3.5 Mini 3.8B, Mistral 7B -
**Port**: 8000 - **Use Case**: Higher quality, GPU acceleration -
**Config**: `FLUXIBRI_BACKEND=vllm`

# ## llm-d Gateway API (Kubernetes)

**InferencePool CRDs** (3 Tiers):

  Tier    Model            Replicas   Resources         Use Case
  ------- ---------------- ---------- ----------------- -----------------
  Micro   TinyLlama 1.1B   2          CPU, 2-4GB RAM    Simple queries
  Small   Phi-3.5 3.8B     2          CPU/GPU, 8-12GB   Medium queries
  Big     Mistral 7B       1          GPU, 16-24GB      Complex queries

**Gateway Routing**:

``` yaml
# HTTPRoute configuration
spec:
  rules:
    - matches:
        - path:
            type: PathPrefix
            value: /llmd/micro
      backendRefs:
        - name: micro-inference-pool
    - matches:
        - path:
            type: PathPrefix
            value: /llmd/small
      backendRefs:
        - name: small-inference-pool
    - matches:
        - path:
            type: PathPrefix
            value: /llmd/big
      backendRefs:
        - name: big-inference-pool
```

**Orchestrator Integration**:

``` go
// Backend selection (pkg/orchestrator/server.go)
tier := classifyQueryComplexity(request.Messages) // → micro|small|big
endpoint := fmt.Sprintf("http://envoy-gateway/llmd/%s", tier)
```

------------------------------------------------------------------------

# # Data Flow

# ## Query Processing (End-to-End)

        1. User Request
       └─> API Server (:8100) /v1/chat/completions
           └─> Orchestrator (:9000) SubmitJob(messages, backend)
               ├─> Retriever (:9001) QueryWarpIndex(messages)
               │   └─> Returns: Compressed context (50-80% reduction)
               ├─> Redis (:6379) EnqueueJob(job_id, metadata)
               └─> Backend Selection:
                   ├─ Dev Mode:
                   │  └─> HTTP POST → Ollama/vLLM
                   └─ K8s Mode:
                      └─> HTTP POST → Envoy Gateway
                          └─> HTTPRoute → InferencePool (micro/small/big)
                              └─> vLLM Engine → Model Inference
                                  └─> Streaming Response

        2. Token Streaming
       └─> Backend → Orchestrator → API Server → User
           └─> Event-based timeout monitoring (sliding window)

# ## Warp-Core Compression Pipeline

        1. Context Ingestion
       └─> context_builder CLI:
           ├─> Load documents from /models/context/
           ├─> Generate embeddings (embed_server :8125)
           ├─> Compress with PCA + quantization
           ├─> Store residuals as MP4 frames (GPU decode)
           └─> Write index: context_builder/llama_index.warp.gob

        2. Retrieval (Query Time)
       └─> Retriever gRPC server:
           ├─> Load .warp.gob index
           ├─> Query similarity search (compressed embeddings)
           ├─> Decode residuals (MP4 → GPU)
           ├─> Reconstruct full embeddings
           └─> Return top-k results (50-80% fewer tokens)

------------------------------------------------------------------------

# # Storage Architecture

# ## Dev/Standalone Volumes

``` yaml
volumes:
  - type: bind
    source: ./models
    target: /models  # Shared across all containers
  - type: bind
    source: ./context_builder
    target: /app/context_builder  # Warp-Core index
  - redis-data:  # Named volume (ephemeral)
```

# ## Kubernetes PVCs

``` yaml
# fluxibri-models (50Gi, ReadWriteMany)
- Shared by: API Server, Orchestrator, InferencePools
- Content: Model files (TinyLlama, Phi-3.5, Mistral-7B)

# fluxibri-warp-core (10Gi, ReadWriteMany)
- Shared by: Retriever, context_builder Job
- Content: .warp.gob index, .mp4 residuals

# fluxibri-redis (5Gi, ReadWriteOnce)
- Used by: Redis StatefulSet
- Content: Job queue, backend registry

# fluxibri-big-model (20Gi, ReadWriteOnce)
- Used by: Big InferencePool only
- Content: Mistral-7B model cache (faster cold starts)
```

------------------------------------------------------------------------

# # Key Changes (Phase 2)

**Removed**: - ❌ LocalAI service (replaced by llm-d InferencePools) -
❌ CGO-based llama.cpp workers (archived to scripts/archive/) - ❌
Hardcoded worker tiers (now dynamic via llm-d)

**Added**: - ✅ llm-d Gateway API integration (Kubernetes mode) - ✅
InferencePool CRDs (3 tiers: micro/small/big) - ✅ Dual-mode backend
architecture (HTTP + Gateway API) - ✅ Envoy Gateway + HTTPRoute
routing - ✅ Persistent storage (4 PVCs for K8s)

**Improved**: - 🔄 Event-based timeout system (ARM64 resilience) - 🔄
Helm templates (DRY refactoring: 415→73 lines, -82%) - 🔄 Configuration
management (Viper-only pattern)

------------------------------------------------------------------------

# # Related Documentation

-   **Deployment**: [docs/how-to/deploy/](../../how-to/deploy/)
-   **Configuration**:
    [docs/technical/guides/Config_Pattern_Comparison.md](../guides/Config_Pattern_Comparison.md)
-   **Testing**:
    [docs/technical/guides/Testing_Enhanced_Cascade.md](../guides/Testing_Enhanced_Cascade.md)
-   **Phase 2 Tasks**: [docs/technical/tasks/](../tasks/)
-   **Historical Architecture**:
    [docs/archive/architecture_legacy/](../../archive/architecture_legacy/)

------------------------------------------------------------------------

**Last Updated**: 2025-10-27 **Phase**: 2 (llm-d Integration Complete)
**Next Phase**: 3 (Orchestrator Wiring + kind Deployment)
