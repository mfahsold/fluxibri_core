# Orchestrator Architecture Research - Executive Summary

**Date**: October 22, 2025 **Scope**: Research on scientific foundations
for task orchestration in distributed LLM inference **Output**: Two
comprehensive documents created

# # What Was Researched

Scientific literature on: - **Cascade Routing** (FrugalGPT):
Confidence-based worker escalation - **Energy-Aware Scheduling**
(PowerInfer): Hot/cold neuron decomposition - **Throughput
Optimization** (FlexGen): Tensor placement and batch sizing -
**Structured Output** (SGLang): KV cache reuse and FSM-based decoding -
**Load Balancing**: Power-of-two-choices, least-loaded, greedy
strategies - **Multi-Objective Optimization**: Latency vs throughput vs
energy tradeoffs

# # Key Findings

# ## 1. FrugalGPT Cascade Routing (Stanford 2023)

-   **Strategy**: Route queries to cheapest model first, escalate if
    confidence low
-   **Results**: 98% cost reduction while maintaining accuracy
-   **Application**: Fluxibri's complexity → tier mapping (simple→micro,
    medium→small, complex→big)

# ## 2. PowerInfer CPU-GPU Hybrid (NUS/SOSP 2024)

-   **Strategy**: Exploit power-law distribution - 10% hot neurons
    (GPU), 90% cold (CPU)
-   **Results**: 11.69x speedup on consumer GPU (RTX 4090)
-   **Application**: Eco/Power mode selection (CPU-first vs
    GPU-aggressive)

# ## 3. FlexGen Tensor Placement (Stanford 2023)

-   **Strategy**: Solve LP problem to optimize tensor location
    (GPU/CPU/Disk)
-   **Results**: 144 effective batch size on 16GB GPU (OPT-175B)
-   **Application**: Throughput optimization with power constraints

# ## 4. SGLang Structured Output (Stanford/Berkeley 2024)

-   **Strategy**: RadixAttention (KV cache reuse) + FSM (format
    compliance)
-   **Results**: 6.4x throughput improvement
-   **Application**: Task-specific routing for JSON/code generation

# # Current Problem

    Stack Starts ✓
    Health Checks Pass ✓
    ./fluxibri ask "test" ✗ → "no active workers available for tier big"

**Root Cause**: HTTP backends (LocalAI/Ollama) not registered as workers
in orchestrator's Redis registry

**Architecture Mismatch**: - Orchestrator expects workers with tier tags
(pico/micro/small/big) - CGO workers were registered this way - HTTP
backends are services, not workers - Result: Cascade routing finds no
workers, fails

# # Solution Framework

# ## Three-Layer Design

    ┌─ HTTP Backends (existing)
    │  ├─ LocalAI (port 8080)
    │  └─ Ollama (port 11434)
    │
    ├─ Virtual Worker Adapter (NEW)
    │  ├─ HttpBackendWorker type
    │  ├─ Factory pattern for registration
    │  └─ Heartbeat/health checks
    │
    └─ Orchestrator Cascade (updated)
       ├─ Recognize HTTP workers
       ├─ Route queries to backends
       └─ Handle failures/escalation

# ## Tier Mapping Strategy

  Query Type            LocalAI   Ollama   Rationale
  --------------------- --------- -------- ----------------------------
  Simple (FAQ)          Yes       Yes      Route to Ollama (cheap)
  Medium (RAG)          Yes       No       Route to LocalAI (capable)
  Complex (reasoning)   Yes       No       Route to LocalAI (best)

**Registration Tiers**: - LocalAI → Register as tier "big" (most
capable) - Ollama → Register as tiers "small" + "micro" (efficient
options)

# # Operating Modes Framework

Based on research findings:

  -----------------------------------------------------------------------------------
  Mode              Goal                GPU     CPU        Batch     Strategy
  ----------------- ------------------- ------- ---------- --------- ----------------
  **Eco**           Power-constrained   30%     Max        1-4       CPU-first, cold
                                                                     neurons

  **Power**         Balanced            70%     Balanced   8-16      Hybrid CPU-GPU

  **Performance**   Latency SLA         95%     Parallel   32-64     GPU-aggressive

  **Turbo**         Max throughput      100%    Parallel   64+       Freq scaling off
  -----------------------------------------------------------------------------------

# # Implementation Roadmap

# ## Immediate (Today)

1.  Create `HttpBackendWorker` type in Go
2.  Factory for registering LocalAI/Ollama as virtual workers
3.  Update cascade logic to recognize HTTP backends

# ## Phase 1 (48 hours)

-   [ ] Integration testing (worker registration, cascade routing)
-   [ ] Verify `./fluxibri ask` works end-to-end
-   [ ] Confirm tier escalation works

# ## Phase 2 (Week 1)

-   [ ] Add operating mode configuration
-   [ ] Implement power budget constraints
-   [ ] Add worker health monitoring

# ## Phase 3+ (Ongoing)

-   [ ] Advanced optimization (batch sizing, latency SLA)
-   [ ] Integrate advanced backends (vLLM, SGLang)
-   [ ] Multi-zone scheduling

# # Key Technical Decisions

# ## Decision 1: Virtual Worker Registration

**Option A**: Register HTTP backends as pseudo-workers in Redis ✅
CHOSEN - Pro: Minimal changes to cascade logic - Pro: Reuses existing
health/registry infrastructure - Con: HTTP workers behave slightly
differently (no gRPC)

**Option B**: Separate HTTP routing path - Pro: Clean separation of
concerns - Con: Duplicates cascade logic

# ## Decision 2: Tier Granularity

**Option A**: Micro/small/big tiers (current) ✅ CHOSEN - Pro: Existing
orchestrator designed for this - Pro: Maps naturally to model sizes -
Con: Less granular than could be

**Option B**: Custom tiers per backend - Pro: Flexible - Con: Requires
cascade logic redesign

# ## Decision 3: Health Monitoring

**Option A**: Heartbeat via HTTP /health endpoint ✅ CHOSEN - Pro:
Simple, backend-agnostic - Pro: 100-200ms overhead acceptable - Con:
HTTP latency vs direct gRPC

**Option B**: Prometheus metrics polling - Pro: More comprehensive -
Con: Heavier instrumentation

# # Files Created

1.  **`docs/technical/research/ORCHESTRATION_RESEARCH_FINDINGS.md`**
    (2000+ lines)
    - Complete literature review
    - Academic citations
    - Research papers summaries
    - Decision trees and matrices
    - Next steps
2.  **`docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md`**
    (500+ lines)
    - Implementation strategy
    - Code examples
    - Testing plan
    - Configuration guide
    - Rollout plan

# # Recommended Next Steps

# ## 1. Implementation (Priority: CRITICAL)

-   [ ] Run `./scripts/quickstart.sh` to ensure build is clean
-   [ ] Implement `HttpBackendWorker` type + factory
-   [ ] Update `server.go` initialization
-   [ ] Update `worker_cascade.go` routing
-   [ ] Add unit tests

# ## 2. Validation (Priority: HIGH)

-   [ ] Test: `./fluxibri ask "test"` succeeds
-   [ ] Test: Tier selection works (simple→ollama, complex→localai)
-   [ ] Test: Escalation works if tier unavailable
-   [ ] Test: Health checks update Redis registry

# ## 3. Documentation (Priority: MEDIUM)

-   [ ] Update AGENTS.md with HTTP backend architecture
-   [ ] Document new config options
-   [ ] Create troubleshooting guide
-   [ ] Add cascade routing examples

# # Success Criteria

**Before**: Stack healthy but inference fails

    $ ./fluxibri ask "test"
    Error: cascade failed: rpc error: code = ResourceExhausted desc = no active workers available for tier big

**After**: Stack healthy and inference works

    $ ./fluxibri ask "test"
    Query routed to LocalAI (tier big)
    Response: "Testing is important for..."
    Confidence: 0.92
    Latency: 1.2s

# # References

# ## Research Papers Reviewed

-   **FrugalGPT** (arXiv:2305.05176) - Cascade routing for cost
    optimization
-   **PowerInfer** (arXiv:2312.12456, SOSP 2024) - Energy-aware hybrid
    inference
-   **FlexGen** (arXiv:2303.06865) - Tensor placement and batching
-   **SGLang** (arXiv:2312.07104) - Structured output optimization
-   **Collaborative Control** (arXiv:2310.03289) - Networked system
    optimization
-   **Distributionally Robust Optimization** (arXiv:2406.16571, ICML
    2024) 

# ## Tools & Standards

-   vLLM: Efficient LLM serving (Berkeley)
-   Semantic Versioning 2.0.0
-   RAPL: Intel power measurement
-   Consistent hashing + power-of-two-choices

# # Conclusion

Scientific research provides clear guidance on: 1. **Cascade routing**
based on complexity and confidence 2. **Energy-aware scheduling** with
operating modes 3. **Power budget constraints** for resource-limited
environments 4. **Multi-objective optimization** tradeoffs

The immediate issue (HTTP backends not recognized) has a clear solution:
register them as virtual workers with tier mappings. This unblocks the
entire stack and enables advanced optimization in phases 2-3.

------------------------------------------------------------------------

**Document Status**: Ready for Implementation **Next Review**: After
Phase 1 integration testing **Owner**: Orchestrator Team **Last
Updated**: October 22, 2025
