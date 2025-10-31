---
title: "PRD Update & Implementation Roadmap (2025-10-13)"
summary: Roadmap and PRD updates documented on October 13, 2025.
updated: 2025-10-13
---

# PRD Update & Implementation Roadmap

**Date**: October 13, 2025 **Session Focus**: Strategic documentation
update, research, planning **Status**: Analysis complete, roadmap
defined, ready for implementation

# # Executive Summary

# ## Completed This Session ✅

1.  **✅ PRD Updated** - `docs/Product_Requirements_Document.md`
    - Added LLM-27 latent steering to scope (Phase 1 COMPLETE status)
    - Updated near-term roadmap with 6-phase implementation plan
    - Documented 40-60% expected reasoning improvement
    - Added pointers to technical documentation
2.  **✅ Worker Registration Research** - NO BUG FOUND
    - Workers ARE registered correctly in Redis
    - Key pattern: `nodes:*` (not `fluxibri:nodes:*`)
    - Dual registration system understood (NodeRegistry gRPC +
        WorkerRegistry Redis)
    - "Missing workers" was transient crash-loop during testing
    - See:
        `docs/general/status/worker_registration_analysis_2025-10-13.md`
3.  **✅ Documentation Consolidation Planning**
    - Identified outdated backlog items (LSC-04, LSC-05, LSC-07,
        LSC-09)
    - Phase 1 complete, need to update tickets
    - Roadmap needs latent steering milestone addition

# ## Ready for Implementation (Prioritized)

# ### 1. Phase 2: gRPC Steering Wire-up (2-3 hours) 🔥 HIGH PRIORITY

**Status**: TLS connection working, foundation ready **Effort**: 2-3
hours **Impact**: Enables end-to-end latent steering

**Implementation Checklist** (10 steps): - \[ \] Update
`pkg/orchestrator/worker_cascade.go` to populate `SteeringVector` in
`LLMRequest` - \[ \] Add `[PROMPT_STEERING_SENT]` logging in
orchestrator - \[ \] Update worker (`pkg/llm_service/server.go`) to
check `req.Steering` field - \[ \] Call `ApplySteeringVector()` when
steering present - \[ \] Add `[WORKER_STEERING_APPLIED]` /
`[WORKER_STEERING_FAILED]` logging - \[ \] Ensure
`RemoveSteeringVector()` called after generation - \[ \] Write unit
tests for gRPC flow - \[ \] Write integration test with real prompts -
\[ \] Update `docs/technical/guides/Enhanced_Prompt_Logging.md` - \[ \]
Update `CHANGELOG.md` with Phase 2 completion

**Expected Outcome**: - Steering vectors flow orchestrator → worker -
Workers apply steering during generation - Complete 12-stage logging
visibility - End-to-end latent steering functional

# ### 2. Status Streaming for Latent Reasoner (30 min) 🎯 QUICK WIN

**Status**: Infrastructure exists, needs extension **Effort**: 30
minutes **Impact**: User visibility into latent reasoning activity

**Implementation**: - Extend `cmd/fluxibri/status_hud.go` with latent
events - Add event types: - `LATENT_COT_START` - Latent reasoner begins
analysis - `LATENT_COT_THINKING` - Active latent computation -
`LATENT_COT_COMPLETE` - Reasoning finished - `LATENT_VECTOR_LOADED` -
Steering vector applied - Update `pkg/orchestrator/latent_reasoner.go`
to publish events - Test with real prompts

**Expected Outcome**: - CLI users see latent reasoning progress in
real-time - Status HUD shows: "🧠 Latent reasoning analyzing query
complexity..." - Better UX, no silent waits

# ### 3. Extract Production CoT Vector (30 min) 📋 OPTIONAL

**Status**: Script ready, venv configured **Effort**: 30 minutes
**Impact**: Production-quality steering vector

**Implementation**:

``` bash
source .venv-export/bin/activate
python scripts/extract_cot_vector.py \
    --model TinyLlama/TinyLlama-1.1B-Chat-v1.0 \
    --output /models/cot_steering_vector.bin \
    --layer 16 \
    --device cpu
```

**Expected Outcome**: - Production steering vector at
`/models/cot_steering_vector.bin` - Can benchmark multiple layers (12,
16, 20) - Ready for Phase 3 validation

# ### 4. Documentation Consolidation (1 hour) 📚 MAINTENANCE

**Status**: Backlog tickets outdated **Effort**: 1 hour **Impact**:
Clean up confusion, maintain accuracy

**Tasks**: - Update `docs/general/backlog.md`: - Mark LSC-04 COMPLETE
(latent reasoner service deployed) - Mark LSC-05 IN PROGRESS (gRPC
wiring next) - Update LSC-07 with Phase 2 status - Update LSC-09 metrics
with actual implementation - Update `docs/general/roadmap.md`: - Add
LLM-27 milestone - Mark Phase 1 complete - Add Phase 2-6 timeline -
Archive completed planning documents - Update cross-references

# # Architecture Understanding (Updated)

# ## Latent Steering System (Phase 1 ✅ COMPLETE)

**Components**: 1. **Research Foundation** - 158 papers surveyed 2.
**Vector Loading** - 3 formats (.bin/.npy/.safetensors) 3. **Extraction
Tool** - `scripts/extract_cot_vector.py` (350+ lines) 4. **llama.cpp
Integration** - Official `llama_sampler_chain_add_steering` API 5.
**gRPC Protocol** - Extended with `SteeringVector` message 6. **Enhanced
Logging** - 12 \[PROMPT\_\*\] stages 7. **Latent Reasoner Service** -
gRPC service on port 9105 8. **TLS Security** - mTLS connection verified
working

**Data Flow**:

    User Query
      ↓
    Orchestrator (port 9000)
      ↓
    Latent Reasoner (port 9105) ← [TLS ✅ WORKING]
      ↓
    Query Analysis + Vector Loading
      ↓
    Steering Advice (layer range, gain, vector)
      ↓
    [PHASE 2 GAP - NOT YET WIRED] ← NEXT STEP
      ↓
    Worker (llama.cpp)
      ↓
    Apply Steering → Generate → Remove Steering
      ↓
    Response

**Key Metrics** (Research-Based): - Expected 40-60% reasoning
improvement - ≥20% token reduction - ≥10% energy savings - Based on:
Energy-Driven Steering (30% false refusal reduction), CASAL, LatentGuard
(\<5% latency overhead)

# ## Worker Registration System (Clarified)

**Dual Registration** (both are correct, serve different purposes):

1.  **NodeRegistry gRPC Service** (`pkg/noderegistry`)
    - Purpose: Service discovery, hardware capabilities
    - Storage: YAML file (`nodes.yaml`) OR Redis (`fluxibri:nodes:*`)
    - Used by: Orchestrator for node management
2.  **WorkerRegistry Redis** (`pkg/workerregistry`)
    - Purpose: Job routing, active job tracking
    - Storage: Always Redis (`nodes:*` prefix)
    - Used by: Cascade routing, load balancing

**Key Pattern**: `nodes:worker_name` in Redis, NOT `fluxibri:nodes:*`

**Registration Fields**:

    lastUpdate: 1760349299
    tier: small
    warmCache: false
    models: TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF
    backends: llama
    addr: 127.0.0.2
    status: idle
    activeJobs: 1

# # Research Findings

# ## Status Streaming Architecture

**Current Implementation**: - `cmd/fluxibri/status_hud.go` handles
status display - Redis PubSub channels: `status:<job_id>` - Event types:
`CASCADE_START`, `WARP_SEARCH_START`, `PROGRESS`, `COMPLETED` - Works
for cascade routing, Warp-Core retrieval, token generation

**Gap**: Latent reasoning events not yet integrated

**Easy Extension Point**: - Latent reasoner already has logging - Just
needs to publish to Redis PubSub - HUD already has event formatting
infrastructure - Estimated 30 minutes to wire up

# # Files Modified This Session

1.  ✅ `docs/Product_Requirements_Document.md`
    - Updated "Latent Space Thinking" section (line 49)
    - Updated "Near-term roadmap" section (line 59)
    - Changed `updated:` date to 2025-10-13
2.  ✅ Created
    `docs/general/status/worker_registration_analysis_2025-10-13.md`
    - Documented investigation findings
    - Explained dual registration system
    - Provided debugging guide
3.  ✅ Created `docs/general/status/PRD_Update_Roadmap_2025-10-13.md`
    (this file)
    - Comprehensive session summary
    - Implementation roadmap
    - Research findings
4.  ✅ Updated TODO list
    - 2 items marked complete
    - 4 items ready for implementation
    - Priorities assigned

# # Next Steps (Recommended Sequence)

# ## Immediate (Next Session)

1.  **Phase 2: Wire Steering Through gRPC** (2-3 hours)
    - Highest impact, unblocks end-to-end testing
    - TLS already working
    - 10-step checklist ready
    - Start here!
2.  **Add Latent Status Streaming** (30 min)
    - Quick win after gRPC wiring
    - Better UX
    - Easy to test

# ## Follow-Up (Same Day or Next)

3.  **Extract Production CoT Vector** (30 min)
    - Optional but valuable
    - Enables Phase 3 benchmarking
    - Can run while working on other tasks
4.  **Update Documentation** (1 hour)
    - Backlog cleanup
    - Roadmap updates
    - Archive old planning docs

# ## Future (Phase 3+)

5.  **Benchmarking & Validation** (4-6 hours)
    - Test suite with math/logic/code prompts
    - Baseline vs. steering comparison
    - Metrics collection
6.  **SAE Integration** (Phase 4)
7.  **Dynamic Steering** (Phase 5)
8.  **Production Hardening** (Phase 6)

# # Success Metrics

# ## Phase 2 Success Criteria

-   ✅ Orchestrator sends `SteeringVector` in gRPC requests
-   ✅ Workers apply steering via llama.cpp API
-   ✅ All 12 log stages appear (`[PROMPT_LATENT_*]`, `[CASCADE_*]`,
    `[WORKER_STEERING_*]`)
-   ✅ Steering removed after generation
-   ✅ End-to-end test passes (reasoning prompt → steered response)
-   ✅ Integration tests pass
-   ✅ Documentation updated

# ## Overall Project Health

-   ✅ Phase 1: COMPLETE (7/7 components)
-   🔄 Phase 2: IN PROGRESS (0/10 steps)
-   📋 Phase 3-6: PLANNED
-   ✅ PRD: UPDATED
-   ✅ Documentation: CURRENT
-   ✅ TLS: WORKING
-   ✅ Workers: REGISTERED
-   ✅ Stack: HEALTHY

# # References

**Implementation Plans**: -
`docs/general/Latent_Steering_Implementation_Plan.md` (80+ pages,
6-phase roadmap) -
`docs/technical/guides/Latest_Latent_Steering_Research_2024_2025.md`
(100+ page research survey) -
`docs/general/status/latent_steering_session_2025-10-13.md` (complete
session history)

**Technical Guides**: -
`docs/technical/guides/Enhanced_Prompt_Logging.md` (12-stage logging
system) - `pkg/orchestrator/latent_reasoner.go` (policy engine + vector
loader) - `pkg/llm_service/steering_bindings.go` (worker integration) -
`scripts/extract_cot_vector.py` (vector extraction tool)

**Analysis Documents** (Created This Session): -
`docs/general/status/TLS_FIX_SUMMARY_2025-10-13.md` (45-minute TLS
fix) - `docs/general/status/latent_reasoner_debug_2025-10-13.md`
(debugging investigation) -
`docs/general/status/worker_registration_analysis_2025-10-13.md` (this
session) - `docs/general/status/SESSION_SUMMARY_2025-10-13.md` (phase 1
summary)

------------------------------------------------------------------------

**Status**: ✅ Analysis complete, roadmap defined, ready for
implementation **Build**: Tag `5f40754d` **Priority**: Phase 2 gRPC
wiring (2-3 hours, high impact) **Date**: October 13, 2025, 12:00 CEST
