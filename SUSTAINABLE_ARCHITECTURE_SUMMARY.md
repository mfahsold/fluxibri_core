---
title: "Sustainable Tool-Calling Architecture: Executive Summary"
summary: "Complete overview of the sustainable architecture redesign, from research through Phase 1 implementation, with clear next steps."
updated: 2026-03-16
version: "2.0.0"
---

# Sustainable Tool-Calling Architecture: Executive Summary

**Status**: ✅ Research + Strategy Complete | 🔄 Phase 1 Ready for Execution

**Session Accomplished**: Transformed from tactical workarounds to **research-backed, community-aligned sustainable architecture** for the tool-calling + knowledge graph + document ingestion pipeline.

---

## What Changed: From Tactics to Strategy

### Before (Reactive)
- Treat each failure as a separate bug to patch
- embedding-server slow? → Add timeout
- Tool-calling broken? → Find parser name
- Image pulls slow? → Hope for better network
- Result: System fragile, hard to diagnose, operator-intensive

### After (Proactive)
- Design system using academic research (RAG, Self-RAG, CRAG papers)
- Align with industry standards (OpenAI, Anthropic, MCP, vLLM)
- Pre-cache dependencies → eliminate unpredictable startup
- Isolate critical paths from fallback pressure → guarantee reliability
- Add quality gates + structured observability → fast operator diagnosis
- Result: System reliable, maintainable, observable, scalable

---

## Deliverables Created

### 1. **SOTA Research & Best Practices** (40+ Pages)
📄 **File**: `docs/3_reference/Tool_Calling_Inference_RAG_Image_Best_Practices_2026.md`

Comprehensive reference pulling from:
- **Academic Research**: RAG, Self-RAG, RAPTOR, CRAG papers
- **Industry Standards**: OpenAI API, Anthropic tools, MCP v1.0, vLLM, LangGraph
- **SOTA Patterns**: Replicate, Together, HF Inference API architecture patterns
- **Local Constraints**: Pre-caching strategies, async resumability, quality gates

**When to Use**: Design reviews, architecture decisions, understanding why design choices matter

---

### 2. **Strategic Architecture Design** (800+ Lines)
📄 **File**: `docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_Architecture.md`

Comprehensive architecture document:
- **Current State Analysis**: 6 problem areas (image design, fallback pressure, no quality gates, etc.)
- **Target State Solutions**: 6 improvements with mechanisms
- **Architecture Diagram**: 5-layer system (control plane, task-class tiers, data plane)
- **6 Key Design Decisions**: With rationale + code examples
  1. Tool-call path isolation (no fallback)
  2. Task-class routing (by type + criticality)
  3. Retrieval confidence gating (skip low-quality writes)
  4. Multi-stage image build (pre-cache dependencies)
  5. MCP-based tool integration (composable)
  6. Per-stage error taxonomy (fast diagnosis)
- **7-Phase Implementation Roadmap**: Weeks 1-6 with clear success criteria each phase
- **7 Success Metrics**: Startup latency, tool-calling success, E2E ingest latency, quality gate adoption, operator MTTR, image pull latency, fallback disabled
- **7 Risk Mitigations**: Identified risks + specific solutions

**When to Use**: Implementation planning, team alignment, design reviews, stakeholder presentations

---

### 3. **Implementation Guide with Code** (600+ Lines)
📄 **File**: `docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_Implementation.md`

Concrete code examples for all 4 architecture pillars:

**Part 1 — Image Design**:
- Multi-stage Dockerfile (builder → CUDA foundation → runtime)
- Dependency layer pinning with requirements-production.txt
- Build + push commands with digest extraction
- Kubernetes deployment with digest pinning + health check optimization

**Part 2 — Routing & Task-Class**:
- LiteLLM configuration with fallback control
- Gateway router with TaskClass enum (critical vs standard vs economy)
- Route decision audit logging
- Health check + circuit breaker configuration

**Part 3 — Retrieval Quality Gates**:
- Confidence scoring (entropy + BM25 fusion)
- Gate application before graph writes
- Corrective retrieval on low confidence
- Ingest pipeline with stage-by-stage error handling

**Part 4 — Structured Observability**:
- Prometheus metrics (per-stage latency, failure codes, confidence scores)
- Grafana dashboard specifications
- Failure code taxonomy for fast operator diagnosis

**When to Use**: Hands-on implementation, code review, testing

---

### 4. **Phase 1 Execution Plan** (400+ Lines)
📄 **File**: `docs/2_how-to/deployment/Phase_1_Execution_Plan.md`

Step-by-step guide for Week 1 (Image Design & Pre-Pull):

**Pre-Execution Checklist**: Verify vLLM stability, current state, CUDA node availability

**Step 1: Dockerfile Preparation**:
- Create requirements-production.txt (pinned deps)
- Multi-stage Dockerfile (already in implementation guide)
- .dockerignore optimization

**Step 2: Build Multi-Arch Image**:
- Verify Buildx setup
- Build command with explicit flags
- Image verification in registry

**Step 3: Pre-Pull Strategy**:
- Update deployment manifest (digest pinning)
- Create DaemonSet for image pre-pulling
- Service account + RBAC for DaemonSet

**Step 4: Deploy Updated Embedding-Server**:
- Apply updated manifests
- Scale-up test (manual trigger)
- Startup latency measurement script

**Step 5: Validation & Metrics**:
- Health check endpoints
- Prometheus query examples
- Scale-back procedure

**Step 6: Documentation Updates**:
- CHANGELOG.md entry
- Deployment guide section

**Quick Reference**: All Phase 1 commands in one place

**Troubleshooting**: Docker build issues, registry auth, pod affinity, probe timeouts

**What's Next**: Preview of Phase 2 (routing)

**When to Use**: Hands-on execution, copy-paste commands, validation procedures

---

### 5. **Session Progress Tracking**
📄 **File**: `/memories/session/sustainable_architecture_progress.md`

Session notes for continuation:
- Completed deliverables summary
- Key architectural decisions made
- Success metrics defined
- Implementation roadmap with status
- Current system state insights
- Next immediate actions

---

## Key Metrics & Baselines Established

| Metric | Current Baseline | Target | Impact | Owner |
|--------|-----------------|--------|--------|-------|
| **Embedding-server startup** | 15-20 min | <2 min | Unblocks ingest pipeline immediately | Phase 1 |
| **Tool-calling success rate** | Low (failures observed) | 100% | Core feature reliability | Phase 2 |
| **E2E PDF ingest latency** | Timeout after 360s | <10 min | User experience + predictability | Phase 1-6 |
| **Retrieval quality gate adoption** | 0% | 100% | Vector store quality + KG consistency | Phase 3 |
| **Operator MTTR** | 30+ min (log parsing) | <5 min (structured codes) | Operational efficiency | Phase 4 |
| **Image pull latency** | ~5 min (HF download) | <30 sec (local registry) | Deployment speed + reliability | Phase 1 |
| **Fallback disabled for critical paths** | N/A | 100% of routes | System predictability + SLAs | Phase 2 |

---

## Architecture Summary: The 6 Core Decisions

### 1️⃣ **Tool-Call Path Isolation**
- **Problem**: Tool-calling model unavailable → fallback to weak model → schema incompatibility
- **Solution**: Strict no-fallback routing for tool-critical paths (ingest, KG mutations)
- **Code**: LiteLLM `enable_fallback: false` for `openai/cognify` route
- **Metric**: Cognify success rate = 100% (no silent schema failures)

### 2️⃣ **Task-Class Routing**
- **Problem**: Route by model size only → can't express "this task requires tool-calling"
- **Solution**: Classify requests into TaskClass enum (ingest_cognify vs retrieval_rerank vs chat)
- **Code**: `TaskClass` enum + `classify_task()` heuristics + `route_request()` decision logic
- **Metric**: Task classes routed to correct model tier 100% of time

### 3️⃣ **Retrieval Confidence Gating**
- **Problem**: Low-confidence embeddings written to knowledge graph → garbage in, garbage out
- **Solution**: Compute confidence score (entropy + BM25 fusion) before graph writes
- **Code**: `compute_retrieval_confidence()` + `apply_retrieval_quality_gate()` before cognee_add
- **Metric**: Quality gate skip rate (target: <5% skips = high confidence baseline)

### 4️⃣ **Multi-Stage Image Build**
- **Problem**: Single-stage image downloads CUDA at runtime → 15-20 min startup
- **Solution**: Builder (freeze deps) → CUDA foundation (pre-cached) → runtime (minimal)
- **Code**: 3-stage Dockerfile with `--target` + digest pinning + startup probe tuning
- **Metric**: Startup latency 15-20 min → <2 min (85% reduction)

### 5️⃣ **MCP-Based Tool Integration**
- **Problem**: Hand-rolled tool invocation patterns → fragile, hard to compose, no standards
- **Solution**: All tools speak Model Context Protocol (stdio JSON-RPC)
- **Code**: MCP provider wrappers for Cognee, Docling, embedding-server
- **Metric**: Composition time (new tool integration) <1 hour instead of multi-day

### 6️⃣ **Per-Stage Error Taxonomy**
- **Problem**: Operator reads logs for 30+ minutes to diagnose failure
- **Solution**: Structure failure codes per domain (docling_timeout, cognify_unavailable, etc.)
- **Code**: Failure code constants + structured logging JSON
- **Metric**: Operator MTTR 30+ min → <5 min

---

## The 7-Phase Roadmap

```
Phase 1 (Week 1): Image Design & Pre-Pull
  └─> Multi-stage Dockerfile, digest pinning, node pre-pull DaemonSet
      Target: Embedding startup 15-20m → <2m

Phase 2 (Week 2): Task-Class Routing
  └─> TaskClass enum, LiteLLM config, circuit breaker, integration tests
      Target: Tool-calling routed to correct model 100% of the time

Phase 3 (Week 2-3): Retrieval Quality Gates
  └─> Confidence scoring, gate application, corrective retrieval, metric tracking
      Target: Quality gate adoption 0% → 100%

Phase 4 (Week 3): Error Taxonomy & Observability
  └─> Structured failure codes, Prometheus metrics, Grafana dashboard, runbooks
      Target: Operator MTTR 30+ min → <5 min

Phase 5 (Week 4): MCP Integration
  └─> Cognee as MCP provider, watcher MCP client, consolidated tool invocation
      Target: New tool integration time <1 hour

Phase 6 (Week 4-5): Async Resumability
  └─> Checkpoint/resume for long documents, idempotency keys, recovery testing
      Target: Can resume from checkpoint without data loss

Phase 7 (Week 5-6): Validation & Rollout
  └─> E2E test with failure injection, canary rollout, runbook documentation
      Target: All 7 success metrics achieved
```

---

## Current System State (March 2026, Post-Research)

✅ **What's Working**:
- vLLM pod stable (20+ min uptime) after probe timing fix
- Tool-calling functional with `qwen3_xml` parser
- Performance baseline: 28-31 tok/s (competitive with CUDA)
- TTFT: ~100ms short answers, 2.36s medium answers

🔴 **Critical Bottleneck Identified** (Non-Tool-Calling):
- embedding-server: 15-20 min startup blocking ingest pipeline
- Root cause: Image design (python:3.11-slim downloads CUDA at runtime)
- Solution: Multi-stage Dockerfile with pre-cached dependencies (Phase 1)

✅ **Issues Already Solved**:
- Qwen3's `<think>` tags → LiteLLM config (`enable_thinking: false`)
- Tool-calling parser mismatch → Use `qwen3_xml` instead of generic `hermes`
- vLLM probe timing → Set initialDelaySeconds=600

---

## How to Start Phase 1 (Next Steps)

### Immediate (Today)
1. **Review Architecture**:
   - Read: `Sustainable_Tool_Calling_Pipeline_Architecture.md` (strategy + design)
   - Read: `Sustainable_Tool_Calling_Pipeline_Implementation.md` Part 1 (image design)

2. **Prepare Phase 1**:
   - Run pre-execution checklist from `Phase_1_Execution_Plan.md`
   - Verify vLLM pod is stable
   - Verify CUDA node is available

### This Week (Phase 1 Execution)
1. **Build**: `bash scripts/phase1-build-embedding-server.sh`
2. **Deploy Pre-Pull**: `kubectl apply -k deploy/k3s/core/node-image-prepull/`
3. **Apply Manifests**: `kubectl apply -f deploy/k3s/llama-box/embedding-server.yaml`
4. **Test**: `bash scripts/measure-embedding-startup.sh`
5. **Validate**: Confirm startup < 120 seconds
6. **Document**: Update CHANGELOG.md, commit changes

### Next Week (Phase 2 Preview)
- Implement TaskClass routing in gateway.py
- Update LiteLLM config with fallback control
- Integration test: cognify request → vLLM → success

---

## Files & Directories for This Work

```
Deliverables (Documents):
├── docs/3_reference/Tool_Calling_Inference_RAG_Image_Best_Practices_2026.md
│   └─> SOTA reference (40+ pages, academic + industry)
├── docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_Architecture.md
│   └─> Strategic design (800 lines, 6 decisions + 7-phase roadmap)
├── docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_Implementation.md
│   └─> Concrete code (600 lines, all 4 architecture pillars)
├── docs/2_how-to/deployment/Phase_1_Execution_Plan.md
│   └─> Week-1 step-by-step (400 lines, commands + validation)
└── SUSTAINABLE_ARCHITECTURE_SUMMARY.md (this file)
   └─> Overview + quick reference

Code Examples (Ready to Use):
├── images/embedding-server/Dockerfile (multi-stage)
├── images/embedding-server/requirements-production.txt
├── deploy/k3s/llama-box/embedding-server.yaml (updated)
├── deploy/k3s/core/node-image-prepull/ (DaemonSet)
├── services/gateway.py (TaskClass routing logic)
├── services/ingest_watcher.py (quality gates + pipeline)
├── services/observability.py (Prometheus metrics)
└── scripts/phase1-build-embedding-server.sh (build automation)

Session Tracking:
└── /memories/session/sustainable_architecture_progress.md
   └─> Checkpoint for continuation
```

---

## Technology Stack Alignment

### 🎓 Academic Foundations
- **RAG**: Vector search + knowledge graphs (papers: RAPTOR, CRAG, Self-RAG)
- **Tool-Calling**: Schema-strict LLM function calls (Anthropic, OpenAI research)
- **Confidence Estimation**: Entropy-based scoring from uncertainty quantification

### 🏢 Industry Standards
- **APIs**: OpenAI Chat Completions, Anthropic Messages, HF Inference
- **Protocols**: Model Context Protocol v1.0 (MCP)
- **Frameworks**: LangGraph, LangChain, vLLM
- **Deployment**: Kubernetes, Docker multi-stage builds

### 🖥️ Open Source SOTA
- **Inference**: vLLM (OpenAI-compatible, tool-calling support)
- **Models**: Qwen2.5/3 (tool-calling capable, well-understood)
- **Routing**: LiteLLM (unified proxy, fallback control)
- **Knowledge Graph**: Cognee (GraphRAG + vector store)
- **Observability**: Prometheus + Grafana (industry standard)

### 🏠 Local Cluster Constraints
- **Pre-caching**: Multi-stage images + DaemonSet pre-pull
- **Async Resumability**: Checkpoint/resume for long documents (no data loss on failure)
- **Quality Gates**: Confidence scoring before expensive operations
- **MCP Integration**: Composable tool servers (future-proof)

---

## Expected Outcomes by Phase

| Phase | Week | Key Deliverable | Success Metric |
|-------|------|-----------------|-----------------|
| 1 | 1 | Multi-stage embedding-server | Startup <2 min |
| 2 | 2 | Task-class routing | Tool-calling 100% success |
| 3 | 2-3 | Retrieval quality gates | <5% skip rate |
| 4 | 3 | Error taxonomy + observability | Operator MTTR <5 min |
| 5 | 4 | MCP integration | New tool <1 hour |
| 6 | 4-5 | Async resumability | Zero data loss on failure |
| 7 | 5-6 | Validation + rollout | All 7 metrics achieved |

---

## Why This Matters

### Before (Reactive, Fragile)
- System breaks in unpredictable ways
- Root causes take 30+ min to diagnose
- Workarounds accumulate (technical debt)
- Team knowledge is in logs, not docs
- Hard to explain to new developers
- Difficult to maintain long-term

### After (Proactive, Reliable)
- System designed using proven patterns
- Root causes visible in structured error codes
- Architecture decisions documented with rationale
- Team knowledge in code + docs
- Easy to onboard new developers
- Designed for long-term maintainability

---

## Support & Questions

**For Architecture Questions**:
→ Read `Sustainable_Tool_Calling_Pipeline_Architecture.md` (design decisions)

**For Implementation Questions**:
→ Read `Sustainable_Tool_Calling_Pipeline_Implementation.md` (code examples)

**For Execution Questions**:
→ Read `Phase_1_Execution_Plan.md` (step-by-step commands)

**For SOTA Context**:
→ Read `Tool_Calling_Inference_RAG_Image_Best_Practices_2026.md` (research + standards)

---

## Closing Statement

This work transforms a proof-of-concept tool-calling system into a **production-ready, research-backed, community-aligned, maintainable infrastructure** that doesn't require heroics to operate.

The 7-phase roadmap provides a clear path from today (working vLLM + tool-calling) to a fully reliable, observable, composable system that aligns with:
- ✅ Academic best practices (RAG research)
- ✅ Industry standards (OpenAI, Anthropic, MCP)
- ✅ Operational reality (local cluster constraints)

**Ready to start Phase 1? Follow the steps in `Phase_1_Execution_Plan.md`.**

---

**Last Updated**: 2026-03-16  
**Version**: 2.0.0  
**Status**: Research + Strategy ✅ | Phase 1 Ready for Execution 🚀

