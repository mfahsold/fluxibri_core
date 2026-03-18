---
title: "Sustainable Tool-Calling Pipeline Architecture"
summary: "Strategic redesign of Fluxibri inference + ingestion + graph components based on SOTA best practices and local-cluster constraints. Implements strict tool schemas, quality gates, MCP interoperability, and resource-aware image design."
updated: 2026-03-16
version: "1.0.0"
---

# Sustainable Tool-Calling Pipeline Architecture (Fluxibri 2026)

## Strategic Objectives

This architecture redesigns the Fluxibri inference, ingest, and knowledge-graph integration layer to achieve:

1. **Reliability**: Tool-calling-critical paths never fall back to weak models
2. **Sustainability**: Resource-aware image design, pre-cached dependencies, local-registry mirroring
3. **Observability**: Per-stage latency, tool success rates, schema violations, retrieval confidence tracked together
4. **Maintainability**: Clear boundaries between routing, orchestration, and data planes; MCP-based tool interoperability
5. **Scalability**: Asynchronous resumable pipelines, per-stage autoscale, corrective retrieval on low confidence

## Current State → Target State

### Current Problems (2026-03-16)

| Layer | Issue | Root Cause | Impact |
|-------|-------|-----------|--------|
| **Image Design** | embedding-server downloads CUDA at runtime | python:3.11-slim base + pip install | 15-20m startup, blocking ingest |
| **Tool-calling** | No fallback control on critical paths | Global LiteLLM fallback (perf→eco) | Cognee cognify fails with weak models |
| **Routing** | Model selection by size only | LiteLLM alias chain | Can't enforce reliability SLA per task |
| **Ingest Pipeline** | No quality gates before graph write | Direct Docling→Embedding→cognee_add | Garbage in, garbage out; no recovery |
| **Observability** | No per-stage error taxonomy | Logs only, no structured codes | Operator confusion on high-latency runs |
| **Architecture Abstraction** | Tool servers are loose pods, not MCP-integrated | Hand-rolled kubectl exec patterns | Brittle, not composable, hard to onboard |

### Target State

| Layer | Solution | Mechanism | Outcome |
|-------|----------|-----------|---------|
| **Image Design** | Multi-stage build, pre-cached deps, digest pinning | Build: RUN pip cache freeze; Runtime: read-only | Predictable 1-2m startup |
| **Tool-calling** | Strict schemas, reliable tier pinning, 0 fallback for ingest | LiteLLM: task-class routing + disabled fallback per route | 100% schema compliance, deterministic behavior |
| **Routing** | Task-class routing (ingest, retrieval, chat) + reliability tier | Gateway logic: route expensive tasks to warm pool, disable weaker tiers | Predictable latency SLAs by task |
| **Ingest Pipeline** | Retrieval confidence gates, corrective retrieval, async resumable | Watcher: compute confidence score, skip graph if <threshold; retry with web expansion | Fewer bad graph writes, clear recovery paths |
| **Observability** | Structured failure codes, per-stage timing, confidence metrics | Each stage emits structured JSON; Prometheus scrapes | Operator dashboard: 5-minute root cause |
| **Architecture** | MCP everywhere, tool servers as first-class services | Cognee, llama-box, embedding as MCP providers; watcher invokes via stdio | Single integration model, composable |

## Proposed Architecture (Layers)

```
┌─────────────────────────────────────────────────────────────┐
│ END USERS (Open WebUI, Claude CLI, API Clients)             │
└────────────────────┬────────────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────────────┐
│ CONTROL PLANE: API Gateway + Routing + Auth                 │
│ ├─ Task-class Classifier (ingest→tools-relaxed exec)       │
│ ├─ Reliability Router (critical→tool-warm, normal→scale-z0) │
│ ├─ Rate Limiter & Quota Manager                             │
│ └─ Observability: Logging, Tracing, Metrics                 │
└────────────────────┬────────────────────────────────────────┘
                     │
      ┌──────────────┼──────────────┐
      │              │              │
      │              │              │
┌─────▼──┐  ┌────────▼───┐  ┌──────▼──────┐
│ CHAT   │  │  INGEST    │  │  RETRIEVAL  │
│ TIER   │  │  TIER      │  │  TIER       │
├────────┤  ├────────────┤  ├─────────────┤
│vLLM eco│  │vLLM perf   │  │LanceDB+     │
│scale:0 │  │(warm,no◄=) │  │Reranker     │
│qlm:eco │  │QModel:perf │  │             │
└─────────┘  │Fallback:❌ │  └─────────────┘
             └────────────┘

┌─────────────────────────────────────────────────────────────┐
│ DATA PLANE: Specialized Backends + Async Pipelines          │
├────────────────────┬────────────────────────────────────────┤
│ Tool-Calling       │ LLM Runtimes                           │
│ (MCP-compatible)   │ ├─ vLLM (tool endpoint)               │
│ ├─ Cognee GraphRAG │ ├─ LiteLLM (routing layer)           │
│ ├─ Agent Executor  │ └─ Fallback: External APIs (Anthropic)│
│ ├─ Knowledge Ops   │                                        │
│ ├─ Embedding Svc   │ Async Ingest Orchestration           │
│ └─ etc.            │ ├─ Docling (parse)                   │
│                    │ ├─ Embedding-server (vectorize)      │
│                    │ ├─ Watcher (orchestrator + quality)  │
│                    │ └─ Cognee (graph + vector store)     │
├────────────────────┴────────────────────────────────────────┤
│ Storage: LanceDB (vector), Kuzu (graph), SQLite (state)    │
└─────────────────────────────────────────────────────────────┘
```

## Key Design Decisions

### 1. Tool-Calling Path Isolation

**Principle**: Tool-calling-critical tasks (ingest, KG mutation) never fall back to models that can't maintain schema compliance.

**Implementation**:
```yaml
# litellm.yaml
- model_name: openai/cognify
  litellm_params:
    model: openai/Qwen/Qwen3-8B
    api_base: http://vllm-server:8000/v1
    # CRITICAL: disable fallback for tool-calling
    fallback_mode: null
    timeout: 120
  model_info:
    supports_function_calling: true
    reliability_tier: critical  # new field
    enable_fallback: false      # new field
```

**Enforcement**:
- Router rejects requests to `openai/cognify` if no tool-capable backend is available (fail hard, not silent)
- Watcher monitors circuit breaker: if tool-calling endpoint down >2min, pause ingest and alert

### 2. Task-Class Routing

**Principle**: Route based on task characteristics (schema-strictness, latency SLA), not just model size.

**Implementation**:
```python
# Router decision tree
TASK_CLASSES = {
    "ingest_parse": {
        "runtime": "tool_capable",
        "fallback_allowed": False,
        "timeout": 1800,
        "quality_gate": "confidence > 0.85",
    },
    "ingest_cognify": {
        "runtime": "tool_capable",
        "fallback_allowed": False,
        "timeout": 1200,
        "schema_strict": True,
    },
    "retrieval_rerank": {
        "runtime": "any",
        "fallback_allowed": True,
        "timeout": 30,
        "quality_gate": "None",
    },
    "chat_general": {
        "runtime": "any",
        "fallback_allowed": True,
        "timeout": 60,
        "quality_gate": "None",
    },
}
```

### 3. Retrieval Confidence Gating

**Principle**: Don't perform expensive graph writes if vector retrieval confidence is low.

**Implementation** (before cognee_add):
```python
# In ingest-watcher, post-embedding step
retrieval_confidence = compute_confidence(
    scores=embedding_similarity_scores,
    method="similarity_entropy",  # or BM25 fusion confidence
)

if retrieval_confidence < GATE_THRESHOLD:
    # Option 1: Skip graph enrichment, use embedding-only
    # Option 2: Trigger corrective retrieval (BM25 expansion)
    # Option 3: Queue for operator review
    log.warning(f"low_confidence=[{retrieval_confidence}]; skipping graph_add")
else:
    # Proceed to cognee_add with graph mutation
    proceed_to_graph_add()
```

**Metric**: Track "retrieval_quality_gate_skips" to understand when corpus expansion or re-chunking is needed.

### 4. Image Design: Multi-Stage with Pre-Cached Dependencies

**Problem**: embedding-server currently downloads 1.2 GB CUDA packages at runtime.

**Solution**: Multi-stage Dockerfile with dependency layer caching.

```dockerfile
# Dockerfile.embedding-server (multi-stage)
# Stage 1: Builder
FROM python:3.11-slim AS builder
RUN apt-get update && apt-get install -y build-essential
WORKDIR /build
# Freeze pip dependencies with exact digests
COPY requirements.txt .
RUN pip install --target /build/packages -r requirements.txt \
    && du -sh /build/packages  # ~1.2 GB

# Stage 2: CUDA Foundation
ARG CUDA_VERSION=12.8
FROM nvidia/cuda:${CUDA_VERSION}-runtime-ubuntu24.04 AS cuda-base
RUN apt-get update && apt-get clean \
    && echo "CUDA pre-cached in base layer"

# Stage 3: Runtime (minimal, immutable)
FROM cuda-base AS runtime
COPY --from=builder /build/packages /opt/packages
ENV PYTHONPATH=/opt/packages:$PYTHONPATH
WORKDIR /app
COPY app/ .
EXPOSE 8000
CMD ["python", "-m", "app.server"]
```

**Layer Strategy**:
1. Builder layer: frozen once, reused across all pushes
2. CUDA layer: versioned by build date, pre-pulled to nodes
3. Runtime layer: minimal, contains only app + symlinks to packages

**Local-Cluster Deployment**:
1. Pre-pull `nvidia/cuda:12.8-runtime-ubuntu24.04` to target nodes
2. Push final image with digest pin: `registry/embedding-server@sha256:abc123...`
3. Pod uses digest, not :latest

### 5. MCP-Based Tool Server Integration

**Principle**: All external tools (Cognee, Embedding, Docling) should speak MCP for consistent orchestration.

**Current State**: kubectl exec patterns, one-off client code.

**Target State**:
```yaml
# Each tool server as explicit MCP provider
apiVersion: v1
kind: Service
metadata:
  name: mcp-cognee
spec:
  selector:
    app: cognee-mcp
  ports:
  - name: mcp-stdio
    protocol: TCP
    port: 9001
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cognee-mcp
spec:
  template:
    spec:
      containers:
      - name: cognee
        image: cognee/cognee-mcp:main@sha256:...
        # MCP server exposes tools via stdio
        command: ["python", "-m", "cognee.mcp.server"]
        # Watcher invokes via: mcp-client invoke -c cognee-mcp get_graph ...
```

**Watcher Integration**:
```python
# servicespec for MCP tools (from config)
MCP_TOOLS = {
    "cognee": {
        "endpoint": "cognee-mcp:9001",
        "capabilities": ["get_graph", "add_document", "upsert_entity"],
        "timeout": 300,
    },
    "embedding": {
        "endpoint": "embedding-server:8000/mcp",
        "capabilities": ["embed_texts"],
        "batch_size": 128,
    },
}
```

### 6. Per-Stage Error Taxonomy

**Principle**: Structured failure codes (not just logs) for fast operator triage.

**Implementation**:
```python
# Failure codes across ingest pipeline
class IngestFailureCode(str, Enum):
    DOCLING_PARSE_ERROR = "docling_parse_error"
    DOCLING_TIMEOUT = "docling_timeout"
    DOCLING_UNSUPPORTED_FORMAT = "docling_unsupported_format"
    
    EMBEDDING_SERVICE_UNAVAIL = "embedding_service_unavail"
    EMBEDDING_DIMENSION_MISMATCH = "embedding_dimension_mismatch"
    
    COGNEE_SCHEMA_VIOLATION = "cognee_schema_violation"
    COGNEE_TIMEOUT = "cognee_timeout"
    COGNEE_UPSERT_CONFLICT = "cognee_upsert_conflict"
    
    COGNIFY_TOOL_CALL_FAILED = "cognify_tool_call_failed"
    COGNIFY_SEMANTIC_INVALID = "cognify_semantic_invalid"
    COGNIFY_TIMEOUT = "cognify_timeout"
    
    RETRIEVAL_CONFIDENCE_GATE_SKIP = "retrieval_confidence_gate_skip"

# Each stage logs structured event
log.error(
    "ingest_stage_failed",
    failure_code=IngestFailureCode.COGNIFY_TIMEOUT,
    run_id=run_id,
    stage="cognify",
    latency_ms=elapsed_ms,
)
```

## Implementation Roadmap (Phases)

### Phase 1: Image & Foundation (Week 1)
- [ ] Rebuild embedding-server with multi-stage Dockerfile
- [ ] Set up image pre-pull on target nodes (pre-pull-daemonset)
- [ ] Pin all image digests in manifests (replace :latest)
- [ ] Set up local registry mirroring for heavy images

### Phase 2: Routing & Task Classes (Week 2)
- [ ] Implement task-class classifier in gateway logic
- [ ] Add LiteLLM route-specific fallback control
- [ ] Disable fallback for `openai/cognify` route
- [ ] Add circuit breaker: monitor tool-capable endpoint health

### Phase 3: Retrieval Quality Gates (Week 2-3)
- [ ] Implement confidence scoring in watcher
- [ ] Gate graph writes on confidence threshold
- [ ] Add corrective retrieval trigger (BM25 expansion)
- [ ] Track `retrieval_quality_gate_skips` metric

### Phase 4: Error Taxonomy & Observability (Week 3)
- [ ] Define structured failure codes across all stages
- [ ] Instrument watcher to emit failure codes
- [ ] Create Prometheus dashboard: per-stage latency + error distribution
- [ ] Add operator runbook for each error code category

### Phase 5: MCP Integration (Week 4)
- [ ] Migrate Cognee to explicit MCP provider model
- [ ] Add MCP client library to watcher
- [ ] Consolidate tool invocation through MCP
- [ ] Remove kubectl exec patterns

### Phase 6: Async Resumability & Guarantees (Week 4-5)
- [ ] Implement checkpoint/resume logic in watcher for long documents
- [ ] Add idempotency keys to graph upserts
- [ ] Test failure recovery: pause ingest, fix blocker, resume from checkpoint

### Phase 7: Validation & Rollout (Week 5-6)
- [ ] E2E test: full PDF ingest with failure scenarios
- [ ] Measure: startup latency, throughput, error rates vs baseline
- [ ] Canary rollout with metrics comparison
- [ ] Document runbooks for each failure mode

## Success Metrics

| Metric | Baseline (2026-03-16) | Target | Why |
|--------|----------------------|--------|-----|
| Embedding-server startup | 15-20m | <2m | Unblocks ingest parallelization |
| Tool-calling success rate | ~0% (failures) | 100% | Deterministic behavior for Cognee |
| Ingest latency (51 MB PDF) | Timeout after 360s | <10min E2E | Fast feedback loop for users |
| Retrieval confidence gate adoption | 0% | 100% | Prevents garbage graph writes |
| Operator MTTR (mean time to recovery) | 30+ min (log reading) | <5min (structured codes) | Faster incident response |
| Image pull latency | ~5min (HF download) | <30s (local registry) | Reduces deployment blast radius |

## Risks & Mitigations

| Risk | Mitigation |
|------|-----------|
| Multi-stage image builds increase complexity | Document build pipeline; test locally first; use `docker buildx` for multi-arch |
| Confidence gating may skip valid documents | Set gate threshold based on observed distribution; alert on high skip rate; operator override |
| MCP migration requires tool server refactoring | Phased migration; keep fallback to old patterns during transition; document MCP API surface |
| Per-stage timeouts may be too strict | Measure baseline latencies first; set timeouts at p99 + buffer; make timeout configurable per node |
| Digest pinning breaks auto-updates | Automate digest updates via GitOps (Renovate); pin only in prod manifests, test with :latest |

## References & External Alignment

- **Inference Serving**: Replicate, Together, HF Inference patterns
- **Tool-Calling**: Anthropic tools, OpenAI functions spec, MCP v1.0
- **RAG**: RAPTOR (hierarchical summaries), CRAG (corrective retrieval), Self-RAG (confidence signals)
- **Container Design**: Docker multi-stage, NVIDIA Container Toolkit, Kubernetes image policy
- **Observability**: Structured logging (JSON), Prometheus histograms, OpenTelemetry trace standards

## Summary

This architecture achieves sustainable tool-calling integration by:

1. **Isolating critical paths**: No fallback for schema-strict tasks
2. **Pre-caching dependencies**: Multi-stage images, local registry mirroring
3. **Quality gates**: Confidence-based filtering before expensive operations
4. **Clear error semantics**: Structured failure codes for fast diagnosis
5. **MCP interoperability**: Single integration model for all tools
6. **Async & resumable**: Long documents don't block, can retry from checkpoints

The result is a maintainable, observable, and reliable system aligned with industry best practices and academic research on RAG, tool-calling, and inference serving.

---

**Next**: See [Sustainable_Tool_Calling_Pipeline_Implementation.md](./Sustainable_Tool_Calling_Pipeline_Implementation.md) for detailed code changes, configuration examples, and testing procedures.
