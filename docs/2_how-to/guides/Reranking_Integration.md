---
title: "Reranking Integration Guide"
updated: 2026-01-09
---

# Reranking Integration Guide

Fluxibri implements multiple reranking strategies to improve retrieval
quality. This guide covers the available methods, configuration, and
best practices.

# # Overview

Reranking refines the initial retrieval results by scoring document
relevance more precisely. Fluxibri supports:

-   **Overlap Reranking** (default): Fast lexical overlap scoring
-   **RRF** (Reciprocal Rank Fusion): Combines multiple rankings
-   **ONNX Cross-Encoder**: Deep semantic relevance scoring
-   **Llama-Server**: LLM-based reranking via external endpoint

# # Architecture

# ## Reranking Pipeline

``` mermaid
graph TB
    Docs[📚 Retrieved<br/>Documents] --> Provider{🔀 Rerank<br/>Provider}

    Provider -->|overlap| Overlap[⚡ Lexical<br/>Overlap<br/>&lt;1ms]
    Provider -->|rrf| RRF[🔄 Reciprocal<br/>Rank Fusion<br/>~1ms]
    Provider -->|onnx| ONNX[🧠 ONNX<br/>Cross-Encoder<br/>10-50ms]
    Provider -->|llama-server| Llama[🤖 Llama<br/>Server<br/>100-500ms]

    Overlap --> Score1[📊 Score by<br/>Word Overlap]
    RRF --> Score2[🔢 Fuse Multiple<br/>Rankings]
    ONNX --> Score3[🎯 Deep Semantic<br/>Similarity]
    Llama --> Score4[💬 LLM-based<br/>Relevance]

    Score1 --> Sort[📈 Sort by<br/>Score Desc]
    Score2 --> Sort
    Score3 --> Sort
    Score4 --> Sort

    Sort --> Filter{🔍 Score<br/>Threshold}
    Filter -->|above threshold| TopK[✅ Top-K<br/>Documents]
    Filter -->|below threshold| Drop[❌ Drop]

    style Overlap fill:#9f9,stroke:#333,stroke-width:2px
    style RRF fill:#99f,stroke:#333,stroke-width:2px
    style ONNX fill:#f9f,stroke:#333,stroke-width:2px
    style Llama fill:#ff9,stroke:#333,stroke-width:2px
```

# ## Two-Stage Reranking (Recommended for Production)

``` mermaid
flowchart LR
    Input[📚 100 Documents] --> Stage1[⚡ Stage 1<br/>Fast Filter<br/>Overlap/RRF]
    Stage1 --> Filtered[📋 50 Documents<br/>&lt;1ms total]
    Filtered --> Stage2[🧠 Stage 2<br/>Precise Scoring<br/>ONNX]
    Stage2 --> Final[✨ Top 10<br/>High Quality<br/>~50ms total]

    style Stage1 fill:#9f9,stroke:#333,stroke-width:2px
    style Stage2 fill:#f9f,stroke:#333,stroke-width:2px
    style Final fill:#ff9,stroke:#333,stroke-width:2px
```

# # Configuration

# ## Environment Variables

``` bash
# Reranking Provider
RERANK_PROVIDER=rrf  # Options: overlap, rrf, onnx, llama-server

# RRF Configuration
RRF_K=60             # RRF constant (higher = more conservative)
RRF_WEIGHTS=1.0      # Source weights (comma-separated if multiple)

# ONNX Cross-Encoder
ONNX_MODEL_PATH=/models/ms-marco-MiniLM-L-6-v2/model.onnx
ONNX_MAX_SEQ_LENGTH=512
ONNX_BATCH_SIZE=32
ONNX_SCORE_THRESHOLD=0.0
ONNX_NORMALIZE_SCORES=true

# Llama-Server Reranking
LLAMA_RERANK_ENDPOINT=http://localhost:8080/rerank
LLAMA_RERANK_TIMEOUT=5s
```

# # Reranking Methods

# ## 1. Overlap Reranking (Default)

Fast lexical similarity based on query-document word overlap.

**Use When**: - Speed is critical - Queries are keyword-focused -
Limited computational resources

**Configuration**:

``` bash
RERANK_PROVIDER=overlap
```

**Pros**: - Very fast (sub-millisecond) - No external dependencies -
Deterministic results

**Cons**: - Limited semantic understanding - Misses synonyms and
paraphrases

# ## 2. Reciprocal Rank Fusion (RRF)

Combines multiple ranking sources using reciprocal rank scoring.

**Use When**: - Merging local and web research results - Combining
multiple retrieval methods - Need balanced ranking without retraining

**Configuration**:

``` bash
RERANK_PROVIDER=rrf
RRF_K=60  # Lower K = more aggressive fusion
```

**Algorithm**:

    score(doc) = Σ 1 / (k + rank_i(doc))

**Pros**: - No training required - Handles multiple sources gracefully -
Robust to outliers

**Cons**: - Requires multiple input rankings - May over-smooth
differences

**Example Usage**:

``` go
import "github.com/mfahsold/fluxibri_core/pkg/retriever"

config := retriever.DefaultRRFConfig()
config.K = 60
config.Weights = []float64{0.7, 0.3}  // Local + web weights

rrf := retriever.NewRRFFusion(config)
reranked, err := rrf.Fuse(ctx, docs)
```

# ## 3. ONNX Cross-Encoder

Deep neural reranking using cross-encoder models (e.g., MS MARCO
MiniLM).

**Use When**: - Semantic relevance is critical - Accuracy \> latency -
Have GPU/ONNX Runtime available

**Configuration**:

``` bash
RERANK_PROVIDER=onnx
ONNX_MODEL_PATH=/models/ms-marco-MiniLM-L-6-v2/model.onnx
ONNX_BATCH_SIZE=32
ONNX_SCORE_THRESHOLD=0.3  # Filter low-scoring docs
```

**Model Setup**:

``` bash
# Download MS MARCO MiniLM model
mkdir -p /models/ms-marco-MiniLM-L-6-v2
cd /models/ms-marco-MiniLM-L-6-v2

# Get ONNX model (example)
wget https://huggingface.co/cross-encoder/ms-marco-MiniLM-L-6-v2/resolve/main/onnx/model.onnx
```

**Pros**: - High accuracy - Captures semantic similarity - Trained on
query-document pairs

**Cons**: - Slower than lexical methods - Requires model files - GPU
recommended for production

**Example Usage**:

``` go
import "github.com/mfahsold/fluxibri_core/pkg/rerank"

config := rerank.DefaultONNXCrossEncoderConfig()
config.ModelPath = "/models/ms-marco-MiniLM-L-6-v2/model.onnx"
config.ScoreThreshold = 0.3

ce := rerank.NewONNXCrossEncoder(config)
reranked, err := ce.Rerank(ctx, query, docs)
```

# ## 4. Llama-Server Reranking

Uses an external llama.cpp server for LLM-based reranking.

**Use When**: - Need explainable rankings - Have spare LLM capacity -
Want instruction-tuned reranking

**Configuration**:

``` bash
RERANK_PROVIDER=llama-server
LLAMA_RERANK_ENDPOINT=http://localhost:8080/rerank
LLAMA_RERANK_TIMEOUT=10s
```

**Pros**: - Instruction-following - Can explain relevance - Adapts to
complex queries

**Cons**: - Slowest method - Requires external server - Higher latency
variance

# # Performance Comparison

  ------------------------------------------------------------------------------------
  Method         Latency        Accuracy        Memory       Best For
  -------------- -------------- --------------- ------------ -------------------------
  Overlap        \<1ms          Low             Minimal      Speed-critical

  RRF            \~1ms          Medium          Minimal      Multi-source fusion

  ONNX           10-50ms        High            \~500MB      Production quality

  Llama-Server   100-500ms      Very High       External     Research/explainability
  ------------------------------------------------------------------------------------

# # Hybrid Approaches

Combine methods for optimal performance:

# ## Two-Stage Reranking

``` bash
# Stage 1: Fast pre-filter with overlap
# Stage 2: Precise scoring with ONNX on top-K

RERANK_STAGE1_PROVIDER=overlap
RERANK_STAGE1_TOP_K=50

RERANK_STAGE2_PROVIDER=onnx
RERANK_STAGE2_TOP_K=10
```

# ## Adaptive Reranking

Choose method based on query complexity:

``` go
func selectRerankProvider(query string, docCount int) string {
    if docCount < 10 {
        return "overlap"  // Few docs, fast is fine
    }
    if isComplexQuery(query) {
        return "onnx"     // Semantic understanding needed
    }
    return "rrf"          // Balanced default
}
```

# # Monitoring & Metrics

# ## Prometheus Metrics

``` bash
fluxibri_rerank_total{provider="rrf"}           # Total rerank operations
fluxibri_rerank_duration_seconds{provider="rrf"} # Latency distribution
fluxibri_rerank_documents_processed             # Docs per rerank
fluxibri_rerank_errors_total{provider="onnx"}   # Error rate
```

# ## Health Checks

``` go
// Check ONNX model availability
ce := rerank.NewONNXCrossEncoder(config)
err := ce.Health(ctx)

// Test reranking pipeline
docs := createTestDocs()
reranked, err := ce.Rerank(ctx, "test query", docs)
```

# # Tuning Guide

# ## RRF Tuning

The `k` parameter controls fusion behavior:

-   **Low k (20-40)**: Aggressive, favors top-ranked items
-   **Medium k (40-80)**: Balanced, default choice
-   **High k (80-150)**: Conservative, smooths rankings

# ## ONNX Tuning

**Batch Size**: Balance throughput vs latency

``` bash
# High throughput (batch processing)
ONNX_BATCH_SIZE=64

# Low latency (real-time)
ONNX_BATCH_SIZE=8
```

**Score Threshold**: Filter low-quality results

``` bash
# Conservative (keep more)
ONNX_SCORE_THRESHOLD=0.1

# Aggressive (only high-confidence)
ONNX_SCORE_THRESHOLD=0.5
```

# # Integration with Retrieval

# ## Orchestrator Integration

The orchestrator automatically applies reranking:

``` go
// In pkg/orchestrator/server.go
docs := s.rerankDocs(ctx, provider, query, retrievedDocs)
```

Configure via environment:

``` bash
RERANK_PROVIDER=rrf  # Orchestrator uses RRF
```

# ## Custom Reranking Pipeline

``` go
// Retrieve documents
docs, err := retrieverClient.Retrieve(ctx, query)

// Choose reranker
var reranker Reranker
switch provider {
case "rrf":
    reranker = retriever.NewRRFFusion(rrf Config)
case "onnx":
    reranker = rerank.NewONNXCrossEncoder(onnxConfig)
}

// Rerank
reranked, err := reranker.Rerank(ctx, query, docs)

// Use top-K
topK := reranked[:10]
```

# # Troubleshooting

# ## Issue: Slow Reranking

**Diagnosis**:

``` bash
# Check metrics
curl localhost:9090/metrics | grep rerank_duration
```

**Solutions**: - Switch to faster provider (`overlap` or `rrf`) - Reduce
batch size for ONNX - Pre-filter with cheaper method first - Enable
result caching

# ## Issue: Poor Ranking Quality

**Diagnosis**:

``` bash
# Log ranking decisions
RERANK_DEBUG=true
FLUXIBRI_LOG_LEVEL=debug
```

**Solutions**: - Upgrade to ONNX from overlap - Tune RRF k parameter -
Check model path for ONNX - Verify query preprocessing

# ## Issue: ONNX Model Not Found

``` bash
# Error: failed to load ONNX model

# Solution: Download and configure
mkdir -p /models/ms-marco-MiniLM-L-6-v2
# Download model.onnx to this directory
export ONNX_MODEL_PATH=/models/ms-marco-MiniLM-L-6-v2/model.onnx
```

# # Best Practices

1.  **Start Simple**: Use `overlap` or `rrf` initially
2.  **Measure First**: Profile before optimizing
3.  **Two-Stage Approach**: Fast pre-filter → precise rerank
4.  **Cache Results**: Store reranked results for common queries
5.  **Monitor Latency**: Set P95 latency budgets
6.  **A/B Test**: Compare providers with real queries

# # Advanced Topics

# ## Custom Scoring Functions

Implement custom rerankers:

``` go
type CustomReranker struct{}

func (r *CustomReranker) Rerank(ctx context.Context, query string, docs []*pb.Document) ([]*pb.Document, error) {
    scored := make([]ScoredDoc, len(docs))
    for i, doc := range docs {
        scored[i] = ScoredDoc{
            Doc:   doc,
            Score: r.computeCustomScore(query, doc),
        }
    }
    sort.Slice(scored, func(i, j int) bool {
        return scored[i].Score > scored[j].Score
    })
    return extractDocs(scored), nil
}
```

# ## Learning-to-Rank Integration

Future: Train custom reranking models:

``` bash
# Collect ranking pairs
fluxibri export-ranking-data --output rankings.jsonl

# Train custom model
python train_reranker.py --data rankings.jsonl --model-out custom.onnx

# Deploy
ONNX_MODEL_PATH=/models/custom.onnx
```

# # References

-   [RRF
    Paper](https://plg.uwaterloo.ca/~gvcormac/cormacksigir09-rrf.pdf)
-   [MS MARCO
    Models](https://huggingface.co/cross-encoder/ms-marco-MiniLM-L-6-v2)
-   [Web Research Integration](Web_Research_Integration.md)
-   [Retriever Documentation](../reference/Retriever_API.md)
