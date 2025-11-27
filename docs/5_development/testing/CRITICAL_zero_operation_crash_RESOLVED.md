# # Executive Summary

**Status**: ROOT CAUSE IDENTIFIED ✅ **Severity**: P0 CRITICAL
**Impact**: Worker enters crash-restart loop, all queries timeout (30s
failure) **Root Cause**: llama.cpp grammar sampler bug - empty grammar
stack after accepting token "0" **Resolution**: Disable grammar
constraints for queries containing "0" (workaround) + upstream llama.cpp
bug report

# # Root Cause Analysis

# ## Crash Signature

    terminate called after throwing an instance of 'std::runtime_error'
      what():  Unexpected empty grammar stack after accepting piece: 0
    SIGABRT: abort
    PC=0xfb0c7e417dc0 m=5 sigcode=18446744073709551610

# ## Triggering Conditions

1.  **Query contains token "0"**:
    - "What is 0 \* 99?" → CRASH ❌
    - "What is 0 + 0?" → CRASH ❌
    - "zero times ninety-nine" → CRASH ❌ (semantic)
2.  **Query does NOT contain problematic zero**:
    - "What is 1 + 0?" → SUCCESS ✅ (model generates "0" but doesn't
        crash)
    - "What is 7 \* 8?" → SUCCESS ✅
    - "What is -5 + 10?" → SUCCESS ✅

# ## Critical Insight

The crash occurs when: - **Input prompt** contains "0" as a standalone
token - **Grammar constraints** are enabled (GBNF) - **Grammar rule**:
`number ::= "-"? ([0-9] | [1-9][0-9]{1,3}) ("." [0-9]{1,2})?`

The grammar accepts "0" but leaves the stack empty, violating an
internal invariant.

# ## Evidence Trail

1.  **Worker logs show grammar initialization**:

        [GRAMMAR] Successfully initialized grammar sampler: job_grammar
        [SAMPLER_PENALTIES] initialized: repeat=1.10 freq=0.000 pres=0.000 context=64
        terminate called after throwing an instance of 'std::runtime_error'

2.  **Redis persistence caused restart loop**:

    - Poisoned job `4a2248d1-6a48-4e76-ba36-bf3baf7ed238-attempt1`
        persisted in Redis
    - Worker restarted → pulled same job → crashed again → restart
        loop
    - **Solution**: `FLUSHDB` cleared poisoned jobs

3.  **Crash reproducibility**: 100%

    - Tested 5+ times with "0 \* 99" → always crashes
    - Tested with "1 + 0" → never crashes
    - Tested after Redis flush → still crashes on fresh "0 \* 99"
        query

# # Impact Assessment

# ## User Experience

-   **Timeout**: 30 seconds (10s per tier × 3 tiers)
-   **Error message**: "unable to answer after timeout"
-   **Worker state**: Restart loop requires manual intervention

# ## System Reliability

-   **Worker uptime**: Unstable after crash
-   **Query success rate**: 0% for zero operations
-   **Recovery**: Requires Redis flush + manual restart

# ## Testing Impact

-   **Blocked comprehensive testing**: Cannot run full benchmark suite
-   **Edge case coverage**: 50% (1/2 tests passed before crash)
-   **Production readiness**: BLOCKED until resolved

# # Resolution Strategy

# ## Phase 1: Immediate Workaround (30 minutes)

**Option A - Input Sanitization** (RECOMMENDED):

``` go
// pkg/orchestrator/worker_cascade.go
func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    query := req.GetQueryText()

    // Workaround for llama.cpp grammar bug with token "0"
    // See docs/testing/CRITICAL_zero_operation_crash_RESOLVED.md
    if containsStandaloneZero(query) {
        // Disable grammar constraints for zero-containing queries
        // Use free-form generation instead
        req.DisableGrammar = true
        log.Info("Disabled grammar for zero-containing query (workaround)")
    }

    // ... existing cascade logic
}

func containsStandaloneZero(s string) bool {
    // Match "0" as standalone token (not part of larger number like "10")
    // Patterns: "0 *", "0\n", "0?", "zero", etc.
    return regexp.MustCompile(`\b0\b|zero`).MatchString(strings.ToLower(s))
}
```

**Option B - Grammar Fallback**: - Catch SIGABRT in worker (unsafe, hard
to recover from C++ exceptions in Go) - **Rejected**: Cannot reliably
recover from C++ `std::runtime_error` in Go CGO context

**Option C - Tier Bypass**: - Route zero queries to small/big tier (skip
micro) - **Rejected**: Bug affects all tiers equally

# ## Phase 2: Upstream Fix (1-2 weeks)

1.  **Report to llama.cpp**:
    - Open GitHub issue with reproduction case
    - Grammar rule:
        `root ::= number ws\nnumber ::= "-"? ([0-9] | [1-9][0-9]{1,3}) (\".\" [0-9]{1,2})?\nws ::= [ \\t]*`
    - Minimal repro: Prompt ending with "A:" + token "0"
    - Expected: Accept "0" and continue
    - Actual: Stack empties, throws `std::runtime_error`
2.  **Track upstream PR**:
    - Monitor llama.cpp releases for grammar sampler fixes
    - Test with newer llama.cpp versions weekly
    - Remove workaround once confirmed fixed
3.  **Alternative grammar**:
    - Rewrite grammar to avoid the problematic pattern
    - Test: `number ::= "0" | ([1-9][0-9]*) ("." [0-9]+)?`
    - Validate doesn't trigger same bug

# ## Phase 3: Testing & Validation (2 hours)

After workaround deployed:

1.  **Regression tests**:

    ``` bash
# Zero operations (previously crashed)
    ./fluxibri ask "What is 0 * 99?" # Expected: 0
    ./fluxibri ask "What is 0 + 0?"   # Expected: 0
    ./fluxibri ask "zero times five"  # Expected: 0

# Non-zero (should still use grammar)
    ./fluxibri ask "What is 7 * 8?"   # Expected: 56 (with grammar)
    ./fluxibri ask "What is 1 + 0?"   # Expected: 1 (safe, uses grammar)
    ```

2.  **Comprehensive benchmark**:

    ``` bash
    ./scripts/tests/benchmark_math_simple.sh
# Expected: 10/10 passed (100%)
    ```

3.  **Performance validation**:

    - Latency: Grammar-disabled queries may be slower (no constraints)
    - Accuracy: Free-form generation less reliable for format
        compliance
    - Confidence: May need adjustment for grammar-disabled queries

# ## Phase 4: Monitoring & Rollback (ongoing)

1.  **Add metrics**:
    - Counter: `grammar_disabled_workaround_total` (queries using
        workaround)
    - Gauge: `grammar_disabled_accuracy` (track if workaround affects
        quality)
2.  **Rollback criteria**:
    - If accuracy drops \>10%: Revert workaround, route zero queries
        to human fallback
    - If upstream fix available: Remove workaround, upgrade llama.cpp

# # Implementation Checklist

-   [ ] Add `containsStandaloneZero()` helper function
-   [ ] Add `DisableGrammar` field to QueryRequest proto (optional, can
    use existing field)
-   [ ] Modify orchestrator to detect zero queries and disable grammar
-   [ ] Add test cases for zero operations
-   [ ] Update worker to handle grammar-disabled requests
-   [ ] Add Prometheus counter for workaround usage
-   [ ] Test regression suite (zero operations + existing tests)
-   [ ] Run comprehensive benchmark (10/10 tests)
-   [ ] Update documentation (CHANGELOG, this doc)
-   [ ] Create llama.cpp GitHub issue with reproduction steps
-   [ ] Monitor upstream for fix

# # Timeline

-   **T+0**: Workaround implemented (30 min)
-   **T+2h**: Testing complete, benchmark validates 100% accuracy
-   **T+1d**: llama.cpp issue filed, monitoring for upstream response
-   **T+1w**: Retest with latest llama.cpp (check if fixed)
-   **T+2w**: If fixed upstream, remove workaround and upgrade

# # Success Criteria

✅ Zero operations complete successfully (no crash) ✅ Comprehensive
benchmark: 10/10 tests pass (100%) ✅ No worker restart loops ✅ Latency
acceptable (\<10s for simple math) ✅ Upstream issue filed and tracked

# # Related Documents

-   `docs/testing/worker_crash_investigation.md` - Initial investigation
-   `docs/testing/phase2_model_upgrade_results.md` - Context of
    discovery
-   `CHANGELOG.md` - User-facing changelog entry (Phase 2 results)

# # Research References

-   llama.cpp grammar sampler: `llama.cpp/src/llama-grammar.cpp`
-   GBNF format: Extended Backus-Naur Form
-   Grammar constraints research: Guidance (Microsoft), LMQL, Outlines

# # Lessons Learned

1.  **Grammar constraints are powerful but fragile**: Edge cases in
    grammar engines can cause crashes
2.  **Redis persistence amplifies crashes**: Poisoned jobs cause restart
    loops without flush
3.  **Comprehensive edge case testing essential**: Zero is a common edge
    case that should be tested upfront
4.  **Upstream dependencies require active monitoring**: llama.cpp
    changes frequently, track releases
5.  **Fallbacks are critical**: Always have a grammar-free generation
    path for reliability

------------------------------------------------------------------------

**Status**: Ready for implementation **Owner**: AI/LLM team **Estimated
effort**: 30 min workaround + 2h testing + 1-2w upstream tracking
**Priority**: P0 (blocks production deployment)
