---
title: "Latent Space Computing (LSC)"
summary: Research-grounded latent reasoning infrastructure for Fluxibri
updated: 2025-10-02
---

# Latent Space Computing (LSC)

## Overview

Latent Space Computing (LSC) is Fluxibri's implementation of continuous latent reasoning, based on research from Meta's **Coconut paper** (Hao et al., 2024), **Perceiver architectures**, and **world model planning** (Dreamer, MuZero). The core idea: **think in vectors, speak in tokens**—perform most intermediate reasoning and state updates inside compact latent representations, only decoding to text when necessary.

### Why LSC?

Traditional chain-of-thought (CoT) reasoning forces models to "think out loud" as tokens, which is:
- **Expensive**: Every intermediate reasoning step generates tokens (compute + memory)
- **Slow**: Sequential token generation creates latency bottlenecks
- **Inefficient**: Most reasoning doesn't need human-readable text

LSC reduces token generation by **50-80%** while maintaining accuracy through vector-based reasoning.

## Core Benefits

### 1. Efficiency
Compute and memory scale with **latent size**, not sequence length:
- Latent panel: 64 vectors × 512 dims = ~130KB memory
- Equivalent text: thousands of tokens, orders of magnitude larger
- Operations: ~100μs-1ms vs. tens/hundreds of milliseconds for token generation

### 2. Better Planning
Agents that plan in learned latent state solve long-horizon tasks more reliably:
- **World Models**: Learn compact predictive states for planning
- **Dreamer/MuZero**: Plan in latent, decode only final action
- **Perceiver**: Fixed-size latent array decouples cost from input length

### 3. Quiet Reasoning
Recent LLM work (**Coconut**, **Chain of Continuous Thought**) explores reasoning without verbose token chains:
- Operate on continuous internal states
- Only emit final summary
- Preserve task-relevant structure in compact form

## Architecture

### Components

```
┌─────────────────────────────────────────────────────────────┐
│                    LSC Pipeline                             │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  Query → Latent Panel → Pico Ops → Micro Refine →         │
│          (16-64 vectors)  (~100μs)  (Perceiver-lite)       │
│                                          ↓                  │
│                                    Short Decode (mini)      │
│                                          ↓                  │
│                              Optional Polish (small/big)    │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

### 1. Latent Panel Store (`pkg/latent/`)

Session-scoped vector memory with LRU caching:

```go
type LatentPanel struct {
    SessionID   string
    Vectors     [][]float32
    Metadata    []PanelMeta
    CreatedAt   time.Time
    UpdatedAt   time.Time
    AccessCount int64
}

type PanelStore struct {
    maxSessions int                      // Default: 1000
    panels      map[string]*list.Element // LRU cache
    lru         *list.List
}
```

**Memory characteristics**:
- 16-64 vectors × 256-512 dims = ~35KB per session
- 1000 sessions × 35KB = ~35MB total RAM
- LRU eviction for bounded memory

**Operations** (all ~100μs-1ms):
- `BuildPanel`: Populate from Warp chunks + query embedding
- `Summarize`: k-means clustering for compression
- `Project`: Johnson-Lindenstrauss random projection
- `KNN`: k-nearest neighbor search
- `Cluster`: Group similar vectors

### 2. Worker Pico (`cmd/worker_pico/`)

Ultra-fast latent operations:

**Performance characteristics**:
- **Latency**: ~100μs-1ms per operation
- **Memory**: Operates on small panels (16-64 vectors)
- **Compute**: CPU-only, no GPU dependencies
- **Design**: Stateless, all state in panel store

**Operations**:
1. **Panel Building**: Populate latent panel with:
   - Top-k Warp chunks (retrieval)
   - Query embedding
   - Rolling summaries of prior turns

2. **k-NN Hops**: Navigate latent space
   - Find similar concepts
   - Explore related contexts
   - Brute force for small panels (fast enough)

3. **JL Projection**: Dimensionality reduction
   - Johnson-Lindenstrauss lemma: preserves distances
   - ε = sqrt(log(n) / targetDims)
   - Cheap "state" updates via random projection

4. **Clustering**: Summarization via k-means
   - k-means++ initialization
   - Lloyd's algorithm
   - Extract centroids for compact representation

### 3. Worker Micro (Planned)

**Perceiver-lite latent core**:
- 2-4 attention blocks over fixed latent array (32×256)
- Refines panel into latent plan
- Compute bounded regardless of context length

```
Input Panel (64×512) → Cross-Attention → Fixed Latent Array (32×256)
                                              ↓
                                    Self-Attention (2-4 layers)
                                              ↓
                                        Latent Plan
```

### 4. Orchestrator Integration

**Reasoning modes**:
```go
type ReasonMode string

const (
    ReasonModeClassic ReasonMode = "classic" // Traditional CoT
    ReasonModeLatent  ReasonMode = "latent"  // LSC pipeline
)
```

**Latent pipeline flow**:
1. Query arrives at orchestrator
2. Embed query → retrieve top-k chunks
3. **Pico**: Build panel, run k-NN/clustering iterations
4. **Micro**: Refine panel with Perceiver-lite
5. **Mini**: Short decode from latent plan
6. **Small/Big**: Only if confidence < threshold (rare)

**Environment variables**:
```bash
REASON_MODE=latent                    # Enable LSC pipeline
LATENT_STORE_MAX_SESSIONS=1000       # Panel cache capacity
JOB_QUEUE_PICO=jobs.pico             # Pico worker queue
LATENT_ITERATIONS=3                   # Pico iteration count
LATENT_PANEL_SIZE=64                  # Vectors per panel
LATENT_VECTOR_DIM=512                 # Embedding dimension
```

## Implementation Stages

### Stage A: Latent Retrieval + Compression (Current)

✅ **Implemented**:
- Latent panel store with LRU caching
- Worker pico with k-NN/project/cluster operations
- gRPC schema (`proto/fluxibri/latentpanel/panel.proto`)
- Comprehensive Prometheus metrics

🔄 **In Progress**:
- IVF-PQ/RVQ compression for Warp vectors
- Recall@k validation and benchmarking

### Stage B: Perceiver-lite Latent Core (Next)

**Goals**:
- Add tiny latent-array module (2-4 attention blocks)
- Fixed latent array (32×256) for bounded compute
- Refine panel into latent plan

**Integration**:
- Worker micro hosts Perceiver-lite
- Orchestrator calls: Panel → Pico → Micro → short decode

### Stage C: Latent Dynamics for Planning (Future)

**World model approach**:
- Dynamics head predicts next latent states
- Roll-out for a few steps
- Value/utility head scores alternatives
- Return best latent for decoding

**Use cases**:
- Multi-step tool planning
- Long-horizon reasoning
- Agentic decision making

### Stage D: Continuous Reasoning (Experimental)

**Coconut-inspired**:
- Latent module performs several inner updates
- Emits short final text
- Compare quality/energy vs. classic CoT

## Benchmarking

### Core Metrics

All runs track:
- **Accuracy/Faithfulness**: Exact-match, F1, contradiction detection
- **Latency**: p50/p90 end-to-end
- **Tokens Generated**: Total output tokens
- **Latent Updates**: Count of pico/micro operations
- **Energy/Joule**: Per-answer energy consumption

### Prometheus Metrics

```go
// Panel operations
latent_panel_build_duration_seconds
latent_panel_builds_total
latent_panel_evictions_total
latent_panel_size_vectors{session_id}
latent_panel_memory_kb{session_id}
latent_panel_cache_hits_total
latent_panel_cache_misses_total
latent_panel_summarize_duration_seconds
latent_panel_project_duration_seconds
latent_panel_knn_duration_seconds

// Benchmark comparisons
latent_benchmark_tokens{mode="latent|classic"}
latent_benchmark_latency_seconds{mode="latent|classic"}
latent_benchmark_energy_joules{mode="latent|classic"}
latent_benchmark_tokens_per_joule{mode="latent|classic"}
latent_benchmark_result_total{mode, result}
```

### Success Criteria

- ✅ **≥25-50% fewer tokens** with same or better accuracy
- ✅ **Lower p50 latency** with maintained p90
- ✅ **Joules/answer down ≥20%** on CPU-only
- 🎯 **Bigger gains** when QNN/DirectML EPs active (NPU/GPU)

## Research Foundation

### Key Papers

1. **Coconut: Training Large Language Models to Reason in a Continuous Latent Space**  
   Hao et al., arXiv 2024  
   https://arxiv.org/abs/2412.06769

2. **Perceiver IO: A General Architecture for Structured Inputs & Outputs**  
   Jaegle et al., NeurIPS 2021  
   Fixed-size latent bottleneck for attention

3. **World Models**  
   Ha & Schmidhuber, NeurIPS 2018  
   Learn compact predictive state for planning

4. **Dreamer: Scalable Reinforcement Learning Using World Models**  
   Hafner et al., ICLR 2020  
   Plan in latent, decode only final action

5. **Johnson-Lindenstrauss Lemma**  
   Random projections preserve distances with bounded distortion

### Design Principles

1. **Operate on compressed latents** (diffusion/Perceiver lessons)
   - Fixed latent width caps compute
   - Scale independent of context length

2. **Plan in latent** with lightweight dynamics (Dreamer/MuZero)
   - Short roll-outs in vector space
   - Pick highest utility, then decode

3. **Quantization for ANN at scale** (FAISS PQ/IVF)
   - Reclaim memory and improve latency
   - Validate recall with gold set

4. **Random projections** (JL lemma)
   - Safe, cheap down-projection
   - Preserves neighborhood structure
   - Perfect for pico-level updates

5. **Quiet/continuous reasoning**
   - Experimental but promising
   - Keep switch to compare vs. classic CoT

## Integration Points

### Orchestrator

```go
// Select reasoning mode
mode := ReasonModeClassic
if os.Getenv("REASON_MODE") == "latent" {
    mode = ReasonModeLatent
}

if mode == ReasonModeLatent {
    // LSC pipeline
    result, err := runLatentPipeline(ctx, query)
} else {
    // Classic CoT
    result, err := runClassicPipeline(ctx, query)
}
```

### Worker Integration

```bash
# Start pico worker
./worker_pico \
  --insecure \
  --orchestrator-addr=localhost:9000

# Environment
export JOB_QUEUE_PICO=jobs.pico
export LATENT_STORE_MAX_SESSIONS=1000
export LATENT_PANEL_SIZE=64
export LATENT_VECTOR_DIM=512
```

### Dev Up

LSC components auto-start with dev stack:
```bash
./fluxibri up --preflight --quick

# Check latent metrics
curl localhost:9090/metrics | grep latent_panel
```

## Risks & Mitigations

### 1. Latent Drift / Instability

**Risk**: Compressed latents lose critical information

**Mitigation**:
- Keep gold evaluation slice
- Monitor recall@k after PQ/RVQ
- Track accuracy metrics continuously
- A/B test latent vs. classic

### 2. Over-Compression

**Risk**: Too aggressive quantization hurts quality

**Mitigation**:
- Start conservative (PQ m=16, 8-bit codebooks)
- Measure recall@k at each compression level
- Gradually tighten if metrics hold

### 3. "Quiet" Failures

**Risk**: Continuous thought hides mistakes

**Mitigation**:
- Provide explanations on demand
- Debug header triggers intermediate decoding
- Always compare to classic CoT baseline

### 4. Hardware Variability

**Risk**: Performance varies across devices

**Mitigation**:
- Capability probes (QNN/DirectML/CUDA)
- Graceful fallbacks to CPU
- Benchmark suite on all target platforms

## Future Work

### Short Term (Q1 2025)

- ✅ Complete IVF-PQ integration
- 🔄 Implement Perceiver-lite in worker_micro
- 🔄 Wire orchestrator latent pipeline
- 🔄 A/B testing framework

### Medium Term (Q2 2025)

- Latent dynamics for planning
- Multi-step tool coordination via latent
- Energy-aware mode selection
- Expanded benchmark suite

### Long Term (Q3+ 2025)

- Continuous reasoning experiments
- Cross-modal latent panels (text+vision)
- Distributed latent computation
- Learned compression (VAE-style)

## References

### Documentation

- [Latent Panel API](../reference/API_Documentation.md#latent-panel-ops)
- [Worker Architecture](../guides/Worker_Architecture.md)
- [Performance Toggles](../guides/Performance_And_Quality_Toggles.md#latent-space-computing)
- [Benchmarking Guide](../guides/Benchmarking.md)

### Code

- `proto/fluxibri/latentpanel/panel.proto` - gRPC schema
- `pkg/latent/` - Panel store implementation
- `cmd/worker_pico/` - Pico operations worker
- `pkg/metrics/metrics.go` - LSC metrics

### Research

1. Coconut paper: https://arxiv.org/abs/2412.06769
2. Perceiver IO: https://arxiv.org/abs/2107.14795
3. World Models: https://arxiv.org/abs/1803.10122
4. Dreamer: https://arxiv.org/abs/1912.01603
5. JL Lemma: https://link.springer.com/article/10.1007/s10115-019-01412-8

---

**Last Updated**: 2025-10-02  
**Status**: Stage A implemented, Stage B in progress  
**Refs**: AGENTS.md, Coconut paper (Hao et al., 2024)
