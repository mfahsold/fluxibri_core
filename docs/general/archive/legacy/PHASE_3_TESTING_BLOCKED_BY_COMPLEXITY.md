# Phase 3 Testing: Blocked by Complexity Algorithm

# # Status: ✅ Implementation Complete, ⚠️ Testing Blocked

# ## What Works ✅

1.  **Production CoT Steering Vector** (COMPLETE)
    - Extracted from TinyLlama-1.1B-Chat-v1.0 using contrastive
        prompting
    - File: `models/cot_steering_vector.bin` (2048 dims, 8KB)
    - Stats: mean=-0.0003, std=0.0221, norm=1.0 (normalized from 4.08)
    - **Successfully loaded by orchestrator**:
        `"Steering vector loaded"` with size=4096, norm=0.9999991
2.  **Status Streaming** (COMPLETE)
    - Orchestrator publishes 4 new Redis PubSub events:
        - `LATENT_COT_START` - 🧠 Reasoning begins
        - `LATENT_COT_COMPLETE` - ✅ Reasoning finished
        - `LATENT_COT_FAILED` - ❌ Reasoning failed
        - `LATENT_VECTOR_LOADED` - 🎯 Steering vector loaded
    - HUD handlers display all events with emoji indicators and
        detailed metrics
3.  **Docker Volume Mount** (COMPLETE)
    - Added `../../models:/models:ro` to orchestrator service
    - File: `deploy/compose/docker-compose.yml` modified
    - Orchestrator container force-recreated to pick up volume
    - Steering vector now accessible at
        `/models/cot_steering_vector.bin`
4.  **Worker Registration** (WORKING)
    - Workers successfully register in Redis at `nodes:*` pattern
    - Example: `nodes:worker_big` with `tier=big`, `status=idle`,
        `backends=llama`
    - Heartbeats every 30 seconds, health checks passing
5.  **Simple Query Success** (PROVEN)
    - Test: `./fluxibri ask "What is 2 + 2?"`
    - Complexity: "simple" → tier: "micro"
    - Cascade: micro (timeout) → small (SUCCESS)
    - Confidence: 0.75 (above threshold 0.7)
    - **Proves the complete pipeline works when tier selection is
        correct**

# ## What's Broken ⚠️

**Critical Issue**: Complexity calculation is too aggressive

**Symptoms**:

``` bash
$ ./fluxibri ask "If x² = 16 and x > 0, what is x + 5?"
Error: cascade failed: no active workers available for tier big
```

**Root Cause Analysis**:

1.  **Query is rated "complex"** (should be "medium"):
    - Log: `"complexity":"complex"` → maps to tier "big"
    - Problem: Simple math question with equation shouldn't be
        "complex"
    - Expected: Math with single variable = "medium" → tier "small"
2.  **hasActiveWorkerTier("big") returns false** (even though workers
    exist):
    - Redis shows `nodes:worker_big` with `tier=big`, `status=idle`
    - `ActiveSince(time.Minute)` returns workers (proven by simple
        query working)
    - Possible causes:
        a.  Scheduler policy filtering (hw map requirements: cores,
            memory, GPU)
        b.  Model class matching (Redis shows empty `modelClass` field)
        c.  Backend support check (workers report `backends=llama`)
3.  **Scheduler fallback fails**:
    - Log:
        `"Scheduler failed for 'big' tier, attempting fallback to 'small' tier"`
    - Log:
        `"fallback to 'small' tier also failed: no suitable node found"`
    - This suggests the scheduler's `selectWorkerWithPolicy` is
        failing for both tiers
    - Yet simple query successfully uses `worker_small` -
        contradiction!

**Evidence Timeline**:

``` log
13:07:58 - Test query: "If x² = 16 and x > 0, what is x + 5?"
13:07:58 - Complexity: "complex" → tier: "big"
13:07:58 - hasActiveWorkerTier("big") returns false
13:07:58 - Scheduler fallback to "small" fails: "no suitable node found"
13:07:58 - Cascade fails: "no active workers available for tier big"

13:35:05 - Test query: "What is 2 + 2?"
13:35:05 - Complexity: "simple" → tier: "micro"
13:35:05 - worker_micro successfully receives job (times out after 20s)
13:35:05 - Escalates to tier "small"
13:35:05 - worker_small successfully completes (confidence 0.75)
13:35:05 - PROVES scheduler CAN find and use workers when complexity is lower
```

# ## Hypotheses

**Hypothesis 1**: Hardware info map is incomplete/empty - The scheduler
checks `hw[entry.Name]` which might be empty - If `hw` map is empty,
`meetsPolicy` fails for all workers - Simple query bypasses this somehow
(different code path?)

**Hypothesis 2**: Policy requirements too strict for "big" tier -
`UseCasePolicy` for "complex" might require GPU or high memory - Workers
don't report hardware info properly - Need to check
`policyFor(profile, "big")` requirements

**Hypothesis 3**: Model class mismatch - Redis shows empty `modelClass`
field - Scheduler might require specific model classes for higher
tiers - Simple queries might not check model class

# ## Next Steps (In Order)

1.  **Debug Hardware Info Map** (15 min):

    ``` go
    // In pkg/orchestrator/scheduler.go:SelectWorker
    log.Infow("Hardware map contents", "size", len(hw), "entries", hw)
    ```

    - Rebuild orchestrator
    - Run test query
    - Check if `hw` map is empty

2.  **Debug Policy Requirements** (10 min):

    ``` go
    // In pkg/orchestrator/scheduler.go:selectWorkerWithPolicy
    log.Infow("Policy details", "policy", policy, "backend", backend, "candidates", len(candidates))
    ```

    - Check what `policyFor(profile, "big")` returns
    - Verify MinCores, MinMemoryGB, RequiresGPU values

3.  **Temporary Workaround**: Lower complexity threshold (5 min):

    ``` go
    // In pkg/orchestrator/query_complexity.go:evaluateQueryComplexity
    // Change line ~85 to make math queries "medium" instead of "complex"
    if strings.Contains(queryLower, "=") || regexp.MustCompile(`\d+`).MatchString(query) {
        return ComplexityMedium  // was ComplexityComplex
    }
    ```

    - Rebuild orchestrator
    - Test: Should now route to "small" tier
    - **This will unblock latent steering testing immediately**

4.  **Proper Fix**: Tune complexity algorithm (30 min):

    - Review `evaluateQueryComplexity` logic in `query_complexity.go`
    - Math queries should score:
        - Single variable + simple operation = "medium"
        - Multiple variables OR multi-step = "complex"
    - Add test cases for common query types

# ## Success Criteria

**Minimum** (unblock testing): - Math query routes to "small" tier
(workaround #3) - Latent steering triggers for math queries - Status
events appear in HUD - Reasoning quality comparison possible

**Complete** (production ready): - Complexity algorithm accurately
classifies queries - Hardware info properly populated for all workers -
Scheduler policy requirements documented - "big" tier workers properly
recognized and used

# ## Research Notes

**Complexity Algorithm Reference**: - Based on FrugalGPT cascade routing
(arXiv:2305.05176) - Current implementation:
`pkg/orchestrator/query_complexity.go` - Maps: Simple → micro, Medium →
small, Complex → big - Factors: token count, keyword patterns, math
indicators, reasoning words

**Scheduler Architecture**: - Entry:
`SelectWorker(reg, rdb, hw, profile, role, backend)` - Policy lookup:
`policyFor(profile, role)` → `UseCasePolicy` - Candidate filtering:
`collectCandidates(reg, hw, priority, models, warmCache, policy, backend)` -
Policy checks: `meetsPolicy(info, entry, models, warmCache, policy)` -
Hardware requirements: MinCores, MinMemoryGB, RequiresGPU

# ## Files Modified Today

1.  `deploy/compose/docker-compose.yml` - Added models volume to
    orchestrator
2.  `pkg/orchestrator/server.go` - Added 4 status event publishers
3.  `cmd/fluxibri/status_hud.go` - Added 4 event display handlers
4.  `models/cot_steering_vector.bin` - Production steering vector (8KB)

# ## Time Investment

-   Phase 3a (Status Streaming): 25 min ✅
-   Phase 3b (CoT Extraction): 2 min ✅
-   Phase 3c (Volume Mount): 5 min ✅
-   Debugging complexity issue: 45 min ⏱️
-   **Total Phase 3**: 77 min (blocked at 60% complete)

# ## Recommended Action

**Immediate**: Apply workaround #3 (lower complexity threshold for math
queries) - Risk: Low (only affects query routing, doesn't break existing
functionality) - Benefit: Unblocks latent steering testing immediately -
Time: 5 min rebuild + 2 min test - Rollback: Simple (revert one line)

**Follow-up**: Debug hardware info map and policy requirements -
Scheduled after latent steering validation - Proper fix for production
deployment - Estimated: 1 hour investigation + 30 min fix
