# Latent Panel Architecture

# # Quick Start

**What it does:** Stores conversation context as vectors instead of
text, enabling 50-80% faster reasoning.

**For users:** Just works - no configuration needed. **For developers:**
Enable with `LATENT_REASONER_MODE=latent` in `.env`. **For experts:**
See [Advanced Architecture](#advanced-architecture) below.

# # What is Latent Panel?

The Latent Panel stores conversation context as **vectors** (numbers)
instead of text, making AI reasoning much faster and more efficient.

# ## Simple Explanation

**Traditional Approach:** - Stores conversation as text: "User: What is
X? AI: X is..." - Each new message: Add more text, search through all
text - Problem: Gets slow with long conversations

**Latent Panel Approach:** - Converts messages to vectors: \[0.2, -0.1,
0.8, ...\] (256 numbers) - Stores conversation as math: Easy to search
and combine - Result: 50-80% less processing, same quality

# ## How It Works (Simple Version)

1.  **Convert to Vectors** - Turn messages into numbers (embeddings)
2.  **Store Efficiently** - Keep vectors in memory for fast access
3.  **Smart Summarization** - Combine multiple vectors into one when
    needed
4.  **Quick Search** - Find relevant context using math instead of text
    search

# # Performance Results

  Metric            Before     After            Improvement
  ----------------- ---------- ---------------- ---------------------
  Token Usage       100%       20-50%           50-80% reduction
  Reasoning Speed   Baseline   2-3× faster      Significant speedup
  Memory Usage      High       Low              More efficient
  Context Quality   Same       Same or better   Maintained accuracy

# # Research Foundation

# ## Coconut: Chain of Continuous Thought

**Paper**: "Training Large Language Models to Reason in a Continuous
Latent Space" (Hao et al., Dec 2024)

**Core Innovation**: Models reason in continuous latent space using
hidden states (`h_t`) instead of tokens, bypassing
tokenization/detokenization during reasoning steps.

**Key Mechanisms**: - **Special Tokens**: `<bot>` (begin latent mode),
`<eot>` (end latent mode) - **Latent Mode**: Feed `h_t` directly as next
input embedding (skip token embedding lookup) - **Training**:
Multi-stage curriculum - Stage k replaces first k reasoning steps with
k×c continuous thoughts

**Performance** (GPT-2 base model): \| Dataset \| Coconut Accuracy \|
Coconut Tokens \| CoT Accuracy \| CoT Tokens \| Token Reduction \|
\|---------\|------------------\|----------------\|--------------\|------------\|-----------------\|
\| GSM8k \| 34.1% \| 8.2 \| 42.9% \| 25.0 \| **67%** \| \| ProntoQA \|
99.8% \| 9.0 \| 98.8% \| 92.5 \| **90%** \| \| ProsQA \| 97.0% \| 14.2
\| 77.5% \| 49.4 \| **71% + 25% accuracy boost** \|

**Emergent Behavior**: - BFS-like exploration: Continuous thoughts
encode multiple paths simultaneously - Progressive pruning: Model
maintains possibilities, eliminates incorrect paths gradually - Implicit
value function: Scoring nodes by "height" (distance to terminal states)

# ## Johnson-Lindenstrauss (JL) Random Projection

**Theorem**: For n points in R\^d, random projection to k dimensions
with k \>= O((log n) / ε²) preserves pairwise distances within (1±ε)
with probability \>1-δ.

**Application in Fluxibri**: Compress 512-dim embeddings → 256 dims
before Perceiver-lite to reduce memory and computation (attention is
O(n²d)).

# # Architecture

# ## LatentPanel Structure

``` go
type LatentPanel struct {
    SessionID  string          // User session identifier
    Vectors    [][]float32     // Latent vectors (capacity × vectorDim)
    Metadata   []PanelMeta     // Provenance for each vector
    Capacity   int             // Max vectors (typically 16-64)
    VectorDim  int             // Embedding dimension (typically 256-512)
    Created    time.Time       // Panel creation timestamp
    Updated    time.Time       // Last modification timestamp
    Version    int             // Increments on each Add()
}

type PanelMeta struct {
    Source    string    // "warp_chunk" | "question" | "answer" | "latent_plan" | "prior_turn"
    Score     float32   // Warp chunk score or confidence (0.0-1.0)
    Turn      int       // Conversation turn number (0=initial query)
    ChunkID   string    // Reference to original Warp chunk (if applicable)
    Timestamp time.Time // When vector was added to panel
}
```

**Memory Layout**: - Example: 32 vectors × 256 dims = 32 KB vectors +
3.2 KB metadata = **\~35 KB per panel** - Store capacity: 1000 sessions
= **\~35 MB RAM**

# ## PanelStore (LRU Cache)

``` go
type PanelStore struct {
    panels   map[string]*list.Element  // session_id → LRU element
    lru      *list.List                // Doubly-linked list (MRU at front)
    maxSize  int                       // Max panels (typically 1000)
    hitCount int64                     // Cache hits
    missCount int64                    // Cache misses
    mu       sync.RWMutex              // Thread-safety
}
```

**LRU Eviction Policy**: 1. On cache miss: Create new panel, push to
front 2. If at capacity: Evict oldest panel from back (persist to Redis
before removal) 3. On cache hit: Move panel to front (MRU)

# # Operations

# ## 1. Panel.Add(vector, metadata)

**Purpose**: Append a new latent vector to the panel.

**Mapping to Coconut §3.1**: Populating the latent array during
reasoning.

**Algorithm**:

        1. Check capacity (return ErrPanelFull if full)
        2. Validate vector dimension (return ErrDimensionMatch if wrong)
        3. Copy vector (avoid aliasing with caller's slice)
        4. Append to Vectors[] and Metadata[]
        5. Update timestamp, increment Version
        6. Record Prometheus metric: fluxibri_latent_panel_size

**Example**:

``` go
panel := store.GetOrCreate(sessionID, 64, 256)
embedding := warpCore.RetrieveChunk(chunkID) // 256-dim vector
meta := PanelMeta{Source: "warp_chunk", Score: 0.95, ChunkID: chunkID}
panel.Add(embedding, meta)
```

**Thread-safety**: Caller must hold panel lock (panel operations assume
single-threaded within session).

------------------------------------------------------------------------

# ## 2. Panel.Summarize(k)

**Purpose**: Compute compact representation of the panel (k vectors or
less).

**Mapping to Coconut §3.2**: Mean pooling of latent array
(Perceiver-lite uses 32 → 1 vector).

**Algorithm**:

    If k == 1:
        Return centroid (element-wise mean of all vectors)
    Else if k >= len(Vectors):
        Return copy of all vectors
    Else:
        Use k-means++ to select k representative vectors

**Example**:

``` go
// Before Perceiver-lite: Compress 32 vectors → 1 centroid
summary := panel.Summarize(1)
latentReasoner.Plan(question, summary[0])
```

**Performance**: O(n×d) for centroid, O(k×n×d) for k-means++ (n=panel
size, d=vectorDim).

------------------------------------------------------------------------

# ## 3. Panel.Project(targetDim)

**Purpose**: Reduce dimensionality using Johnson-Lindenstrauss random
projection.

**Mapping to Coconut §3.3**: Compress embeddings before Perceiver-lite
(512 → 256 dims).

**Algorithm**:

        1. Generate projection matrix P: [vectorDim × targetDim]
       - Sample from N(0, 1/sqrt(targetDim))
       - TODO: Cache matrices for common (vectorDim, targetDim) pairs
        2. For each vector v:
       - Compute v' = v × P  (matrix multiplication)
        3. Create new panel with projected vectors
        4. Copy metadata

**Example**:

``` go
// Compress 512-dim embeddings → 256 dims before Perceiver
projected := panel.Project(256)
perceiverLite.Attend(projected.Vectors)
```

**JL Guarantee**: For n points, projection to k \>= O((log n) / ε²) dims
preserves distances within (1±ε).

**Performance**: O(n×d×t) where n=panel size, d=vectorDim, t=targetDim.
\~100μs for 32×512→256.

------------------------------------------------------------------------

# ## 4. Panel.Export()

**Purpose**: Serialize panel to flat array for Redis persistence.

**Mapping to Coconut §3.4**: Session continuity across requests.

**Format**:

    [num_vectors, vector_dim, v1[0], v1[1], ..., v1[d-1], v2[0], ..., vN[d-1]]

**Example**:

``` go
// Persist panel to Redis before eviction
data := panel.Export()
redis.Set(fmt.Sprintf("panel:%s", sessionID), data, 24*time.Hour)

// Restore panel on cache miss
data := redis.Get(fmt.Sprintf("panel:%s", sessionID))
panel := LatentPanel.Import(data)
```

**Memory**: `2 + n×d` float32s = `8 + 4×n×d` bytes (32 vectors × 256
dims = 32.8 KB).

------------------------------------------------------------------------

# ## 5. PanelStore.GetOrCreate(sessionID, capacity, vectorDim)

**Purpose**: Retrieve existing panel or create new one (with LRU
eviction).

**Algorithm**:

        1. Acquire lock
        2. Check map: if found, move to front (MRU), increment hitCount
        3. If not found:
       a. Increment missCount
       b. Attempt to hydrate from Redis; create new panel when no snapshot exists
       c. If at maxSize: Evict oldest (back of LRU list, persisting snapshot first)
       d. Insert hydrated/new panel at front
        4. Release lock
        5. Return panel

**LRU Eviction**: - Evicts least recently used panel when cache full -
Persists the evicted panel to Redis (MessagePack) before removal so
future cache misses can hydrate it back - Records metrics:
`fluxibri_latent_cache_evictions_total`,
`latent_panel_evicted_persist_total`

**Example**:

``` go
store := NewPanelStore(1000) // Capacity: 1000 sessions
panel := store.GetOrCreate(sessionID, 64, 256)
// panel is guaranteed valid, either retrieved or newly created
```

**Thread-safety**: Fully thread-safe (uses RWMutex internally).

------------------------------------------------------------------------

# ## 6. LatentPanelOps.Analogize(a, b, c)

**Purpose**: Compute Word2Vec-style Analogien (`b - a + c`) direkt im
Panel und optional die nächsten gespeicherten Gedanken zurückgeben.

**Usage**:

``` go
resp, _ := latentOps.Analogize(ctx, &latentpanelpb.AnalogizeRequest{
    SessionId: sessionID,
    BaseA:     &latentpanelpb.Vector{Values: embed("draft")},
    BaseB:     &latentpanelpb.Vector{Values: embed("final")},
    QueryC:    &latentpanelpb.Vector{Values: embed("new_draft")},
    Metric:    latentpanelpb.DistanceMetric_DISTANCE_METRIC_COSINE,
    K:         2,
})
latentPlan := resp.GetResult().GetValues()
related := resp.GetNeighbors()
```

**Details**: - Unterstützt Kosinus (Standard), L2 und Dot-Product als
Distanzmetrik für das Ranking. - Läuft komplett auf CPU (\~100 µs für
≤64 Vektoren) und nutzt die bestehende Brute-Force-KNN-Pipeline. -
Praktisch für Fragen wie „X verhält sich zu Y wie A zu ?" oder um
latente Transformationen (z.B. „Entwurf → finale Antwort") auf neue
Inhalte zu übertragen.

# ## 7. Automatische Antwort-Persistenz

-   Nach erfolgreicher Generierung fügt der Orchestrator die finale
    Antwort als Vektor (`source=answer`) ins Panel ein. So stehen
    Folgefragen sofort auf latenter Ebene zur Verfügung.
-   Vektorquelle: priorisiert das konfigurierte Embedding-Backend; fällt
    bei Ausfall auf `SimpleTextEmbedding()` zurück (deterministischer
    256-D-Vektor).
-   Metadaten: speichert u.a. `confidence`, `tier` und ob eine
    Eskalation zum größeren Modell stattfand, damit Analyse-Tools den
    latentem Verlauf nachvollziehen können.
-   Akzeptanzschwelle: `LATENT_CONFIDENCE_ACCEPT` (Standard 0.78)
    entscheidet, ob die latente Antwort direkt ausgeliefert oder ein
    Worker-Cascade für weitere Verfeinerung gestartet wird.

------------------------------------------------------------------------

# # Data Flow

# ## Request Flow with Latent Reasoning

        1. User Query Arrives
       ↓
        2. Orchestrator: Check session → GetOrCreate panel
       ↓
        3. Warp-Core: Retrieve top-k chunks (256-dim embeddings)
       ↓
        4. Panel.Add(chunk_embeddings[0..k])  # Populate panel
       ↓
        5. Panel.Summarize(1) → centroid      # Compress to 1 vector
       ↓
        6. Latent Reasoner (worker_pico):
       - Project centroid to 256 dims (if 512-dim)
       - Perceiver-lite: Attend to centroid + question
       - Generate latent plan (hidden state h_t)
       ↓
        7. Panel.Add(latent_plan, meta{Source: "latent_plan"})
       ↓
        8. Worker_micro: Short decode (use latent plan as seed)
       ↓
        9. If confidence < threshold:
          Escalate to worker_small for refinement
       Else:
          Return short answer
       ↓
        10. Panel persisted on session end (Export to Redis)

# ## Multi-turn Conversation

    Turn 1: User asks "What is X?"
      - Panel: [warp_chunk_1, warp_chunk_2, ..., latent_plan_1]

    Turn 2: User asks "How does it relate to Y?"
      - Panel: [warp_chunk_1, ..., latent_plan_1, prior_turn_answer_1, warp_chunk_N, latent_plan_2]
      - Latent Reasoner sees **all prior context** in panel (not just text)

    Turn 3: User asks "Summarize"
      - Panel.Summarize(4) → 4 representative vectors
      - Latent Reasoner: Use summary for efficient reasoning

------------------------------------------------------------------------

# # Thread-Safety Guarantees

# ## LatentPanel

-   **Not thread-safe**: Operations assume caller holds lock
-   Rationale: Single session = single goroutine (no concurrency within
    session)
-   Caller responsibility: Acquire lock before calling
    Add/Summarize/Project/Export

# ## PanelStore

-   **Fully thread-safe**: All operations use RWMutex
-   GetOrCreate: Write lock (modifies LRU + map)
-   Get: Read lock (read-only access)
-   Update: Write lock (replaces panel in map)
-   Stats: Read lock (computes metrics)

------------------------------------------------------------------------

# # Prometheus Metrics

  --------------------------------------------------------------------------------------------------------------
  Metric                                          Type         Labels           Description
  ----------------------------------------------- ------------ ---------------- --------------------------------
  `fluxibri_latent_panel_size`                    Gauge        `session_id`     Number of vectors in panel

  `fluxibri_latent_panel_ops_total`               Counter      `operation`      Total operations
                                                                                (add/summarize/project/export)

  `fluxibri_latent_cache_hit_rate`                Gauge        \-               Cache hit rate (0.0-1.0)

  `fluxibri_latent_cache_size`                    Gauge        \-               Current number of panels in
                                                                                store

  `fluxibri_latent_cache_evictions_total`         Counter      \-               Total LRU evictions

  `fluxibri_latent_projection_duration_seconds`   Histogram    \-               JL projection latency

  `fluxibri_latent_summarize_duration_seconds`    Histogram    \-               Summarization latency
  --------------------------------------------------------------------------------------------------------------

**Grafana Dashboard Queries**:

``` promql
# Cache hit rate over time
fluxibri_latent_cache_hit_rate

# Panel size distribution
histogram_quantile(0.95, fluxibri_latent_panel_size)

# Projection performance (p50, p95, p99)
histogram_quantile(0.50, rate(fluxibri_latent_projection_duration_seconds_bucket[5m]))
histogram_quantile(0.95, rate(fluxibri_latent_projection_duration_seconds_bucket[5m]))
histogram_quantile(0.99, rate(fluxibri_latent_projection_duration_seconds_bucket[5m]))

# Eviction rate (per second)
rate(fluxibri_latent_cache_evictions_total[5m])
```

------------------------------------------------------------------------

# # Configuration

# ## Environment Variables

``` bash
# Panel Store Configuration
LATENT_PANEL_CAPACITY=64               # Max vectors per panel (16-256)
LATENT_PANEL_VECTOR_DIM=256            # Embedding dimension (128-512)
LATENT_STORE_MAX_SESSIONS=1000         # LRU cache capacity
LATENT_PANEL_TTL_HOURS=24              # Redis TTL for persisted panels

# Latent Reasoner Configuration
LATENT_REASONER_MODE=hybrid            # classic | latent | hybrid
LATENT_REASONER_CONFIDENCE_THRESHOLD=0.7  # Escalate to worker_small if < threshold
LATENT_PERCEIVER_LAYERS=4              # Perceiver-lite depth (2-8)
LATENT_PERCEIVER_HEADS=8               # Attention heads (4-16)
```

# ## Tuning Guidelines

**Panel Capacity**: - **16**: Short sessions, low memory (\~8
KB/panel) - **32**: Standard sessions (GSM8k sweet spot, \~16
KB/panel) - **64**: Long conversations, high context (\~32 KB/panel)

**Vector Dim**: - **128**: Fast, low memory, lower accuracy - **256**:
Balanced (Coconut default) - **512**: High accuracy, 2× memory + compute

**Store Max Sessions**: - **100**: Single-user development (\~3.5 MB
RAM) - **1000**: Small deployment (\~35 MB RAM) - **10000**: Production
(\~350 MB RAM)

------------------------------------------------------------------------

# # Future Enhancements

# ## 1. Dynamics Models (Dreamer/MuZero)

Extend Perceiver-lite with dynamics head for trajectory rollouts:

    h_{t+1} = f_dynamics(h_t, a_t)  # Predict next latent state given action

# ## 2. Cache Augmentation

Integrate offline coprocessor that asynchronously augments KV cache with
latent embeddings (Liu et al., 2024).

# ## 3. Latent Memory Consolidation

Store successful latent plans in Warp-Core for reuse:

    If latent_plan achieves high score:
        warpCore.Store(latent_plan, metadata{Type: "latent_plan", Score: 0.95})

# ## 4. Continuous Thought Pretraining

Train from scratch with latent-first curriculum (100B tokens,
multi-stage).

------------------------------------------------------------------------

# # References

1.  **Coconut**: Hao et al. (2024). "Training Large Language Models to
    Reason in a Continuous Latent Space". arXiv:2412.06769.
    [Link](https://arxiv.org/abs/2412.06769)
2.  **Johnson-Lindenstrauss**: Johnson & Lindenstrauss (1984).
    "Extensions of Lipschitz mappings into a Hilbert space".
    Contemporary Mathematics.
3.  **Perceiver/Perceiver IO**: Jaegle et al. (2021). "Perceiver:
    General Perception with Iterative Attention". ICML.
4.  **Cache Augmentation**: Liu et al. (2024). "Inference Scaling
    vs. Continuous Thought". HuggingFace 2412.17747.
5.  **World Models**: Ha & Schmidhuber (2018). "World Models".
    arXiv:1803.10122.

------------------------------------------------------------------------

# # Code Examples

# ## Basic Usage

``` go
package main

import (
    "github.com/mfahsold/fluxibri_core/pkg/latent"
)

func main() {
    // Initialize panel store
    store := latent.NewPanelStore(1000)

    // Get or create panel for session
    sessionID := "user-123"
    panel := store.GetOrCreate(sessionID, 64, 256)

    // Add Warp chunk embeddings
    embedding := []float32{...} // 256-dim vector from Warp-Core
    meta := latent.PanelMeta{
        Source: "warp_chunk",
        Score: 0.95,
        ChunkID: "chunk_abc123",
    }
    panel.Add(embedding, meta)

    // Summarize for latent reasoner
    summary := panel.Summarize(1) // Centroid
    // Pass summary[0] to Perceiver-lite...

    // Project to lower dimension
    projected, _ := panel.Project(128)

    // Export for Redis persistence
    data := panel.Export()
    // redis.Set(fmt.Sprintf("panel:%s", sessionID), data, 24*time.Hour)

    // Check cache stats
    size, maxSize, hitRate := store.Stats()
    fmt.Printf("Cache: %d/%d panels, hit rate: %.2f\n", size, maxSize, hitRate)
}
```

# ## Integration with Orchestrator

``` go
func (o *Orchestrator) HandleQuery(ctx context.Context, req *QueryRequest) (*QueryResponse, error) {
    // 1. Get or create latent panel
    panel := o.latentStore.GetOrCreate(req.SessionID, 64, 256)

    // 2. Retrieve Warp chunks
    chunks := o.warpCore.Retrieve(req.Question, 10)
    for _, chunk := range chunks {
        meta := latent.PanelMeta{
            Source: "warp_chunk",
            Score: chunk.Score,
            ChunkID: chunk.ID,
        }
        panel.Add(chunk.Embedding, meta)
    }

    // 3. Summarize for latent reasoner
    summary := panel.Summarize(1)

    // 4. Call latent reasoner (worker_pico)
    planResp, err := o.latentReasoner.Plan(ctx, &LatentPlanRequest{
        Question: req.Question,
        Context: summary[0],
    })
    if err != nil {
        return nil, err
    }

    // 5. Add latent plan to panel
    meta := latent.PanelMeta{
        Source: "latent_plan",
        Score: planResp.Confidence,
    }
    panel.Add(planResp.LatentPlan, meta)

    // 6. Escalate if low confidence
    if planResp.Confidence < 0.7 {
        return o.workerSmall.Refine(ctx, planResp)
    }

    return &QueryResponse{Answer: planResp.ShortAnswer}, nil
}
```

# ## Cascade Confidence Bridge

-   **Latent → Cascade hints**: The orchestrator distills each
    `LatentReply` into a `CascadeHints` payload (confidence deltas, tier
    override, floors/ceilings). High-confidence traces (-10% threshold,
    floor 0.65) stay on the smaller tier; low-confidence replies (+15%
    threshold) escalate immediately to `worker_small`/`worker_big`.
-   **Metrics**: `orchestrator_latent_confidence_ratio{tier}` exposes
    per-tier histograms so we can tune heuristics without spelunking
    through logs.
-   **Fallback discipline**: When latent confidence \<0.45, the cascade
    starts at the safer tier and applies a tighter acceptance ceiling
    (≤0.98) before handing control to classic CoT.

# ## Warp-Core Search Hinting

-   **Per-query probe scaling**: `computeWarpProbeScale` derives a scale
    factor from query complexity, keyword detection, and requested
    `TopK`. The value is shipped via gRPC metadata and applied inside
    Warp-Core's `RetrieveTokensWithHints`.
-   **Candidate fan-out**: The same metadata carries a multiplier for
    IVF candidate expansion so only hard questions widen ANN search
    windows.
-   **Instrumentation**: `retriever_warp_probe_scale{complexity}` and
    `retriever_warp_candidate_multiplier{complexity}` record how often
    ANN knobs move, keeping Prometheus dashboards in sync with latent
    routing.

------------------------------------------------------------------------

**Status**: ✅ Implemented (LSC-01 complete) **Next Steps**: LSC-02
(Special Tokens & Mode Switching), LSC-03 (Training Curriculum)
**Documentation Updated**: 2025-10-02
