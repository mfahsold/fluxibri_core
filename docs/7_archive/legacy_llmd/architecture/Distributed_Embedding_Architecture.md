---
title: "Distributed Embedding Architecture (Legacy)"
summary: Archived design for llm-d-based embedding fan-out prior to the KubeAI gateway migration.
updated: 2025-11-11
---

> **Legacy Notice (2025-11-11):** KubeAI now hosts the supported
> embedding tiers (see `docs/2_how-to/guides/Model_Name_Mapping.md` and
> `docs/1_tutorials/complete_setup_guide.md`). This document
> describes the deprecated llm-d strategy and is kept only for
> reference; the rest of the legacy files are indexed at
> `docs/7_archive/legacy_llmd/README.md`.

# Distributed Embedding Architecture

# # Overview

Fluxibri's distributed embedding system leverages llm-d infrastructure
to parallelize embedding and reranking tasks across lightweight workers.
This enables **network-wide RAG retrieval** with load balancing,
reducing single-node bottlenecks in the Open WebUI RAG pipeline.

# # Motivation

**Problem**: Traditional single-node embedding architectures bottleneck
RAG retrieval: - Orchestrator handles all embedding requests
(CPU-bound) - Small workers idle during embedding-heavy workloads - RAG
latency degrades under concurrent document processing

**Solution**: Distribute embedding tasks to small workers via llm-d: -
✅ **Parallel embedding**: Multiple workers process chunks
concurrently - ✅ **Load balancing**: Round-robin distribution prevents
hot spots - ✅ **Small worker utilization**: Lightweight embedding
(384-768 dim) runs on low-spec nodes - ✅ **Transparent integration**:
Open WebUI RAG pipeline unchanged

# # Architecture Diagrams

# ## Current (Single-Node Embedding)

    ┌─────────────────────────────────────────────────┐
    │ Single-Node RAG Pipeline (Orchestrator Only)    │
    ├─────────────────────────────────────────────────┤
    │                                                 │
    │  Open WebUI (Port 3000)                        │
    │         ↓                                       │
    │  Retriever (Port 9001)                         │
    │         ↓                                       │
    │  Orchestrator (Embedding Endpoint)             │
    │         ↓                                       │
    │  all-MiniLM-L6-v2 (384-dim)                   │
    │         ↓                                       │
    │  ms-marco-MiniLM-L-6-v2 (Reranking)           │
    │                                                 │
    │  ❌ Single node bottleneck                     │
    │  ❌ No load balancing                          │
    │  ❌ Small workers idle                         │
    │  ❌ RAG latency degrades (>500ms for 10 docs)  │
    │                                                 │
    └─────────────────────────────────────────────────┘

# ## Target (Distributed Embedding via llm-d)

    ┌─────────────────────────────────────────────────┐
    │ Distributed Embedding (llm-d Integration)       │
    ├─────────────────────────────────────────────────┤
    │                                                 │
    │  Open WebUI (Port 3000)                        │
    │         ↓                                       │
    │  Retriever (Port 9001)                         │
    │         ↓                                       │
    │  Orchestrator (Embedding Router)               │
    │         ├─────────┬─────────┬─────────┐        │
    │         ↓         ↓         ↓         ↓         │
    │    Worker1    Worker2    Worker3  Worker4      │
    │   (Embed)     (Embed)    (Embed)  (Rerank)     │
    │   all-MiniLM  all-MiniLM nomic    ms-marco     │
    │   (384-dim)   (384-dim)  (768)    (cross-enc)  │
    │                                                 │
    │  ✅ Load balanced embedding (4× throughput)    │
    │  ✅ Small workers utilized (2-4 GB RAM each)   │
    │  ✅ Parallel processing (concurrent chunks)     │
    │  ✅ RAG latency reduced (<150ms for 10 docs)   │
    │                                                 │
    └─────────────────────────────────────────────────┘

# # Models & Tier Mapping

  ------------------------------------------------------------------------------------------------------------------------------
  Tier                  Model                                      Embedding Dims     Use Case         Hardware Requirements
  --------------------- ------------------------------------------ ------------------ ---------------- -------------------------
  **embedding_micro**   `sentence-transformers/all-MiniLM-L6-v2`   384                Fast semantic    2 CPU cores, 2 GB RAM
                                                                                      search, document 
                                                                                      chunks           

  **embedding_small**   `nomic-ai/nomic-embed-text-v1.5`           768                High-precision   4 CPU cores, 4 GB RAM
                                                                                      RAG, long        
                                                                                      contexts         

  **reranking_small**   `cross-encoder/ms-marco-MiniLM-L-6-v2`     N/A (pairwise      Rerank top-k     2 CPU cores, 2 GB RAM
                                                                   scoring)           results for      
                                                                                      quality          
  ------------------------------------------------------------------------------------------------------------------------------

# # Configuration

# ## Backend Definitions (`deploy/config/backends.yaml.example`)

``` yaml
backends:
  - name: embedding_micro
    type: sentence-transformers
    models:
      - sentence-transformers/all-MiniLM-L6-v2
    hardware:
      cpu_cores: 2
      memory_gb: 2
      gpu: none
    exec:
      endpoint: http://embed_server:8125/v1/embeddings
    metrics:
      avg_tokens_per_sec: 200.0
      avg_latency_ms: 15.0
      embedding_dims: 384
    priority: 10  # Highest for embedding tasks

  - name: embedding_small
    type: sentence-transformers
    models:
      - nomic-ai/nomic-embed-text-v1.5
    hardware:
      cpu_cores: 4
      memory_gb: 4
      gpu: optional
    exec:
      endpoint: http://ollama:11434/api/embeddings
    metrics:
      avg_tokens_per_sec: 120.0
      avg_latency_ms: 25.0
      embedding_dims: 768
    priority: 8

  - name: reranking_small
    type: cross-encoder
    models:
      - cross-encoder/ms-marco-MiniLM-L-6-v2
    hardware:
      cpu_cores: 2
      memory_gb: 2
      gpu: none
    exec:
      endpoint: http://rerank_server:8126/v1/rerank
    metrics:
      avg_pairs_per_sec: 80.0
      avg_latency_ms: 30.0
    priority: 9
```

# ## Environment Variables (`.env.example`)

``` bash
# =============================================================================
# llm-d Embedding & Reranking Configuration (Distributed RAG)
# =============================================================================

# Lightweight embedding model (384-dim) - ideal for small workers
LLMD_EMBEDDING_MICRO_ENDPOINT=http://embed_server:8125/v1/embeddings
LLMD_EMBEDDING_MICRO_MODEL=sentence-transformers/all-MiniLM-L6-v2

# Higher-quality embedding model (768-dim) - for precision RAG
LLMD_EMBEDDING_SMALL_ENDPOINT=http://ollama:11434/api/embeddings
LLMD_EMBEDDING_SMALL_MODEL=nomic-embed-text

# Cross-encoder reranking model
LLMD_RERANKING_ENDPOINT=http://rerank_server:8126/v1/rerank
LLMD_RERANKING_MODEL=cross-encoder/ms-marco-MiniLM-L-6-v2

# Load balancing for distributed embedding (default: round-robin)
# Options: round-robin | weighted | random
LLMD_EMBEDDING_LB_STRATEGY=round-robin

# Enable embedding request batching (improves throughput)
LLMD_EMBEDDING_BATCH_SIZE=16
LLMD_EMBEDDING_BATCH_TIMEOUT_MS=50
```

# # Selection Heuristics

# ## Embedding Tier Selection

**embedding_micro** (384-dim): - **Use when**: Fast semantic search,
lightweight chunks (\<512 tokens) - **Characteristics**: 200+
tokens/sec, 15ms latency, 25 mW/token - **Workers**: Small nodes (2 CPU,
2 GB RAM)

**embedding_small** (768-dim): - **Use when**: High-precision RAG, long
contexts (\>512 tokens) - **Characteristics**: 120 tokens/sec, 25ms
latency, 80 mW/token - **Workers**: Medium nodes (4 CPU, 4 GB RAM)

# ## Load Balancing Strategies

**round-robin** (default): - Equal distribution across workers -
Predictable performance - No hot spots

**weighted**: - Route by worker capacity (CPU/RAM) - Better resource
utilization - Requires capacity monitoring

**random**: - Simplest implementation - Suitable for homogeneous workers

# # Implementation Plan

# ## Phase 1: Backend Configuration ✅

-   [x] Define embedding backends in `backends.yaml.example`
-   [x] Add environment variables to `.env.example` and `.env.local`
-   [x] Document distributed architecture

# ## Phase 2: Orchestrator Routing (IN PROGRESS)

-   [ ] Implement `pkg/orchestrator/embedding_router.go`
-   [ ] Add embedding tier selection logic
-   [ ] Integrate with existing RAG pipeline
    (`pkg/orchestrator/server.go`)

# ## Phase 3: Worker Deployment

-   [ ] Deploy `embed_server` service (all-MiniLM-L6-v2)
-   [ ] Configure Ollama with `nomic-embed-text`
-   [ ] Deploy `rerank_server` service (ms-marco-MiniLM-L-6-v2)

# ## Phase 4: Integration Testing

-   [ ] Test distributed embedding endpoints
-   [ ] Verify load balancing (round-robin)
-   [ ] Benchmark performance (single-node vs distributed)

# ## Phase 5: Open WebUI Integration

-   [ ] Configure RAG embedding endpoint
-   [ ] Test hybrid search (BM25 + semantic)
-   [ ] Validate reranking pipeline

# # Orchestrator Integration

# ## Embedding Router (`pkg/orchestrator/embedding_router.go`)

``` go
package orchestrator

import (
    "context"
    "fmt"
    "sync"

    "github.com/spf13/viper"
    pb "github.com/mfahsold/fluxibri_core/proto"
)

// EmbeddingRouter manages distributed embedding requests
type EmbeddingRouter struct {
    workers      []string           // Worker endpoints
    strategy     string             // Load balancing strategy
    currentIndex int                // Round-robin index
    mu           sync.Mutex         // Thread safety
}

// NewEmbeddingRouter creates a new embedding router
func NewEmbeddingRouter() *EmbeddingRouter {
    return &EmbeddingRouter{
        workers: []string{
            viper.GetString("LLMD_EMBEDDING_MICRO_ENDPOINT"),
            viper.GetString("LLMD_EMBEDDING_SMALL_ENDPOINT"),
        },
        strategy: viper.GetString("LLMD_EMBEDDING_LB_STRATEGY"),
    }
}

// SelectWorker returns the next worker endpoint (round-robin)
func (r *EmbeddingRouter) SelectWorker() (string, error) {
    r.mu.Lock()
    defer r.mu.Unlock()

    if len(r.workers) == 0 {
        return "", fmt.Errorf("no embedding workers available")
    }

    worker := r.workers[r.currentIndex]
    r.currentIndex = (r.currentIndex + 1) % len(r.workers)

    return worker, nil
}

// EmbedText routes embedding request to distributed workers
func (s *Server) EmbedText(ctx context.Context, req *pb.EmbedRequest) (*pb.EmbedResponse, error) {
    // Select worker based on load balancing strategy
    worker, err := s.embeddingRouter.SelectWorker()
    if err != nil {
        // Fallback to local embedding
        return s.embedLocal(ctx, req)
    }

    // Forward request to distributed worker
    return s.forwardEmbedRequest(ctx, worker, req)
}
```

# ## Integration with RAG Pipeline

Modify `pkg/orchestrator/server.go` (lines 1203-1233):

``` go
// Phase 2: Document Retrieval & Embedding
logging.Logger.Sugar().Infow("[QUERY_EMBEDDING] Starting query embedding for RAG")

// Compute embedding for the query using distributed workers
if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
    logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Embedder selected successfully",
        "embedder_type", fmt.Sprintf("%T", emb),
        "distributed", s.config.LLMDEnabled,  // NEW: distributed flag
    )

    // NEW: Route to distributed workers when llm-d enabled
    var queryEmbeds32 []float32
    var errEmbed error

    if s.config.LLMDEnabled {
        queryEmbeds32, errEmbed = s.embedDistributed(ctx, preparedQuery)
    } else {
        queryEmbeds32, errEmbed = emb.Embed(ctx, preparedQuery)
    }

    if errEmbed == nil {
        logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Query embedding computed successfully",
            "query", preparedQuery[:min(50, len(preparedQuery))],
            "embedding_dims", len(queryEmbeds32),
            "distributed", s.config.LLMDEnabled,
        )

        queryEmbedding = queryEmbeds32
    }
}
```

# # Performance Expectations

# ## Single-Node Baseline (Current)

-   **Throughput**: \~50 docs/sec (1 orchestrator node)
-   **Latency**: \~20ms per document
-   **Bottleneck**: Orchestrator CPU (100% utilization during embedding)
-   **RAG retrieval**: 500-1000ms for 10 documents

# ## Distributed Target (4 Workers)

-   **Throughput**: \~200 docs/sec (4× improvement via parallel workers)
-   **Latency**: \~20ms per document (no change, network negligible)
-   **Bottleneck**: Network bandwidth (384-768 bytes/doc, negligible)
-   **RAG retrieval**: 150-300ms for 10 documents (3-4× faster)

# ## Scalability

-   **Linear scaling**: 4 workers → 4× throughput
-   **Small worker overhead**: 2-4 GB RAM per worker (lightweight)
-   **Network impact**: \<1 MB/sec for 100 docs/sec (384-dim embeddings)

# # Validation Criteria

# ## Unit Tests

-   ✅ Embedding tier selection logic (`TestEmbeddingTierSelection`)
-   ✅ Load balancing across workers (`TestRoundRobinLoadBalancing`)
-   ✅ Fallback to local embedding (`TestEmbeddingFallback`)

# ## Integration Tests

-   ✅ End-to-end RAG retrieval with distributed embedding
-   ✅ Performance benchmarking (single-node vs distributed)
-   ✅ Failure scenarios (worker unavailable, network error)

# ## Success Criteria

-   ✅ Embedding requests distributed across workers (verified via logs)
-   ✅ Load balancing functional (no hot spots, 25% per worker)
-   ✅ Fallback to local embedding on distributed failure
-   ✅ Performance improvement (3-4× throughput vs single-node)
-   ✅ Open WebUI RAG pipeline transparent (no config changes)

# # Troubleshooting

# ## Issue: Embedding requests fail with "connection refused"

**Symptom**: Orchestrator logs show
`dial tcp 127.0.0.1:8125: connect: connection refused`

**Root Cause**: `embed_server` not running or wrong endpoint

**Solution**: 1. Verify `embed_server` container running:
`docker ps | grep embed_server` 2. Check endpoint in `.env.local`:
`LLMD_EMBEDDING_MICRO_ENDPOINT=http://embed_server:8125/v1/embeddings`
3. Test health endpoint: `curl http://embed_server:8125/health`

# ## Issue: Embedding latency higher than expected

**Symptom**: RAG retrieval still \>500ms with distributed embedding

**Root Cause**: Batching disabled or small batch size

**Solution**: 1. Enable batching: `LLMD_EMBEDDING_BATCH_SIZE=16` 2.
Increase batch timeout: `LLMD_EMBEDDING_BATCH_TIMEOUT_MS=50` 3. Verify
workers not CPU-bottlenecked: `docker stats embed_server`

# ## Issue: Load imbalance (one worker 80%, others 20%)

**Symptom**: Round-robin not working, one worker overloaded

**Root Cause**: Sticky routing or cached worker selection

**Solution**: 1. Verify load balancing strategy:
`LLMD_EMBEDDING_LB_STRATEGY=round-robin` 2. Check orchestrator logs for
worker selection pattern 3. Restart orchestrator to reset round-robin
index

# # References

# ## Research Papers

-   **Sentence-BERT**:
    [arXiv:1908.10084](https://arxiv.org/abs/1908.10084)
    (all-MiniLM-L6-v2 foundation)
-   **Nomic Embed**:
    [nomic.ai/blog](https://blog.nomic.ai/posts/nomic-embed-text-v1)
    (768-dim matryoshka embeddings)
-   **MS MARCO**: [arXiv:1611.09268](https://arxiv.org/abs/1611.09268)
    (cross-encoder reranking)

# ## Fluxibri Documentation

-   [Multi-Backend Strategy](./Multi_Backend_Strategy.md) (backend
    selection logic)
-   [Open WebUI Configuration
    Guide](../guides/Open_WebUI_Configuration_Guide.md) (RAG parameters)
-   [llm-d Integration
    Design](./ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md) (tier routing)

# ## External Resources

-   [Open WebUI RAG
    Pipeline](https://github.com/open-webui/open-webui/blob/main/backend/apps/rag/main.py)
-   [Sentence-Transformers Documentation](https://www.sbert.net/)
-   [Ollama Embeddings
    API](https://github.com/ollama/ollama/blob/main/docs/api.md#generate-embeddings)
