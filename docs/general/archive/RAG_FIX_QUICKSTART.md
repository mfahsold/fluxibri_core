# RAG Fix Quickstart Guide 🚀

# # Problem Statement

`./fluxibri ask "..."` returns **"I was unable to derive an answer"**
despite worker generating complete response.

**Status**: - ✅ Stack operational - ✅ Worker generates 512 tokens - ❌
Orchestrator discards answer with `confidence: 0`

------------------------------------------------------------------------

# # Critical Path (3 Hours)

# ## Step 1: Add Logging (30 min) 🔍

**File**: `pkg/orchestrator/worker_cascade.go`

**Find** the answer validation section (\~line 368):

``` bash
cd /home/matthias/fluxibri_core
grep -n "confidence.*0" pkg/orchestrator/worker_cascade.go | head -5
```

**Add** comprehensive logging:

``` go
// After receiving worker response
logging.Logger.Sugar().Infow("WORKER_RESPONSE_RAW",
    "job_id", jobID,
    "response_length", len(response.Text),
    "finish_reason", response.FinishReason,
    "has_text", response.Text != "",
    "token_count", response.TokensGenerated,
)

// Before confidence calculation
if len(response.Text) == 0 {
    logging.Logger.Sugar().Warnw("ANSWER_VALIDATION_FAILED",
        "reason", "empty_response",
        "job_id", jobID,
        "finish_reason", response.FinishReason,
    )
}

// After confidence calculation
logging.Logger.Sugar().Infow("ANSWER_CONFIDENCE_CALC",
    "job_id", jobID,
    "confidence", confidence,
    "answer_length", len(extractedAnswer),
    "has_citations", len(citations) > 0,
    "validation_passed", confidence > threshold,
)
```

**Rebuild**:

``` bash
go build -o fluxibri ./cmd/fluxibri
```

------------------------------------------------------------------------

# ## Step 2: Test & Diagnose (1 hour) 🧪

**Test simple query**:

``` bash
# Terminal 1: Watch logs
docker logs -f compose-orchestrator-1 2>&1 | grep -E "WORKER_RESPONSE|ANSWER_"

# Terminal 2: Send query
./fluxibri ask "What is 2 + 2?"
```

**Check logs for**: - `WORKER_RESPONSE_RAW`: Does worker return text? -
`ANSWER_VALIDATION_FAILED`: Why does validation fail? -
`ANSWER_CONFIDENCE_CALC`: What's the confidence score?

**Common Failure Modes**:

**A. Worker returns empty text**

``` json
{"response_length": 0, "finish_reason": "stop"}
```

→ Check worker logs: `docker logs compose-worker_small-1 | tail -50`

**B. Answer requires citations but query has no context**

``` json
{"has_citations": false, "validation_passed": false}
```

→ Fix: Relax citation requirement for non-RAG queries

**C. Token limit cutoff**

``` json
{"finish_reason": "max_tokens", "token_count": 512}
```

→ Fix: Increase `WORKER_SMALL_MAX_TOKENS` to 1024

------------------------------------------------------------------------

# ## Step 3: Implement Fix (1.5 hours) 🔧

# ### Fix A: Relax Citation Requirement

**File**: `pkg/orchestrator/worker_cascade.go`

**Find** validation logic:

``` go
// Current (too strict)
if !hasCitations(response.Text) {
    confidence = 0
}
```

**Replace** with:

``` go
// Relax for non-RAG queries
if contextProvided && !hasCitations(response.Text) {
    // Only require citations when we gave context
    confidence = 0
    logging.Logger.Sugar().Warnw("MISSING_CITATIONS",
        "job_id", jobID,
        "context_docs", len(contextDocs),
    )
} else if !contextProvided && len(response.Text) > 0 {
    // For pure reasoning/math, accept answer without citations
    confidence = 0.85  // High confidence for non-RAG queries
    logging.Logger.Sugar().Infow("NON_RAG_ANSWER_ACCEPTED",
        "job_id", jobID,
        "answer_length", len(response.Text),
    )
}
```

# ### Fix B: Increase Token Limits

**File**: `.env` or `deploy/compose/.env`

``` bash
# Before
WORKER_SMALL_MAX_TOKENS=512

# After
WORKER_SMALL_MAX_TOKENS=1024
WORKER_BIG_MAX_TOKENS=2048
WORKER_MAX_TOKENS_MATH=2048  # Special limit for math
```

**Restart stack**:

``` bash
cd deploy/compose
docker compose restart worker_small worker_big
```

# ### Fix C: Handle Incomplete Answers

**File**: `pkg/orchestrator/worker_cascade.go`

``` go
// Before: Reject incomplete answers
if response.FinishReason == "max_tokens" {
    confidence = 0
}

// After: Accept if coherent
if response.FinishReason == "max_tokens" {
    if isCoherent(response.Text) && len(response.Text) > 100 {
        confidence = 0.7  // Lower but acceptable
        logging.Logger.Sugar().Infow("PARTIAL_ANSWER_ACCEPTED",
            "job_id", jobID,
            "reason", "coherent_despite_cutoff",
        )
    } else {
        confidence = 0
    }
}

func isCoherent(text string) bool {
    // Simple heuristic: ends with punctuation, no mid-sentence cutoff
    trimmed := strings.TrimSpace(text)
    return strings.HasSuffix(trimmed, ".") ||
           strings.HasSuffix(trimmed, "!") ||
           strings.HasSuffix(trimmed, "?")
}
```

------------------------------------------------------------------------

# ## Step 4: Validate Fix (30 min) ✅

**Test suite**:

``` bash
# Simple query
./fluxibri ask "What is 2 + 2?"
# Expected: "4" or "The answer is 4"

# Math query
./fluxibri ask "If x² = 16, what is x?"
# Expected: "x = 4 or x = -4"

# Explanation query
./fluxibri ask "Explain quantum entanglement in one sentence"
# Expected: Actual explanation (not "unable to derive")
```

**Check logs**:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "ANSWER_CONFIDENCE_CALC|NON_RAG_ANSWER" | tail -10
```

**Success criteria**: - ✅ Queries return actual answers (not "unable to
derive") - ✅ Logs show `validation_passed: true` - ✅ Confidence \> 0
for non-RAG queries

------------------------------------------------------------------------

# # Quick Debugging Reference

# ## Log Patterns

``` bash
# Worker generated response but orchestrator discarded it
docker logs compose-orchestrator-1 2>&1 | grep -A 5 "WORKER_RESPONSE_RAW"

# Answer validation failed
docker logs compose-orchestrator-1 2>&1 | grep -A 3 "ANSWER_VALIDATION_FAILED"

# Confidence calculation details
docker logs compose-orchestrator-1 2>&1 | grep "ANSWER_CONFIDENCE_CALC"

# Worker logs
docker logs compose-worker_small-1 2>&1 | grep -E "finish_reason|tokens_generated"
```

# ## Common Issues

  ----------------------------------------------------------------------
  Symptom                       Cause                   Fix
  ----------------------------- ----------------------- ----------------
  `confidence: 0`               Missing citations       Relax
                                                        requirement for
                                                        non-RAG

  `response_length: 0`          Worker error            Check worker
                                                        logs

  `finish_reason: max_tokens`   Token cutoff            Increase limits

  `has_citations: false`        No context provided     Accept without
                                                        citations
  ----------------------------------------------------------------------

------------------------------------------------------------------------

# # Next Steps After Fix

Once basic RAG is working (queries return actual answers):

1.  **Math Detection** (2h): Sync latent reasoner patterns
2.  **Shared Module** (4h): Extract `pkg/queryanalysis/math.go`
3.  **Prompt Engineering** (3d): Implement 5 specialized prompts
4.  **Advanced Sampling** (2d): Min-P + Mirostat

See full roadmap:
`docs/technical/analysis/RAG_Problem_Analysis_2025-10-13.md`

------------------------------------------------------------------------

# # Emergency Rollback

If fix breaks something:

``` bash
# Revert code changes
cd /home/matthias/fluxibri_core
git diff pkg/orchestrator/worker_cascade.go  # Review changes
git checkout pkg/orchestrator/worker_cascade.go  # Revert if needed

# Rebuild
go build -o fluxibri ./cmd/fluxibri

# Restart stack
cd deploy/compose
docker compose restart orchestrator worker_small
```

------------------------------------------------------------------------

# # Success Metrics

**Before Fix**: - Query success rate: 0% - All answers: "I was unable to
derive"

**After Fix**: - Query success rate: \>70% - Actual answers returned -
Clear error messages when validation fails

------------------------------------------------------------------------

# # Contact / Help

**Documentation**: - Full analysis:
`docs/technical/analysis/System_Flow_Analysis_Math_Query.md` -
Implementation roadmap:
`docs/technical/analysis/RAG_Problem_Analysis_2025-10-13.md`

**Key Files**: - Answer validation: `pkg/orchestrator/worker_cascade.go`
(\~line 368) - Worker config: `.env` or `deploy/compose/.env` - Worker
logs: `docker logs compose-worker_small-1`

**Test Commands**:

``` bash
# Simple test
./fluxibri ask "What is 2 + 2?"

# Check worker health
./fluxibri self-check

# View orchestrator logs
docker logs -f compose-orchestrator-1 | grep ANSWER
```
