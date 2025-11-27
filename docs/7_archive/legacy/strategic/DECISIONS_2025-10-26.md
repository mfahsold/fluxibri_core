# Strategic Decisions - 2025-10-26

# # Decision Summary

# ## ✅ **Frage 1: Admin Dashboard HTTP - Steering-Awareness**

**DECIDED:** Option A (Minimal Admin, Phase 1) - Worker Liste - Energy
Status - **NO** Steering-Metriken in Phase 1

**Rationale:** - Phase 1 Focus: MVP, clean architecture - Phase 2+: Add
Steering Metrics when orchestration stabilizes - Users will be informed
of the planned Phase 2 enhancement

**Implementation Timeline:** Phase 1 (immediate)

------------------------------------------------------------------------

# ## ✅ **Frage 2: Energy + Steering - Priority**

**DECIDED:** Option A (Energy gewinnt immer, in Phase 1) - Energy
Constraint = HARD constraint - Steering ignored in Phase 1

**Phase 2 Enhancement Path:** Option C (Dynamic Hybrid with Data-Driven
Heuristics) - Users informed upfront about this roadmap - Will collect
telemetry data in Phase 1 to inform Phase 2 heuristics - Phase 2: Energy
budget exceptions based on: - Query complexity metrics - Historical
success rates with/without steering - User-configurable priorities
(`ENERGY_PRIORITY_MODE`, `STEERING_PRIORITY_MODE`)

**Implementation Timeline:** - Phase 1: Simple Energy Constraints
(energy wins always) - Phase 2: Data-driven heuristics with user options

------------------------------------------------------------------------

# ## ✅ **Frage 3: Steering Vector Loading**

**DECIDED:** Option E (Custom - Complete Warp-Core Implementation) -
Integrate steering vectors with Warp-Core index - Vectors stored as
compressed MP4 frames in Warp store - GPU-accelerated decoding when
available - Fallback to memory cache for CPU-only setups

**Rationale:** - Warp-Core already handles embedding compression + GPU
decoding - Steering vectors follow same pattern as embeddings - Reduces
disk I/O, maximizes cache efficiency - Research foundation: embedding
compression patterns in Warp-Core

**Concept Document:** `WARP_CORE_STEERING_VECTORS_INTEGRATION.md` (to be
created)

**Implementation Timeline:** - Phase 1: Memory cache (as fallback) -
Phase 1.5: Warp-Core integration planning - Phase 2: Full Warp-Core
steering vector storage

------------------------------------------------------------------------

# ## ✅ **Frage 4: Structured Errors - Steering Failure Handling**

**DECIDED:** Option B (Graceful Degradation) - Worker validates layer
ranges automatically - Adjusts parameters if model mismatch detected -
Always logs: `[WORKER_STEERING_ADJUSTED]` in response metadata - Never
returns error when graceful adjustment possible

**Response Pattern:**

``` json
{
  "response": "...",
  "fluxibri_metadata": {
    "steering_applied": true,
    "steering_gain_adjusted": false,
    "layer_range_adjusted": false
  }
}
```

**Implementation Timeline:** Phase 1 (with Fix #2)

------------------------------------------------------------------------

# ## ✅ **Frage 5: Discovery Fallback + Steering Policy**

**DECIDED:** Option C (Redis Worker Tags) - Workers register with
capability metadata - Discovery filters by tags (max_layers,
steering_capable, etc.) - Aligns with upstream llm-d implementation

**Compatibility with llm-d Upstream:** - Review:
`llm-d/pkg/discovery/registry.go` for tag patterns - Ensure: Metadata
schema matches upstream ServiceNode - Plan: Regular sync checks with
upstream (monthly)

**Implementation Timeline:** Phase 1 (with Fix #5)

------------------------------------------------------------------------

# # 🔄 **Implementation Sequence (6 Fixes)**

  Priority   Fix                       Decision Impact                  Phase   Est. Time
  ---------- ------------------------- -------------------------------- ------- -----------
  1          Metadata Always-Present   ✅ All fixes use this            1       30 min
  2          Structured Errors         ✅ + Graceful Degradation (Q4)   1       1 hour
  3          Admin Dashboard           ✅ Minimal (Q1)                  1       2 hours
  4          Energy → Scheduler        ✅ Energy wins (Q2)              1       1.5 hours
  5          Discovery Fallback        ✅ Worker Tags (Q5)              1       1 hour
  6          Config Hierarchy Docs     ✅ All fixes reference           1       30 min

**Total Phase 1 Implementation Time:** \~6-7 hours

------------------------------------------------------------------------

# # 📋 **Phase 2+ Roadmap**

# ## **Phase 2 (Q4 2025 / Q1 2026)**

**Data Collection (Phase 1):** - Collect metrics: - Query complexity
distribution - Energy budget utilization - Steering success rates -
Worker capability distribution

**Phase 2 Enhancements:** 1. **Admin Dashboard + Steering Metrics**
(Frage 1B) - Steering policy trace - Layer range visualization - Gain
adjustment heatmap

2.  **Energy + Steering Hybrid** (Frage 2C)
    - Dynamic priority based on query complexity
    - Reduced-gain fallback mode
    - User-configurable priority mode
3.  **Warp-Core Steering Vectors** (Frage 3E - Full Implementation)
    - GPU-accelerated vector decoding
    - Compression ratios targeting 10-50KB per vector
    - Redis caching layer for multi-node

------------------------------------------------------------------------

# # 🔗 **llm-d Upstream Compatibility**

# ## **Upstream Repository Tracking**

-   **Repository:**
    [github.com/llm-d/llm-d](https://github.com/llm-d/llm-d) (assumed)
-   **Sync Frequency:** Monthly compatibility check
-   **Alignment Points:**
    - Worker metadata schema (ServiceNode structure)
    - Steering policy decision format
    - Vector application C-hooks
    - Error handling patterns

# ## **Integration Touchpoints**

    Fluxibri                          llm-d upstream
    ├── pkg/discovery/redis_registry → llm-d/pkg/discovery/registry
    ├── pkg/orchestrator/latent_reasoner → llm-d/pkg/reasoner/policy
    ├── internal/llama/hooks/steer.c → llm-d/internal/llama/hooks/steer.c
    └── pkg/config/config.go → llm-d/pkg/config (for steering env vars)

# ## **Compatibility Guarantees**

-   Metadata schema: MUST match upstream ServiceNode
-   Error codes: WHERE POSSIBLE align with llm-d
-   Config naming: WHERE POSSIBLE use llm-d conventions
-   Testing: Monthly upstream compatibility test suite

------------------------------------------------------------------------

# # 📚 **Documentation Changes Required**

# ## **Immediate (Before Implementation)**

1.  Update: `AGENTS.md` with new decisions
2.  Create: `WARP_CORE_STEERING_VECTORS_INTEGRATION.md`
3.  Create: `PHASE2_ENERGY_HEURISTICS_PLAN.md`
4.  Create: `LLM_D_COMPATIBILITY_GUIDELINES.md`

# ## **During Implementation**

1.  Create: `ADMIN_DASHBOARD_MVP_SPEC.md`
2.  Create: `WORKER_METADATA_SCHEMA.md`
3.  Update: `docs/technical/guides/Config_Pattern_Comparison.md`

# ## **After Phase 1**

1.  Create: `PHASE1_COMPLETION_REPORT.md`
2.  Create: `PHASE2_ROADMAP.md` (with data-driven insights)

------------------------------------------------------------------------

# # 🎯 **User Communication**

# ## **What Users See in Phase 1**

-   Clean metadata responses
-   Structured error codes
-   Energy constraints always respected
-   Basic admin dashboard (workers + energy status)

# ## **What Users Are Told About Phase 2+**

> "Phase 1 focuses on clean architecture and energy efficiency. In Phase
> 2, we'll add intelligent energy/steering balancing based on query
> complexity and real-world usage patterns. Your Phase 1 usage helps us
> tune these heuristics accurately."

This approach: ✅ Sets clear expectations ✅ Uses Phase 1 as data
collection phase ✅ Makes Phase 2 roadmap transparent ✅ Justifies data
collection to users

------------------------------------------------------------------------

# # ⚙️ **Implementation Starting Points**

# ## **Fix #1: Metadata Always-Present**

``` go
// pkg/orchestrator/server.go
type QueryMetadata struct {
  SteeringApplied    bool   `json:"steering_applied"`
  SteeringAdjusted   bool   `json:"steering_adjusted"`
  LayerRangeAdjusted bool   `json:"layer_range_adjusted"`
  WorkerTag          string `json:"worker_tag"`
  EnergyUsed         int    `json:"energy_used_mw_s"`
}
```

# ## **Fix #2: Structured Errors**

-   New error enum: `STEERING_APPLICATION_FAILED`,
    `WORKER_CAPABILITY_MISMATCH`
-   Pattern: RFC 7807 Problem Details

# ## **Fix #3: Admin Dashboard**

-   Minimal HTTP endpoints: `/admin/workers`, `/admin/energy-status`
-   No steering metrics in Phase 1

# ## **Fix #4: Energy → Scheduler**

-   Simple gate: if `energyAvailable < queryEnergyEstimate` → reject or
    queue

# ## **Fix #5: Discovery Fallback**

-   Register workers with:
    `{max_layers, steering_capable, energy_profile}`
-   Filter: discovery.FilterByTag("steering_capable", "true")

# ## **Fix #6: Config Docs**

-   Document new metadata fields
-   Document new env vars for Phase 2

------------------------------------------------------------------------

# # 📊 **Decision Matrix - For Reference**

  -----------------------------------------------------------------------
  Question            Option          Phase         Rationale
  ------------------- --------------- ------------- ---------------------
  1                   A (Minimal)     1             MVP focus, simple
                                                    admin

  2                   A→C (Energy     1→2           Safety first,
                      first, then                   data-informed upgrade
                      data-driven                   path
                      hybrid)                       

  3                   E (Warp-Core)   1 (cache)→2   Alignment with
                                      (full)        embedding compression
                                                    strategy

  4                   B (Graceful     1             Robustness,
                      Degradation)                  transparency

  5                   C (Worker Tags) 1             llm-d alignment,
                                                    flexible discovery
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # ✅ **Checkpoint Checklist**

Before starting Phase 1 implementation:

-   [ ] Read: `WARP_CORE_STEERING_VECTORS_INTEGRATION.md` (create first)
-   [ ] Read: `LLM_D_COMPATIBILITY_GUIDELINES.md` (create first)
-   [ ] Confirm: All team members understand Phase 1 scope
-   [ ] Confirm: Users understand Phase 2 roadmap
-   [ ] Setup: Monthly llm-d upstream sync calendar invite
-   [ ] Update: AGENTS.md with new decisions

------------------------------------------------------------------------

# # 📞 **Questions Resolved**

**Q: Will we lose energy efficiency in Phase 2 by adding steering?** A:
No. Phase 2 will use data-driven heuristics to balance them
intelligently. Phase 1 provides the telemetry foundation.

**Q: Will our implementation diverge from llm-d upstream?** A: No. We're
explicitly aligning on metadata schema (Q5, Option C) and reviewing
monthly.

**Q: When do we add Warp-Core steering vector compression?** A: Phase
1.5 planning, Phase 2 implementation. Phase 1 uses memory cache as
proven baseline.

**Q: How do we communicate this to users?** A: Via roadmap docs and
in-app messaging: "Phase 1 is energy-optimized. Phase 2 adds intelligent
steering balancing."
