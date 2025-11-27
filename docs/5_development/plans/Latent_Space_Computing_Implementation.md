# Latent Space Computing (LSC) Implementation Plan

**Subtitle:** *The hummingbird thinks in flight patterns, not chirps.*

# # Executive Summary

**Goal:** Enable Fluxibri to perform most reasoning in a **continuous
latent space** (compact vector representations) rather than verbose
token chains, reducing both token generation cost and energy consumption
while maintaining or improving reasoning quality.

**Core Insight (from Meta FAIR's CoConut paper):** Most word tokens in
Chain-of-Thought (CoT) are for textual coherence, not reasoning.
Critical planning steps require backtracking and breadth-first
exploration---difficult when committed to discrete tokens. By reasoning
in **continuous hidden states** (latent space), models can encode
multiple possibilities simultaneously and eliminate bad paths
progressively.

**Success Metrics:** - **25-50% fewer tokens** generated for equivalent
or better accuracy - **20%+ lower Joules/answer** on CPU inference -
**p50 latency** maintained or improved despite lower token count -
**Recall@k** on Warp retrieval degradation \<5% after quantization

**Timeline:** 4 phases over 8-12 weeks (60-90 engineering hours)

# # 1. What is Latent Space Computing?

# ## 1.1 Research Context

**Traditional Chain-of-Thought (CoT):** - Model generates explicit
reasoning steps: "First, calculate X. Then, Y. Finally, Z." - Every
intermediate token consumes compute + energy - Model commits to one path
early → hard to backtrack when wrong

**Latent Space Reasoning (LSC/CoConut):** - Model operates on
**continuous hidden states** (vectors) between `<BOT>`{=html} and
`<EOT>`{=html} special tokens - Hidden state `h_t` fed directly as next
input embedding (no tokenization) - Model can **encode multiple possible
next steps** in a single latent vector - Breadth-First Search (BFS)
emerges: prune bad options progressively, not immediately

**Key Papers:** 1. **CoConut (Meta FAIR, Dec 2024):** "Training Large
Language Models to Reason in a Continuous Latent Space"
([arXiv:2412.06769](https://arxiv.org/abs/2412.06769)) - Introduced
`<BOT>`{=html}/`<EOT>`{=html} tokens to mark latent reasoning
sequences - Multi-stage curriculum: gradually replace language CoT steps
with latent thoughts - Emergent BFS behavior: continuous thoughts encode
distributions over next steps - 97% accuracy on ProsQA
(planning-intensive logic) vs. 77.5% with CoT

2.  **Deliberation via Cache Augmentation (Dec 2024):**
    ([arXiv:2412.17747](https://huggingface.co/papers/2412.17747))
    - Offline coprocessor augments KV cache with latent embeddings
    - Frozen decoder achieves lower perplexity on subsequent tokens
    - Asynchronous: language model functions normally if coprocessor
        unavailable
3.  **Perceiver IO (Jaegle et al., 2021):**
    - Fixed-size latent array attends to variable-length inputs
    - Decouples compute cost from input length (constant latent width)
4.  **World Models / Dreamer / MuZero:**
    - Plan in learned latent state space (compact representations of
        environment)
    - Roll out multiple steps, score with value function, execute best
        path

# ## 1.2 Why LSC Fits Fluxibri

**Current Architecture:** - Warp-Core already manages **vectorized
embeddings** (MP4-encoded with residuals) - Retrieval returns top-K
chunks as vectors → feed to LLM - Workers (micro/small/big) generate
text responses token-by-token

**LSC Enhancements:** 1. **Latent Panel (Session State):** Small fixed
memory (\~16-64 vectors) per session, populated with: - Top-K Warp
retrieval embeddings - Question embedding - Rolling low-rank summaries
of prior turns (PCA/Random Projection)

2.  **Latent Reasoner Worker:** New tier between retrieval and language
    generation:
    - Operates on latent panel vectors (no text decoding)
    - Performs clustering, re-ranking, cross-encoder scoring, convex
        mixing
    - Outputs single "latent plan" vector + short text summary
3.  **Pico/Micro Workers:** Cheap latent operations:
    - **Pico:** k-NN hops, Johnson-Lindenstrauss (JL) random
        projection, k-means clustering
    - **Micro:** Perceiver-lite attention (2-4 blocks) over latent
        panel
4.  **Energy Efficiency:** Most compute happens in low-dimensional
    latent space (256-512 dims), not high-dimensional vocabulary (\~50k
    tokens). Aligns with Honey Badger's Joule-minimization goals.

# # 2. Implementation Roadmap

# ## Phase 1: Foundation (Week 1-2, 16 hours)

**Goal:** Lay groundwork---latent panel storage, embedding gRPC,
compression infrastructure.

# ### LSC-01: Session Latent Panel Store (6 hours)

**Motivation:** Need per-session vector memory to accumulate latent
reasoning state.

**Implementation:** - File: `pkg/latent/panel_store.go` - In-memory LRU
cache keyed by `session_id` - Panel structure: \`\`\`go type LatentPanel
struct { SessionID string Vectors \[\]\[\]float32 // max 64 vectors of
256-512 dims Metadata \[\]PanelMeta // source: warp_chunk \| question \|
prior_turn \| latent_plan Updated time.Time }

type PanelStore struct { mu sync.RWMutex panels
map\[string\]\*LatentPanel maxSize int // LRU cap (e.g., 1000 sessions)
} \`\`\`

**Operations:** - `Add(sessionID string, vec []float32, meta PanelMeta)`
--- append vector - `Get(sessionID string) (*LatentPanel, error)` ---
retrieve panel - `Project(sessionID string, targetDim int)` --- apply JL
random projection to shrink panel -
`Summarize(sessionID string, k int) []float32` --- compute centroid or
PCA-reduced summary - `Export(sessionID string) ([]byte, error)` ---
serialize panel for long-term storage

**Tests:** - Concurrent access (goroutine safety) - LRU eviction under
load - Projection preserves distances (JL lemma validation)

**Exit Criteria:** - \[ \] Panel store handles 10k concurrent sessions
without OOM - \[ \] `Project` operation completes in \<1ms per panel -
\[ \] Unit tests pass (`go test ./pkg/latent`)

# ### LSC-02: Embedding gRPC Service (6 hours)

**Motivation:** Centralize embedding generation (currently scattered
across HTTP/local calls).

**Implementation:** - File: `cmd/embed_server/main.go` - Proto:
`proto/fluxibri/embedding/embedding.proto`

``` protobuf
service EmbeddingService {
  rpc Embed(EmbedRequest) returns (EmbedResponse);
  rpc BatchEmbed(BatchEmbedRequest) returns (BatchEmbedResponse);
  rpc Health(HealthRequest) returns (HealthResponse);
}

message EmbedRequest {
  string text = 1;
  string model_name = 2; // optional override
  bool normalize = 3;
}

message EmbedResponse {
  repeated float vector = 1; // float32 on wire for GPU/NPU EPs
  int32 dimension = 2;
}

message BatchEmbedRequest {
  repeated string texts = 1;
  string model_name = 2;
  bool normalize = 3;
}

message BatchEmbedResponse {
  repeated EmbedResponse embeddings = 1;
}
```

**Backend Options:** - ONNX Runtime (QNN EP for Snapdragon NPUs,
DirectML for Windows GPUs) - llama.cpp embedding mode (CPU fallback) -
HTTP fallback to phi_mini_embed_server

**Configuration:** - Env: `EMBED_SERVER_ADDR=localhost:9002`,
`EMBED_MODEL_PATH`, `EMBED_BACKEND=onnx|llama|http` - TLS:
`GRPC_CERT_FILE`, `GRPC_KEY_FILE`

**Integration:** - Retriever calls `EmbeddingService.Embed` for query
embeddings - Context builder calls `BatchEmbed` for document indexing -
Orchestrator calls for question embeddings (latent panel population)

**Tests:** - Benchmark: 100 embeds/sec on Snapdragon X Elite (QNN EP) -
Compare outputs with existing phi_mini stub (cosine similarity \>0.99) -
Health check endpoint

**Exit Criteria:** - \[ \] Embed server responds in \<50ms per request
(p95) - \[ \] Batch operations handle 32 texts in \<200ms - \[ \]
Integration tests pass (retriever + orchestrator)

# ### LSC-03: Warp-Core Quantization (IVF-PQ) (4 hours)

**Motivation:** Compress embeddings for faster approximate
nearest-neighbor (ANN) search.

**Implementation:** - File: `pkg/warpstore/quantize.go` - FAISS-style
Product Quantization (PQ): - Split 512-dim vector into M=16 subvectors
(32 dims each) - Cluster each subvector into K=256 centroids (8-bit
codebook) - Represent vector as M bytes instead of 2048 bytes
(float32) - **Compression:** 256x reduction (512 floats → 16 bytes)

**Algorithm (simplified):**

``` go
type PQIndex struct {
    M         int            // number of subvectors (e.g., 16)
    K         int            // codebook size per subvector (e.g., 256)
    Codebooks [][][]float32  // [M][K][subvec_dim]
}

func (idx *PQIndex) Train(vecs [][]float32) {
    subvecDim := len(vecs[0]) / idx.M
    for m := 0; m < idx.M; m++ {
        subvecs := extractSubvectors(vecs, m, subvecDim)
        idx.Codebooks[m] = kmeans(subvecs, idx.K) // cluster into K centroids
    }
}

func (idx *PQIndex) Encode(vec []float32) []byte {
    codes := make([]byte, idx.M)
    for m := 0; m < idx.M; m++ {
        subvec := vec[m*subvecDim : (m+1)*subvecDim]
        codes[m] = nearestCentroid(subvec, idx.Codebooks[m])
    }
    return codes
}

func (idx *PQIndex) ApproxDistance(code []byte, query []float32) float32 {
    dist := float32(0)
    for m := 0; m < idx.M; m++ {
        subvec := query[m*subvecDim : (m+1)*subvecDim]
        centroid := idx.Codebooks[m][code[m]]
        dist += euclidean(subvec, centroid)
    }
    return dist
}
```

**Validation:** - Gold set: 1000 random queries on original vectors
(ground truth top-K) - After PQ: measure **recall@10** (% of gold top-10
in PQ top-10) - Target: recall@10 \>0.95 with 256x compression

**Configuration:** - Env: `WARP_QUANTIZE=pq|none`, `WARP_PQ_M=16`,
`WARP_PQ_K=256` - Toggle: disable for small indexes (\<10k docs), enable
for large (\>100k docs)

**Tests:** - Train PQ on synthetic vectors, verify reconstruction
error - Benchmark: PQ search 10x faster than brute-force dot product -
Recall degradation \<5% on Warp dev set

**Exit Criteria:** - \[ \] PQ index trained and persisted to disk
(`warp.pq.gob`) - \[ \] Recall@10 \>0.95 on 1000-query gold set - \[ \]
ANN search 5-10x faster than brute-force

# ## Phase 2: Latent Reasoner Core (Week 3-4, 24 hours)

**Goal:** Implement the latent reasoning worker and integrate with
orchestrator.

# ### LSC-04: Worker Pico (Latent Ops) (8 hours)

**Motivation:** Cheapest tier---pure vector operations, no model
inference.

**Implementation:** - File: `cmd/worker_pico/main.go` - Operations:

1.  **Panel Building:** Populate latent panel from Warp top-K + question
    embedding

    ``` go
    func BuildPanel(ctx context.Context, req *LatentPanelRequest) (*LatentPanel, error) {
        panel := &LatentPanel{SessionID: req.SessionID}

        // Add Warp retrieval embeddings
        warpResp, _ := retrieverClient.Retrieve(ctx, &RetrieveRequest{Query: req.Question})
        for _, chunk := range warpResp.Chunks {
            panel.Vectors = append(panel.Vectors, chunk.Embedding)
            panel.Metadata = append(panel.Metadata, PanelMeta{Source: "warp_chunk"})
        }

        // Add question embedding
        embedResp, _ := embedClient.Embed(ctx, &EmbedRequest{Text: req.Question})
        panel.Vectors = append(panel.Vectors, embedResp.Vector)
        panel.Metadata = append(panel.Metadata, PanelMeta{Source: "question"})

        return panel, nil
    }
    ```

2.  **Johnson-Lindenstrauss (JL) Projection:** Reduce dimensionality
    while preserving distances

    ``` go
    func JLProject(vecs [][]float32, targetDim int) [][]float32 {
        originalDim := len(vecs[0])
        randomMatrix := generateRandomMatrix(originalDim, targetDim) // Gaussian N(0, 1/sqrt(targetDim))

        projected := make([][]float32, len(vecs))
        for i, vec := range vecs {
            projected[i] = matmul(vec, randomMatrix)
        }
        return projected
    }
    ```

3.  **k-NN Hops:** Find nearest neighbors in panel, iterate

    ``` go
    func KNNHops(panel *LatentPanel, query []float32, k int, hops int) []int {
        current := []int{0} // start from question embedding
        for h := 0; h < hops; h++ {
            neighbors := []int{}
            for _, idx := range current {
                knn := findKNN(panel.Vectors, panel.Vectors[idx], k)
                neighbors = append(neighbors, knn...)
            }
            current = deduplicate(neighbors)
        }
        return current
    }
    ```

4.  **k-means Clustering:** Group similar vectors, return centroids

    ``` go
    func Cluster(panel *LatentPanel, k int) [][]float32 {
        centroids := kmeanspp(panel.Vectors, k) // k-means++ initialization
        for iter := 0; iter < 10; iter++ {
            assignments := assign(panel.Vectors, centroids)
            centroids = recompute(panel.Vectors, assignments)
        }
        return centroids
    }
    ```

**RPC Interface:**

``` protobuf
service WorkerPico {
  rpc BuildPanel(LatentPanelRequest) returns (LatentPanel);
  rpc JLProject(ProjectRequest) returns (ProjectResponse);
  rpc KNNHops(KNNRequest) returns (KNNResponse);
  rpc Cluster(ClusterRequest) returns (ClusterResponse);
}
```

**Tests:** - JL projection preserves pairwise distances (error \<10%) -
k-NN hops converge to ground truth clusters - Clustering quality:
Silhouette score \>0.5

**Exit Criteria:** - \[ \] Pico operations complete in \<10ms per
panel - \[ \] JL projection validated on synthetic data - \[ \]
Clustering produces meaningful groups

# ### LSC-05: Perceiver-Lite Latent Core (10 hours)

**Motivation:** Small attention module that refines latent panel into a
compact plan.

**Implementation:** - File: `pkg/latent/perceiver.go` - Architecture
(2-4 attention blocks):

``` python
# Pseudocode (Go + GGML/ONNX ops)
class PerceiverLite:
    def __init__(self, latent_dim=256, num_blocks=2):
        self.latent_array = nn.Parameter(torch.randn(32, latent_dim))  # fixed 32 latents
        self.cross_attention = [CrossAttention(latent_dim) for _ in range(num_blocks)]
        self.self_attention = [SelfAttention(latent_dim) for _ in range(num_blocks)]

    def forward(self, panel_vectors):
# Cross-attend: latent array queries panel vectors
        latents = self.latent_array
        for cross_attn, self_attn in zip(self.cross_attention, self.self_attention):
            latents = cross_attn(latents, panel_vectors) + latents  # residual
            latents = self_attn(latents) + latents

# Return mean latent as "plan"
        return latents.mean(dim=0)
```

**Go Implementation:** - Use GGML C bindings for matrix ops (attention
is `Q @ K^T / sqrt(d_k) @ V`) - Or ONNX Runtime if pre-trained weights
available - Model size: \~2-5M parameters (tiny compared to 7B LLM)

**Training:** - Dataset: Existing CoT data (e.g., GSM8k synthetic from
Deng et al.) - Objective: Language modeling loss on tokens *after*
latent plan - Curriculum: Gradually replace CoT steps with Perceiver
latents (multi-stage like CoConut)

**Pre-trained Option:** - Fine-tune small BERT encoder on CoT data as
Perceiver surrogate - Freeze weights, use as latent refiner without
retraining

**Tests:** - Latent plan improves perplexity on next-token prediction
(vs. no plan) - Attention weights focus on relevant panel vectors
(visualize)

**Exit Criteria:** - \[ \] Perceiver-lite forward pass \<50ms on CPU -
\[ \] Integration with panel store (session-aware) - \[ \] Latent plan
embeddings have meaningful structure (cosine similarity with relevant
chunks \>0.7)

# ### LSC-06: Latent Reasoner gRPC Service (6 hours)

**Motivation:** Orchestrator needs single endpoint for latent reasoning.

**Implementation:** - File: `cmd/latent_reasoner/main.go` - Proto:
`proto/fluxibri/latent/latent.proto`

``` protobuf
service LatentReasoner {
  rpc Plan(LatentPlanRequest) returns (LatentPlanResponse);
  rpc Health(HealthRequest) returns (HealthResponse);
}

message LatentPlanRequest {
  string session_id = 1;
  string question = 2;
  repeated float32 top_k_embeddings = 3; // Warp retrieval results
  int32 num_latent_steps = 4; // e.g., 3-6 steps
}

message LatentPlanResponse {
  repeated float32 latent_plan = 1; // final compact latent vector
  string short_answer_draft = 2; // optional decode of latent plan
  float confidence = 3; // implicit value function score
  int32 latent_steps_used = 4;
}
```

**Workflow:** 1. Build latent panel (call `WorkerPico.BuildPanel`) 2.
Iterate latent steps: - Apply JL projection if panel \>64 vectors - Run
Perceiver-lite cross-attention - Score intermediate latents (implicit
value function) 3. Decode final latent with small LLM (micro worker) →
short answer draft 4. Return latent plan + draft to orchestrator

**Configuration:** - Env: `LATENT_REASONER_ENABLED=1`,
`LATENT_REASONER_ADDR=localhost:9105` - Model:
`LATENT_PERCEIVER_PATH=/models/perceiver_lite.onnx`

**Tests:** - End-to-end: question → latent plan → decoded answer -
Latency: \<200ms per plan on CPU - Health checks integration

**Exit Criteria:** - \[ \] Latent Reasoner service starts and accepts
gRPC requests - \[ \] Orchestrator can call `Plan` and receive latent
plan - \[ \] Short answer draft is coherent (manual inspection)

# ## Phase 3: Orchestrator Integration (Week 5-6, 16 hours)

**Goal:** Wire latent reasoning into orchestrator's request flow.

# ### LSC-07: Orchestrator Routing Policy (8 hours)

**Motivation:** Decide when to use latent reasoning vs. classic CoT.

**Implementation:** - File: `pkg/orchestrator/latent_policy.go`

``` go
type LatentPolicy struct {
    enabled       bool
    thresholds    Thresholds
    reasoner      pb.LatentReasonerClient
    embedClient   pb.EmbeddingServiceClient
    retrieverClient pb.RetrieverClient
}

type Thresholds struct {
    PlanningComplexity float32 // trigger latent if >0.7 (heuristic: question has "if", "when", "plan")
    WarpTopKConfidence float32 // trigger if top chunk confidence <0.8
    TokenBudget        int     // fallback to latent if CoT would exceed 500 tokens
}

func (p *LatentPolicy) ShouldUseLatent(req *AskRequest) bool {
    if !p.enabled {
        return false
    }

    // Heuristic checks
    if containsPlanning Keywords(req.Question) {
        return true
    }

    // Check Warp confidence
    warpResp, _ := p.retrieverClient.Retrieve(ctx, &RetrieveRequest{Query: req.Question})
    if len(warpResp.Chunks) > 0 && warpResp.Chunks[0].Score < p.thresholds.WarpTopKConfidence {
        return true // weak retrieval → need latent reasoning
    }

    return false
}

func (p *LatentPolicy) ExecuteLatentFlow(ctx context.Context, req *AskRequest) (*AskResponse, error) {
    // 1. Retrieve context
    warpResp, _ := p.retrieverClient.Retrieve(ctx, &RetrieveRequest{Query: req.Question})

    // 2. Generate latent plan
    planResp, _ := p.reasoner.Plan(ctx, &LatentPlanRequest{
        SessionId:         req.SessionId,
        Question:          req.Question,
        TopKEmbeddings:    flattenEmbeddings(warpResp.Chunks),
        NumLatentSteps:    3, // configurable
    })

    // 3. Decode with micro worker (short answer)
    workerResp, _ := p.microWorker.Generate(ctx, &GenerateRequest{
        Prompt:        buildPromptFromLatent(planResp.LatentPlan, req.Question),
        MaxTokens:     100, // concise
        SessionId:     req.SessionId,
    })

    // 4. Optional: Polish with small worker if confidence low
    if planResp.Confidence < 0.7 {
        finalResp, _ := p.smallWorker.Generate(ctx, &GenerateRequest{
            Prompt:    buildRefinePrompt(workerResp.Text, req.Question),
            MaxTokens: 200,
        })
        return &AskResponse{Text: finalResp.Text, Reasoning: "latent+refine"}, nil
    }

    return &AskResponse{Text: workerResp.Text, Reasoning: "latent"}, nil
}
```

**Policy Flags:**

``` go
const (
    ReasonModeClassic = "classic"  // traditional CoT
    ReasonModeLatent  = "latent"   // Coconut-style
    ReasonModeHybrid  = "hybrid"   // policy decides
)
```

**Configuration:** - Env: `REASON_MODE=hybrid`,
`LATENT_COMPLEXITY_THRESHOLD=0.7`, `LATENT_CONFIDENCE_THRESHOLD=0.8`

**Tests:** - Unit tests for `ShouldUseLatent` heuristics - Integration
test: multi-hop question triggers latent flow - Compare outputs: latent
vs. classic on same question set

**Exit Criteria:** - \[ \] Policy correctly routes 80% of
planning-intensive questions to latent - \[ \] Latent flow end-to-end
functional (question → latent plan → answer) - \[ \] Orchestrator
metrics: `latent_requests_total`, `latent_plan_duration_seconds`

# ### LSC-08: Session Panel Lifecycle (4 hours)

**Motivation:** Manage panel persistence across multi-turn
conversations.

**Implementation:** - File: `pkg/orchestrator/session_manager.go`

``` go
func (sm *SessionManager) UpdatePanelAfterTurn(sessionID string, question string, answer string) {
    panel, _ := sm.panelStore.Get(sessionID)

    // Add question embedding to panel
    questionEmbed, _ := sm.embedClient.Embed(ctx, &EmbedRequest{Text: question})
    panel.Vectors = append(panel.Vectors, questionEmbed.Vector)
    panel.Metadata = append(panel.Metadata, PanelMeta{Source: "question", Turn: sm.getTurnNumber(sessionID)})

    // Add answer embedding (compressed via PCA or JL)
    answerEmbed, _ := sm.embedClient.Embed(ctx, &EmbedRequest{Text: answer})
    compressed := sm.projectToLowRank(answerEmbed.Vector, 128) // shrink 512 → 128
    panel.Vectors = append(panel.Vectors, compressed)
    panel.Metadata = append(panel.Metadata, PanelMeta{Source: "answer", Turn: sm.getTurnNumber(sessionID)})

    // Prune if panel exceeds 64 vectors
    if len(panel.Vectors) > 64 {
        panel = sm.prunePanel(panel, 64) // keep most recent + highest-scoring chunks
    }

    sm.panelStore.Update(sessionID, panel)
}
```

**Pruning Strategy:** - Keep last 10 turns (Q+A pairs) - Keep top 10
Warp chunks by score - Drop intermediate latent plans (reconstructible)

**Tests:** - Multi-turn conversation: panel grows correctly - Pruning
maintains relevant context - Panel persistence across orchestrator
restarts (serialize to Redis)

**Exit Criteria:** - \[ \] Panel persists across 10+ turns without OOM -
\[ \] Pruning keeps panel \<64 vectors - \[ \] Session reload from Redis
works

# ### LSC-09: Metrics & Observability (4 hours)

**Motivation:** Track latent reasoning performance vs. classic CoT.

**Implementation:** - Prometheus metrics:

``` go
var (
    latentRequestsTotal = prometheus.NewCounterVec(
        prometheus.CounterOpts{Name: "latent_requests_total"},
        []string{"reason_mode"}, // classic|latent|hybrid
    )

    latentPlanDuration = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "latent_plan_duration_seconds",
            Buckets: []float64{0.05, 0.1, 0.2, 0.5, 1.0, 2.0},
        },
    )

    latentStepsUsed = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "latent_steps_used",
            Buckets: []float64{1, 2, 3, 4, 5, 6, 8, 10},
        },
    )

    tokensGeneratedTotal = prometheus.NewCounterVec(
        prometheus.CounterOpts{Name: "tokens_generated_total"},
        []string{"reason_mode", "worker_tier"},
    )

    latentConfidenceScore = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "latent_confidence_score",
            Buckets: prometheus.LinearBuckets(0, 0.1, 11), // 0.0 to 1.0
        },
    )
)
```

-   Grafana dashboard:
    - Panel 1: Requests by reason_mode (pie chart)
    - Panel 2: Latent plan duration (histogram)
    - Panel 3: Tokens generated: latent vs. classic (line graph)
    - Panel 4: Confidence score distribution (histogram)

**Tests:** - Metrics exposed on `/metrics` endpoint - Grafana dashboard
imports cleanly

**Exit Criteria:** - \[ \] Metrics visible in Prometheus - \[ \] Grafana
dashboard shows latent vs. classic comparison - \[ \] Alerts configured
for latent plan failures

# ## Phase 4: Benchmarking & Optimization (Week 7-8, 20 hours)

**Goal:** Validate LSC improves efficiency and quality; optimize hot
paths.

# ### LSC-10: Benchmark Suite (8 hours)

**Motivation:** Quantify latent reasoning benefits vs. classic CoT.

**Implementation:** - File: `tests/benchmark/latent_reasoning_test.go`

**Datasets:** 1. **Math Reasoning:** GSM8k (grade school math) - 500
questions, expected CoT length \~4-6 steps - Metric: Exact-match
accuracy, tokens generated

2.  **Multi-hop QA:** HotpotQA subset
    - 200 questions requiring 2-3 retrieval hops
    - Metric: F1 score on answer span, retrieval hops count
3.  **Planning-Intensive:** ProsQA-style synthetic tasks
    - 100 DAG navigation problems (custom generated)
    - Metric: Correct path %, hallucination rate

**Benchmark Runs:**

``` go
func BenchmarkLatentVsClassic(b *testing.B) {
    modes := []string{"classic", "latent"}
    datasets := []string{"gsm8k", "hotpotqa", "prosqa"}

    for _, mode := range modes {
        for _, dataset := range datasets {
            b.Run(fmt.Sprintf("%s_%s", mode, dataset), func(b *testing.B) {
                orchestrator.SetReasonMode(mode)

                results := []BenchmarkResult{}
                for _, question := range loadDataset(dataset) {
                    start := time.Now()
                    resp, _ := orchestrator.Ask(ctx, &AskRequest{Question: question.Text})
                    latency := time.Since(start)

                    results = append(results, BenchmarkResult{
                        Accuracy:     evaluateAccuracy(resp.Text, question.Answer),
                        Latency:      latency,
                        TokensGen:    resp.TokensGenerated,
                        JoulesUsed:   measureEnergy(), // RAPL on x86, estimate on ARM
                    })
                }

                reportMetrics(b, results)
            })
        }
    }
}
```

**Metrics Collected:** - **Accuracy:** Exact-match (GSM8k), F1
(HotpotQA), path correctness (ProsQA) - **Latency:** p50, p90, p99 per
query - **Tokens Generated:** Mean, median, max - **Energy:**
Joules/answer (via RAPL on Linux x86, sensor sampling on ARM) -
**Recall@10:** Warp retrieval after PQ quantization

**Success Criteria (from PRD):** - Latent mode achieves **≥25% fewer
tokens** vs. classic with same/better accuracy - Latency p50 \<5s (7B
CPU), p95 \<10s - Joules/answer **≥20% lower** on CPU-only workloads -
Recall@10 after PQ **\>0.95**

**Tests:** - Automated benchmark runs in CI (`make bench-latent`) -
Results stored in `benchmarks/results/latent_vs_classic_<date>.json` -
Regression detection: alert if latent mode drops \>5% in accuracy

**Exit Criteria:** - \[ \] All datasets benchmarked (classic + latent
modes) - \[ \] Results show ≥25% token reduction with maintained
accuracy - \[ \] Energy measurements validated (compare to `perf stat`
on Linux)

# ### LSC-11: Optimization Pass (8 hours)

**Motivation:** Improve latency and memory footprint of latent
operations.

**Targets:**

1.  **JL Projection Caching:**
    - Problem: Random matrix regenerated per request
    - Solution: Pre-compute and cache random matrices for common
        dimension pairs (512→256, 512→128)
    - Expected: 30% faster projection
2.  **Perceiver-lite Quantization:**
    - Problem: Float32 weights (2-5M params)
    - Solution: Quantize to int8 (4x smaller, faster SIMD)
    - Expected: 2x faster inference, 4x less memory
3.  **Panel Store Memory:**
    - Problem: 1000 sessions × 64 vectors × 512 dims × 4 bytes = 131
        MB
    - Solution: Serialize inactive panels to Redis (LRU eviction)
    - Expected: \<50 MB active memory
4.  **Batch Embedding Calls:**
    - Problem: Sequential Embed() calls for each Warp chunk
    - Solution: Use BatchEmbed() (parallelizes on ONNX Runtime)
    - Expected: 3x faster panel building

**Profiling:** - Run
`go test -cpuprofile=cpu.prof -memprofile=mem.prof ./pkg/latent` -
Visualize: `go tool pprof -http=:8080 cpu.prof` - Identify hot
functions: `JLProject`, `Perceiver.Forward`, `PanelStore.Add`

**Tests:** - Regression tests: ensure optimizations don't break
correctness - Benchmark: re-run LSC-10 after each optimization - Memory
profiling: confirm \<50 MB resident for 1000 sessions

**Exit Criteria:** - \[ \] Latency p50 improved by ≥20% vs. baseline -
\[ \] Memory footprint \<50 MB for 1000 active sessions - \[ \] No
accuracy regressions

# ### LSC-12: Energy Profiling (4 hours)

**Motivation:** Validate Joule savings on Snapdragon X Elite (ARM64).

**Implementation:** - Platform-specific energy measurement:

**Linux x86 (RAPL):**

``` go
func measureEnergyRAPL() float64 {
    before := readRAPL("/sys/class/powercap/intel-rapl:0/energy_uj")
    // run workload
    after := readRAPL("/sys/class/powercap/intel-rapl:0/energy_uj")
    return float64(after - before) / 1e6 // convert µJ to Joules
}
```

**Windows ARM64 (Snapdragon X Elite):** - ONNX Runtime telemetry (QNN
EP):
`go   session.Run(..., RunOptions{Telemetry: true})   qnnTime := session.GetProfilingInfo("QNN_EP_TIME_MS")   gpuTime := session.GetProfilingInfo("DIRECTML_TIME_MS")   // Estimate energy: time × TDP (e.g., 15W for Snapdragon X Elite)   energy := (qnnTime + gpuTime) * 15.0 / 1000.0 // Joules`

-   OS power sampling (PowerShell):

    ``` powershell
    Get-Counter '\Processor(*)\% Processor Time'
# Approximate: CPU time × estimated power draw
    ```

**Benchmark Setup:** - Run 100 queries (mix of GSM8k, HotpotQA,
ProsQA) - Measure per-query energy: classic CoT vs. latent - Average and
report: Joules/answer

**Expected Results:** - Classic CoT: \~50 Joules/answer (7B model,
CPU) - Latent mode: \~35 Joules/answer (**30% savings**) - NPU
acceleration (QNN EP): \~20 Joules/answer (**60% savings**)

**Tests:** - Energy measurements consistent across 10 runs (stdev
\<5%) - Compare with external power meter (if available)

**Exit Criteria:** - \[ \] Energy profiling script functional on Lenovo
T14s (Snapdragon X Elite) - \[ \] Results show ≥20% Joule savings
(latent vs. classic) - \[ \] Report published to
`docs/3_reference/benchmarks/latent_energy_report.md`

# # 3. Technical Specifications

# ## 3.1 Latent Panel Structure

``` go
// pkg/latent/panel.go
type LatentPanel struct {
    SessionID   string        `json:"session_id"`
    Vectors     [][]float32   `json:"vectors"`      // max 64 × [256-512 dims]
    Metadata    []PanelMeta   `json:"metadata"`
    Created     time.Time     `json:"created"`
    Updated     time.Time     `json:"updated"`
    Version     int           `json:"version"`      // increment on update
}

type PanelMeta struct {
    Source      string        `json:"source"`       // warp_chunk | question | answer | latent_plan
    Score       float32       `json:"score"`        // Warp chunk score or confidence
    Turn        int           `json:"turn"`         // conversation turn number (0=initial)
    ChunkID     string        `json:"chunk_id"`     // reference to original Warp chunk
    Timestamp   time.Time     `json:"timestamp"`
}
```

**Storage:** - Primary: In-memory LRU cache (1000 sessions) - Backup:
Redis `session:<session_id>:panel` (serialized MessagePack) - TTL: 24
hours inactive → evict from Redis

# ## 3.2 Perceiver-Lite Architecture

**Model:** - Input: Panel vectors (variable length, up to 64 × 512
dims) - Latent array: Fixed 32 × 256 dims (learnable) - Cross-attention:
Latent array queries panel vectors - Self-attention: Latent array
refines itself - Output: Mean pooling of latent array → 256-dim plan
vector

**Layers:**

    Input Panel [batch, seq_len, 512]
      ↓
    CrossAttention(Q=LatentArray[32,256], K=V=Panel) + Residual
      ↓
    SelfAttention(LatentArray[32,256]) + Residual
      ↓ (repeat 1-2 more blocks)
    CrossAttention + Residual
      ↓
    SelfAttention + Residual
      ↓
    MeanPool → [256]

**Parameters:** - 2 blocks: \~2M params - 4 blocks: \~4M params -
Training: AdamW, LR=1e-4, batch_size=32, 10 epochs

**Inference:** - ONNX Runtime (CPU/QNN/DirectML backends) - Latency:
\<50ms per forward pass (CPU)

# ## 3.3 gRPC Interfaces

**Latent Reasoner:**

``` protobuf
// proto/fluxibri/latent/latent.proto
syntax = "proto3";
package fluxibri.latent;

service LatentReasoner {
  rpc Plan(LatentPlanRequest) returns (LatentPlanResponse);
  rpc PlanStream(stream LatentPlanRequest) returns (stream LatentPlanResponse);
  rpc Health(HealthRequest) returns (HealthResponse);
}

message LatentPlanRequest {
  string session_id = 1;
  string question = 2;
  repeated float top_k_embeddings = 3 [packed=true]; // flat array: [chunk1_vec, chunk2_vec, ...]
  int32 embedding_dim = 4; // e.g., 512
  int32 num_latent_steps = 5; // how many Perceiver iterations (default 3)
  bool return_draft = 6; // decode latent plan to short text?
}

message LatentPlanResponse {
  repeated float latent_plan = 1 [packed=true]; // 256-dim vector
  string short_answer_draft = 2; // optional
  float confidence = 3; // implicit value function score (0-1)
  int32 latent_steps_used = 4;
  int64 duration_ms = 5;
}
```

**Worker Pico:**

``` protobuf
// proto/fluxibri/latent/pico.proto
service WorkerPico {
  rpc BuildPanel(PanelRequest) returns (Panel);
  rpc JLProject(ProjectRequest) returns (ProjectResponse);
  rpc KNNHops(KNNRequest) returns (KNNResponse);
  rpc Cluster(ClusterRequest) returns (ClusterResponse);
}

message PanelRequest {
  string session_id = 1;
  string question = 2;
  repeated float top_k_embeddings = 3 [packed=true];
  int32 embedding_dim = 4;
}

message Panel {
  repeated float vectors = 1 [packed=true]; // flat [vec1, vec2, ...]
  int32 num_vectors = 2;
  int32 vector_dim = 3;
  repeated PanelMeta metadata = 4;
}
```

# ## 3.4 Configuration

**Environment Variables:**

``` properties
# Latent Space Computing
LATENT_REASONER_ENABLED=1
LATENT_REASONER_ADDR=localhost:9105
LATENT_PERCEIVER_PATH=/models/perceiver_lite.onnx
LATENT_NUM_STEPS=3
LATENT_CONFIDENCE_THRESHOLD=0.7

# Reasoning Policy
REASON_MODE=hybrid  # classic|latent|hybrid
LATENT_COMPLEXITY_THRESHOLD=0.7
LATENT_WARP_CONFIDENCE_THRESHOLD=0.8
LATENT_TOKEN_BUDGET=500

# Panel Store
PANEL_STORE_MAX_SIZE=1000
PANEL_VECTOR_LIMIT=64
PANEL_TTL_HOURS=24

# Warp Quantization
WARP_QUANTIZE=pq
WARP_PQ_M=16
WARP_PQ_K=256
WARP_PQ_RECALL_TARGET=0.95

# Worker Pico
WORKER_PICO_ENABLED=1
WORKER_PICO_ADDR=localhost:9106

# Embedding Service
EMBED_SERVER_ADDR=localhost:9002
EMBED_MODEL_PATH=/models/all-MiniLM-L6-v2.onnx
EMBED_BACKEND=onnx  # onnx|llama|http
```

# # 4. Testing Strategy

# ## 4.1 Unit Tests

**Coverage Targets:** - `pkg/latent/panel_store.go`: \>80% -
`pkg/latent/perceiver.go`: \>70% - `pkg/latent/jl_projection.go`:
\>90% - `pkg/orchestrator/latent_policy.go`: \>75%

**Key Test Cases:** - Concurrent panel access (race detector) - JL
projection distance preservation - Perceiver forward pass (compare to
ONNX output) - PQ quantization recall validation - Session lifecycle
(create → update → prune → evict)

# ## 4.2 Integration Tests

**Scenarios:** 1. **End-to-End Latent Flow:** - User asks multi-hop
question - Orchestrator routes to Latent Reasoner - Latent Reasoner
calls Pico (panel build) + Perceiver - Micro worker decodes latent
plan - Response returned with reasoning="latent"

2.  **Hybrid Mode Switching:**
    - Simple question → classic CoT
    - Complex question → latent reasoning
    - Policy correctly decides
3.  **Session Persistence:**
    - Multi-turn conversation
    - Panel grows and prunes correctly
    - Redis backup/restore works

# ## 4.3 Performance Tests

**Benchmarks:** - Latency: p50/p90/p99 per reason_mode - Throughput:
requests/sec (10 concurrent users) - Memory: resident set size under
load - Energy: Joules/answer (x86 + ARM64)

**Load Test:** - Tool: `vegeta` or `wrk` - Target: 100 requests/min for
10 minutes - Metrics: latency distribution, error rate, panel store size

# ## 4.4 Accuracy Tests

**Datasets:** - GSM8k: 500 questions, exact-match accuracy - HotpotQA:
200 questions, F1 score - ProsQA: 100 custom DAG problems, path
correctness

**Comparison:** - Baseline: Classic CoT (orchestrator without latent) -
Latent: Full LSC pipeline - Hybrid: Policy-driven mix

**Success:** Latent accuracy ≥ baseline, with ≥25% fewer tokens

# # 5. Risks & Mitigations

# ## Risk 1: Latent Drift / Instability

**Description:** Latent embeddings may degrade over time (semantic
drift).

**Impact:** HIGH --- Retrieval recall drops, answers become incoherent.

**Mitigation:** - Maintain **gold evaluation set** (1000 queries with
known-good retrievals) - Monitor **recall@10** weekly (alert if
\<0.93) - Retrain Perceiver-lite quarterly on fresh CoT data - Fallback:
If latent confidence \<0.5, switch to classic CoT

**Residual Risk:** MEDIUM --- Requires ongoing monitoring.

# ## Risk 2: Over-Compression (PQ/JL)

**Description:** Aggressive quantization destroys semantic structure.

**Impact:** MEDIUM --- Warp retrieval returns irrelevant chunks.

**Mitigation:** - Conservative PQ settings (M=16, K=256 → 256x
compression) - Validate on gold set before deploying - A/B test: 10%
traffic uses quantized index, monitor quality - Keep raw vectors for top
1000 chunks (hottest queries)

**Residual Risk:** LOW --- Conservative defaults safe.

# ## Risk 3: Perceiver-lite Failure Modes

**Description:** Latent plan encodes garbage, micro worker generates
nonsense.

**Impact:** MEDIUM --- User receives incorrect answer.

**Mitigation:** - **Confidence gating:** If latent plan confidence
\<0.7, fall back to classic CoT - **Diversity check:** If latent plan
cosine similarity to question \<0.3, reject (likely hallucination) -
**Human-in-loop:** Flag low-confidence answers for manual review - **A/B
testing:** Roll out latent mode to 10% traffic first, monitor user
feedback

**Residual Risk:** MEDIUM --- Requires real-world validation.

# ## Risk 4: Hardware Variability

**Description:** QNN/DirectML EPs unavailable on some ARM64 systems.

**Impact:** LOW --- Performance degrades, but functionality preserved.

**Mitigation:** - **Capability probes:** Detect QNN/DirectML at startup,
log availability - **Graceful fallback:** ONNX Runtime CPU EP always
available - **Documentation:** List supported hardware (Snapdragon X
Elite, Apple M-series, NVIDIA/AMD GPUs) - **Testing:** CI covers
CPU-only, QNN (ARM64), DirectML (Windows), CUDA (x86)

**Residual Risk:** LOW --- Fallbacks robust.

# ## Risk 5: Training Data Leakage

**Description:** Perceiver-lite trained on GSM8k → overfits, doesn't
generalize.

**Impact:** MEDIUM --- Latent mode only works on math problems.

**Mitigation:** - **Diverse training:** Mix GSM8k, HotpotQA, synthetic
ProsQA, internal Fluxibri queries - **Domain adaptation:** Fine-tune on
user's private documents (optional) - **Zero-shot validation:** Test on
held-out datasets (e.g., MMLU, TruthfulQA) - **Curriculum learning:**
Start with broad pretraining, then specialize

**Residual Risk:** MEDIUM --- Generalization unproven until deployed.

# # 6. Success Metrics (Quantitative)

# ## 6.1 Efficiency Gains

  ------------------------------------------------------------------------------------
  Metric              Baseline (Classic CoT)    Target (Latent Mode)    Measurement
  ------------------- ------------------------- ----------------------- --------------
  **Tokens/Answer**   120 (median)              ≤90 (25% reduction)     Count tokens
                                                                        in response

  **Latency p50**     4.5s                      ≤5.0s                   End-to-end
                                                                        orchestrator
                                                                        timing

  **Latency p95**     9.2s                      ≤10.0s                  95th
                                                                        percentile

  **Joules/Answer     48J                       ≤38J (20% reduction)    RAPL
  (CPU)**                                                               measurement

  **Joules/Answer     30J                       ≤18J (40% reduction)    QNN EP
  (NPU)**                                                               telemetry

  **Memory            200 MB                    ≤150 MB                 Resident set
  Footprint**                                                           size

  **Warp Recall@10    1.00 (raw)                ≥0.95                   Compare to
  (Post-PQ)**                                                           gold set
  ------------------------------------------------------------------------------------

# ## 6.2 Quality Metrics

  Dataset             Metric              Baseline   Target    Actual (Post-LSC)
  ------------------- ------------------- ---------- --------- -------------------
  **GSM8k**           Exact-match         42%        ≥42%      \_\_\_%
  **HotpotQA**        F1 Score            68%        ≥68%      \_\_\_%
  **ProsQA**          Path Correct        78%        ≥90%      \_\_\_%
  **Internal Docs**   User Satisfaction   7.2/10     ≥7.5/10   \_\_\_/10

# ## 6.3 Operational Metrics

  Metric                         Target         Measurement
  ------------------------------ -------------- ----------------------------
  **Latent Reasoner Uptime**     \>99.9%        Prometheus `up` metric
  **Panel Store Hit Rate**       \>85%          Cache hits / total queries
  **Latent Plan Latency p95**    \<200ms        Histogram
  **Worker Pico Throughput**     \>50 ops/sec   Requests/sec counter
  **Perceiver Inference Time**   \<50ms         Per-request timing

# # 7. Documentation Deliverables

# ## 7.1 User-Facing Docs

1.  **README Update:** Add "Latent Space Reasoning" section with
    quickstart
2.  **TUI Guide:** Document `REASON_MODE` setting in config editor
3.  **FAQ:** "Why are responses faster but still accurate?"
4.  **Troubleshooting:** "Latent confidence too low" errors

# ## 7.2 Technical Docs

1.  **Architecture Guide:**
    `docs/4_explanation/concepts/Latent_Space_Computing.md`
2.  **API Reference:** Proto definitions + examples
3.  **Benchmarking Guide:**
    `docs/3_reference/benchmarks/Latent_Reasoning_Benchmarks.md`
4.  **Energy Report:**
    `docs/3_reference/benchmarks/Latent_Energy_Snapdragon_X.md`

# ## 7.3 Developer Docs

1.  **CONTRIBUTING.md:** Add LSC testing requirements
2.  **Code Comments:** Inline godoc for all `pkg/latent` functions
3.  **Integration Examples:** `examples/latent_reasoning_client.go`
4.  **Training Guide:** How to retrain Perceiver-lite (optional)

# # 8. Future Enhancements (Post-MLP)

# ## 8.1 Advanced Latent Dynamics (Phase LSC-II)

**Motivation:** Enable multi-step planning with roll-outs (like MuZero).

**Approach:** - Add **dynamics module** to Perceiver: predict next
latent state given action - Value function: score latent states for
"goodness" - Planning: Roll out 3-5 steps, pick highest-value path -
Training: Reinforcement learning on task success (reward = correct
answer)

**Expected:** Further improve ProsQA accuracy (98%+), reduce
hallucinations.

# ## 8.2 Continuous Thought Streaming

**Motivation:** Real-time feedback during latent reasoning (user sees
"thinking...").

**Approach:** - Stream partial latent plans via gRPC `PlanStream` -
Decode intermediate states → "Considering option A... Evaluating B..." -
UI: Progress bar + reasoning summary

**Expected:** Better UX, transparency into latent process.

# ## 8.3 Multimodal Latent Space

**Motivation:** Extend LSC to images, audio, video (beyond text).

**Approach:** - Vision encoder (e.g., CLIP) generates image embeddings -
Audio encoder (e.g., Whisper latents) for voice - Unified latent panel:
mix text, image, audio vectors - Perceiver-lite cross-attention works
same way (modality-agnostic)

**Expected:** Enable multimodal RAG (e.g., "Find slides about X with
graph Y").

# ## 8.4 Federated Latent Learning

**Motivation:** Learn from user interactions without centralizing data.

**Approach:** - Each Fluxibri instance trains local Perceiver-lite on
user queries - Periodically upload **gradients** (not data) to central
aggregator - Federated averaging: merge gradients, redistribute updated
model - Privacy-preserving: differential privacy noise added to
gradients

**Expected:** Continuous improvement while respecting privacy (GDPR/CCPA
compliant).

# # 9. Rollout Plan

# ## 9.1 Phase 0: Internal Alpha (Week 1-2)

**Audience:** Fluxibri core team (5 engineers)

**Scope:** LSC-01 to LSC-06 implemented, basic latent flow functional

**Goals:** - Validate technical feasibility - Identify integration pain
points - Initial benchmarking (GSM8k only)

**Exit Criteria:** - \[ \] Latent Reasoner service stable (no crashes
for 24 hours) - \[ \] At least 1 successful end-to-end query with latent
reasoning - \[ \] Core team feedback collected

# ## 9.2 Phase 1: Private Beta (Week 3-4)

**Audience:** 20 early adopters (from r/LocalLLaMA, r/selfhosted)

**Scope:** LSC-01 to LSC-09 implemented, orchestrator integration
complete

**Goals:** - Real-world testing on diverse hardware (Raspberry Pi, AMD
GPU, Snapdragon) - Gather accuracy feedback (user satisfaction
surveys) - Monitor metrics: latency, tokens, energy

**Exit Criteria:** - \[ \] Beta runs stable for 7 days (\>95% uptime) -
\[ \] User satisfaction ≥7/10 (survey) - \[ \] No critical bugs reported

# ## 9.3 Phase 2: Public Release (Week 5-6)

**Audience:** All Fluxibri v1.1 users

**Scope:** Full LSC stack (LSC-01 to LSC-12), optimizations applied

**Announcements:** - Blog post: "Introducing Latent Space
Reasoning---Think Fast, Think Quiet" - HackerNews "Show HN" post -
Reddit: r/LocalLLaMA, r/MachineLearning

**Goals:** - Drive adoption (target: 500 users enable latent mode in
first month) - Collect telemetry (opt-in, privacy-preserving) - Iterate
based on feedback

**Exit Criteria:** - \[ \] ≥100 users enable
`LATENT_REASONER_ENABLED=1` - \[ \] Telemetry shows ≥20% token reduction
on average - \[ \] Zero P0 bugs in production

# ## 9.4 Phase 3: Continuous Improvement (Ongoing)

**Activities:** - Monthly Perceiver-lite retraining on fresh data -
Quarterly benchmarking (compare to new baselines like GPT-4.5) - User
feedback loop: Feature requests → roadmap - Research collaboration:
Publish paper on Fluxibri's LSC approach

# # 10. Appendix

# ## 10.1 Glossary

-   **Latent Space:** Continuous vector representation (hidden states),
    not discrete tokens
-   **Perceiver-lite:** Small attention-based model that refines latent
    panel
-   **Latent Panel:** Fixed-size vector memory per session (analogous to
    KV cache)
-   **Johnson-Lindenstrauss (JL):** Random projection that preserves
    distances with high probability
-   **Product Quantization (PQ):** Compression technique splitting
    vectors into subvectors, each quantized separately
-   **CoConut (Chain of Continuous Thought):** Meta FAIR's method for
    latent reasoning with `<BOT>`{=html}/`<EOT>`{=html} tokens
-   **BFS (Breadth-First Search):** Reasoning pattern where model
    explores multiple paths simultaneously

# ## 10.2 References

1.  Hao et al. (2024). "Training Large Language Models to Reason in a
    Continuous Latent Space." arXiv:2412.06769.
2.  Liu et al. (2024). "Deliberation in Latent Space via Differentiable
    Cache Augmentation." arXiv:2412.17747.
3.  Jaegle et al. (2021). "Perceiver IO: A General Architecture for
    Structured Inputs & Outputs." ICML.
4.  Ha & Schmidhuber (2018). "World Models." NeurIPS.
5.  Hafner et al. (2020). "Dream to Control: Learning Behaviors by
    Latent Imagination." ICLR.
6.  Schrittwieser et al. (2020). "Mastering Atari, Go, Chess and Shogi
    by Planning with a Learned Model." Nature.
7.  Johnson & Lindenstrauss (1984). "Extensions of Lipschitz mappings
    into a Hilbert space." Contemporary Mathematics.

# ## 10.3 Contact

**Questions?** File issue with label `latent-space-computing` or mention
`@mfahsold` in PR comments.

**Research Collaboration:** Email <research@fluxibri.ai>
(fictional---replace with actual contact).

------------------------------------------------------------------------

**Status:** 📋 Planning Complete --- Ready for Phase 1 implementation

**Next Steps:** 1. Review plan with team (allocate 2-hour design review
meeting) 2. Set up LSC project board in GitHub (track LSC-01 to LSC-12)
3. Provision test hardware: Lenovo T14s (Snapdragon X Elite), Pi 5, RTX
4090 workstation 4. Begin LSC-01: Session Latent Panel Store

**Timeline:** 8-12 weeks to full LSC integration (v1.1 release
candidate)

*The hummingbird has learned to think in silence---faster, smarter, more
efficient.*
