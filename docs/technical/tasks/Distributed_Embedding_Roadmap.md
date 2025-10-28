# Distributed Embedding Implementation Roadmap

# # Current Status (Phase 1 Complete ✅)

**Configuration & Documentation**: - ✅ Backend definitions in
`deploy/config/backends.yaml.example` - ✅ Environment variables in
`.env.example` and `.env.local` - ✅ Comprehensive architecture
documentation (600+ lines) - ✅ CHANGELOG entry with motivation and
benefits

**Models Configured**: - ✅ `sentence-transformers/all-MiniLM-L6-v2`
(384-dim, micro tier) - ✅ `nomic-ai/nomic-embed-text-v1.5` (768-dim,
small tier) - ✅ `cross-encoder/ms-marco-MiniLM-L-6-v2` (reranking)

# # Phase 2: Orchestrator Routing (IN PROGRESS)

**Goal**: Route embedding requests to distributed workers via llm-d

# ## Task 2.1: Create Embedding Router

**File**: `pkg/orchestrator/embedding_router.go` (NEW)

**Components**: 1. `EmbeddingRouter` struct:
`go    type EmbeddingRouter struct {        workers      []string           // Worker endpoints        strategy     string             // Load balancing strategy        currentIndex int                // Round-robin index        mu           sync.Mutex         // Thread safety    }`

2.  `NewEmbeddingRouter()`:
    - Load endpoints from Viper config
    - Initialize load balancing strategy (round-robin/weighted/random)
3.  `SelectWorker()`:
    - Round-robin implementation (default)
    - Weighted by worker capacity (optional)
    - Random selection (fallback)
4.  `EmbedText()` gRPC handler:
    - Select worker via load balancing
    - Forward request to distributed worker
    - Fallback to local embedding on failure

**Estimated Time**: 1-2 hours

# ## Task 2.2: Integrate with RAG Pipeline

**File**: `pkg/orchestrator/server.go` (MODIFY)

**Changes at lines 1203-1233** (query embedding):

**Before**:

``` go
if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
    queryEmbeds32, errEmbed := emb.Embed(ctx, preparedQuery)
    // ...
}
```

**After**:

``` go
if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
    logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Embedder selected successfully",
        "distributed", s.config.LLMDEnabled,
    )

    var queryEmbeds32 []float32
    var errEmbed error

    // NEW: Route to distributed workers when llm-d enabled
    if s.config.LLMDEnabled {
        queryEmbeds32, errEmbed = s.embedDistributed(ctx, preparedQuery)
    } else {
        queryEmbeds32, errEmbed = emb.Embed(ctx, preparedQuery)
    }

    if errEmbed == nil {
        logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Query embedding computed successfully",
            "embedding_dims", len(queryEmbeds32),
            "distributed", s.config.LLMDEnabled,
        )
        queryEmbedding = queryEmbeds32
    }
}
```

**New Method**: `embedDistributed()`

``` go
func (s *Server) embedDistributed(ctx context.Context, text string) ([]float32, error) {
    // Select worker based on load balancing strategy
    worker, err := s.embeddingRouter.SelectWorker()
    if err != nil {
        return nil, fmt.Errorf("select embedding worker: %w", err)
    }

    // Forward request to distributed worker
    resp, err := s.forwardEmbedRequest(ctx, worker, text)
    if err != nil {
        logging.Logger.Sugar().Warnw("❌ [DISTRIBUTED_EMBEDDING] Worker failed, falling back to local",
            "worker", worker,
            "error", err,
        )
        // Fallback to local embedding
        return s.embedLocal(ctx, text)
    }

    return resp.Embedding, nil
}
```

**Estimated Time**: 1 hour

# ## Task 2.3: Add Viper Configuration Helpers

**File**: `pkg/config/config.go` (MODIFY)

**Add to `LoadAll()`**:

``` go
// Embedding & reranking endpoints (Phase 9 - distributed RAG)
viper.BindEnv("LLMD_EMBEDDING_MICRO_ENDPOINT")
viper.BindEnv("LLMD_EMBEDDING_MICRO_MODEL")
viper.BindEnv("LLMD_EMBEDDING_SMALL_ENDPOINT")
viper.BindEnv("LLMD_EMBEDDING_SMALL_MODEL")
viper.BindEnv("LLMD_RERANKING_ENDPOINT")
viper.BindEnv("LLMD_RERANKING_MODEL")
viper.BindEnv("LLMD_EMBEDDING_LB_STRATEGY")
viper.BindEnv("LLMD_EMBEDDING_BATCH_SIZE")
viper.BindEnv("LLMD_EMBEDDING_BATCH_TIMEOUT_MS")

// Set defaults
viper.SetDefault("LLMD_EMBEDDING_MICRO_ENDPOINT", "http://embed_server:8125/v1/embeddings")
viper.SetDefault("LLMD_EMBEDDING_MICRO_MODEL", "sentence-transformers/all-MiniLM-L6-v2")
viper.SetDefault("LLMD_EMBEDDING_SMALL_ENDPOINT", "http://ollama:11434/api/embeddings")
viper.SetDefault("LLMD_EMBEDDING_SMALL_MODEL", "nomic-embed-text")
viper.SetDefault("LLMD_RERANKING_ENDPOINT", "http://rerank_server:8126/v1/rerank")
viper.SetDefault("LLMD_RERANKING_MODEL", "cross-encoder/ms-marco-MiniLM-L-6-v2")
viper.SetDefault("LLMD_EMBEDDING_LB_STRATEGY", "round-robin")
viper.SetDefault("LLMD_EMBEDDING_BATCH_SIZE", 16)
viper.SetDefault("LLMD_EMBEDDING_BATCH_TIMEOUT_MS", 50)
```

**Estimated Time**: 30 minutes

# # Phase 3: Worker Deployment

**Goal**: Deploy embedding and reranking services

# ## Task 3.1: Create `embed_server` Docker Service

**File**: `deploy/compose/docker-compose.yml` (MODIFY)

**Add service**:

``` yaml
services:
  embed_server:
    image: sentence-transformers/sentence-transformers:latest
    container_name: fluxibri-embed-server
    environment:
      MODEL_NAME: sentence-transformers/all-MiniLM-L6-v2
      PORT: 8125
    ports:
      - "8125:8125"
    networks:
      - fluxibri
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8125/health"]
      interval: 30s
      timeout: 10s
      retries: 3
    restart: unless-stopped
```

**Estimated Time**: 30 minutes

# ## Task 3.2: Configure Ollama with Nomic Embed

**File**: `deploy/compose/docker-compose.yml` (MODIFY)

**Update Ollama service**:

``` yaml
services:
  ollama:
    image: ollama/ollama:latest
# ... existing config ...
    environment:
# Pull nomic-embed-text on startup
      OLLAMA_MODELS: "nomic-embed-text,qwen2.5:0.5b"
    volumes:
      - ollama_data:/root/.ollama
# Pre-pull script
      - ./scripts/ollama_prepull.sh:/entrypoint.d/prepull.sh:ro
```

**Create script**: `scripts/ollama_prepull.sh`

``` bash
# !/bin/bash
set -e

echo "Pre-pulling Ollama models..."
ollama pull nomic-embed-text
ollama pull qwen2.5:0.5b
echo "✅ Models ready"
```

**Estimated Time**: 30 minutes

# ## Task 3.3: Create `rerank_server` Docker Service

**File**: `deploy/compose/docker-compose.yml` (MODIFY)

**Add service**:

``` yaml
services:
  rerank_server:
    image: cross-encoder/ms-marco-minilm:latest
    container_name: fluxibri-rerank-server
    environment:
      MODEL_NAME: cross-encoder/ms-marco-MiniLM-L-6-v2
      PORT: 8126
    ports:
      - "8126:8126"
    networks:
      - fluxibri
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8126/health"]
      interval: 30s
      timeout: 10s
      retries: 3
    restart: unless-stopped
```

**Estimated Time**: 30 minutes

# # Phase 4: Integration Testing

**Goal**: Validate distributed embedding functionality

# ## Task 4.1: Unit Tests

**File**: `pkg/orchestrator/embedding_router_test.go` (NEW)

**Test cases**: 1. `TestNewEmbeddingRouter`: Verify initialization from
config 2. `TestSelectWorker_RoundRobin`: Validate round-robin
distribution 3. `TestSelectWorker_NoWorkers`: Handle empty worker list
4. `TestEmbedText_Distributed`: End-to-end embedding request 5.
`TestEmbedText_Fallback`: Verify local fallback on worker failure

**Estimated Time**: 1 hour

# ## Task 4.2: Integration Tests

**File**: `tests/integration/distributed_embedding_test.go` (NEW)

**Test scenarios**: 1. **Distributed embedding**: Send 10 requests,
verify load balancing (25% per worker) 2. **Performance benchmark**:
Single-node vs distributed (expect 3-4× throughput) 3. **Worker
failure**: Kill one worker, verify fallback and continued operation 4.
**Reranking pipeline**: Embed → retrieve → rerank → validate top-k
results

**Estimated Time**: 1-2 hours

# ## Task 4.3: Performance Benchmarking

**Metrics to collect**: - Throughput: docs/sec (single-node vs
distributed) - Latency: ms/doc (P50, P95, P99) - Load distribution:
requests per worker (verify 25% each for 4 workers) - Fallback rate: %
requests using local embedding

**Tools**: - `scripts/benchmark_embedding.sh`: Send 100 concurrent
requests - Prometheus metrics:
`embedding_requests_total{worker="worker1"}`, `embedding_latency_ms`

**Estimated Time**: 1 hour

# # Phase 5: Open WebUI Integration

**Goal**: Configure Open WebUI RAG pipeline to use distributed embedding

# ## Task 5.1: Configure RAG Embedding Endpoint

**File**: `.env.local` (MODIFY)

**Verify settings** (already configured in Phase 1):

``` bash
# RAG Embedding Configuration
RAG_EMBEDDING_ENGINE=sentence-transformers
RAG_EMBEDDING_MODEL=sentence-transformers/all-MiniLM-L6-v2
RAG_EMBEDDING_MODEL_AUTO_UPDATE=true

# Reranking Model
RAG_RERANKING_ENGINE=sentence-transformers
RAG_RERANKING_MODEL=cross-encoder/ms-marco-MiniLM-L-6-v2
RAG_RERANKING_MODEL_AUTO_UPDATE=true

# Hybrid Search
ENABLE_RAG_HYBRID_SEARCH=true
RAG_HYBRID_BM25_WEIGHT=0.5
RAG_TOP_K=3
RAG_TOP_K_RERANKER=3
```

**Estimated Time**: 15 minutes

# ## Task 5.2: Test RAG Retrieval

**Manual testing**: 1. Upload test document to Open WebUI (e.g.,
`AGENTS.md`, 2000+ lines) 2. Ask query requiring retrieval (e.g., "What
is the embedding configuration pattern?") 3. Verify distributed
embedding in orchestrator logs:
`[QUERY_EMBEDDING] Embedder selected successfully, distributed=true    [DISTRIBUTED_EMBEDDING] Routing to worker: http://embed_server:8125    [QUERY_EMBEDDING] Query embedding computed successfully, embedding_dims=384`
4. Check load balancing: 4 requests → 1 to each worker (25%) 5. Verify
reranking: Top-k=3 after reranking

**Estimated Time**: 30 minutes

# ## Task 5.3: Validate Hybrid Search

**Test cases**: 1. **BM25 only**: Disable semantic search, verify
keyword matching 2. **Semantic only**: Disable BM25, verify
embedding-based retrieval 3. **Hybrid (50/50)**: Verify both BM25 and
semantic contribute equally 4. **Reranking quality**: Compare top-k
results before/after reranking

**Estimated Time**: 30 minutes

# # Total Timeline Estimate

  Phase         Tasks                    Estimated Time
  ------------- ------------------------ ----------------
  **Phase 2**   Orchestrator routing     2-3 hours
  **Phase 3**   Worker deployment        1.5 hours
  **Phase 4**   Integration testing      2-3 hours
  **Phase 5**   Open WebUI integration   1-1.5 hours
  **Total**                              **7-10 hours**

# # Success Criteria

**Distributed Embedding Integration Complete ✅ WHEN**: - ✅ Embedding
models deployed to small workers (embed_server, Ollama, rerank_server) -
✅ Orchestrator routes embedding requests to distributed workers - ✅
Load balancing functional (no hot spots, \~25% per worker) - ✅ Fallback
to local embedding on distributed failure - ✅ Open WebUI RAG pipeline
uses distributed embedding (transparent) - ✅ Performance improvement
validated (3-4× throughput: 50 → 200 docs/sec) - ✅ Documentation
updated with architecture + benchmarks

# # Decision Points for User

**User Input Needed**:

1.  **Embedding Model Selection**:
    - Use all-MiniLM-L6-v2 (384-dim, faster) or nomic-embed-text
        (768-dim, higher quality)?
    - **Recommendation**: Deploy both, route by use case (speed vs
        quality)
2.  **Worker Assignment**:
    - How many workers for embedding vs inference?
    - **Recommendation**: 2 embedding workers, 2 inference workers
        (balanced)
3.  **Load Balancing Strategy**:
    - Round-robin (equal distribution) or weighted (by capacity)?
    - **Recommendation**: Round-robin for simplicity (predictable
        performance)
4.  **Reranking Tier**:
    - Synchronous (blocking) or asynchronous (queue-based)?
    - **Recommendation**: Asynchronous (better UX for Open WebUI)
5.  **Fallback Behavior**:
    - Fail request if distributed embedding unavailable or fallback to
        local?
    - **Recommendation**: Fallback to local (graceful degradation)

# # Next Immediate Action

**Start with Phase 2, Task 2.1**: 1. Create
`pkg/orchestrator/embedding_router.go` 2. Implement `EmbeddingRouter`
struct with round-robin load balancing 3. Add `SelectWorker()` method 4.
Test locally with mock endpoints

**Estimated Time**: 1-2 hours

**Command to get started**:

``` bash
# Create new file
touch pkg/orchestrator/embedding_router.go

# Add to git
git add pkg/orchestrator/embedding_router.go

# Start coding (use Distributed_Embedding_Architecture.md as reference)
code pkg/orchestrator/embedding_router.go
```
