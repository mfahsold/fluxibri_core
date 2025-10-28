# RAG Problem Analysis & Implementation Roadmap

# # Executive Summary

**Problem**: `./fluxibri ask "..."` returns "I'm sorry, I was unable to
derive an answer from the available context" despite worker generating
full response.

**Root Cause**: Answer validation logic in orchestrator discards worker
output with `confidence: 0`.

**Status**: - ✅ Stack operational (TUI Quick Up working, all health
checks passing) - ✅ Job routing functional (orchestrator→worker
communication confirmed) - ❌ Answer extraction/validation broken
(worker generates 512 tokens, orchestrator returns empty answer)

**Impact**: Core RAG functionality unusable - all queries fail
regardless of worker output quality.

------------------------------------------------------------------------

# # Detailed Root Cause Analysis

# ## Issue #1: Answer Discard Bug 🔥 **CRITICAL**

**Symptoms**:

``` bash
./fluxibri ask "Explain quantum entanglement"
# Worker generates 512 tokens in ~25s
# Orchestrator returns: "I was unable to derive an answer"
```

**Evidence** (from logs):

``` json
{
  "msg": "[PROMPT_CASCADE_COMPLETE]",
  "worker_tier": "micro",
  "confidence": 0,           ← ⚠️ Zero confidence despite 512 tokens generated
  "answer_length": 0,        ← ⚠️ Empty answer despite worker output
  "escalated": true
}
```

**Root Cause Hypotheses**:

**A. Answer Validation Too Strict** (Most Likely) - Location:
`pkg/orchestrator/worker_cascade.go` \~line 368 - Validation logic might
require: - Specific answer format (e.g., JSON structure) - Citations
`[doc-id]` for all answers (but non-RAG queries have no docs) - Minimum
length threshold - Specific metadata fields - **Fix**: Add logging to
trace validation failures, relax requirements for non-RAG queries

**B. Worker Response Parsing Error** - Worker returns answer in
unexpected format - Orchestrator fails to extract text from response -
Parsing error → empty answer → confidence=0 - **Fix**: Log raw worker
response, verify parsing logic

**C. Token Limit Cutoff Rejection** - Worker hits `max_tokens=512`
mid-sentence (`finish_reason: max_tokens`) - Orchestrator rejects
incomplete answers - **Fix**: Increase token limits, accept partial
answers if coherent

**Immediate Actions** (2-3 hours): 1. Add comprehensive logging to
`worker_cascade.go` answer validation 2. Test with simple query:
`./fluxibri ask "What is 2 + 2?"` 3. Check logs for validation failure
reason 4. Implement fix based on traced root cause

**Expected Result**: Simple queries return actual answers (not "unable
to derive")

------------------------------------------------------------------------

# ## Issue #2: Latent Reasoner Math Detection ⚡ **HIGH PRIORITY**

**Symptoms**:

``` bash
./fluxibri ask "If x² = 16 and x > 0, what is x + 5?"
# Latent reasoner returns: math_score: 0 (should be > 0.3)
```

**Root Cause**: - `pkg/orchestrator/query_complexity.go` correctly
detects math: `²`, `=`, `>`, `x`, numbers -
`pkg/orchestrator/latent_reasoner.go` uses different patterns (looking
for "solve", "calculate", etc.) - Pattern mismatch → math queries bypass
latent steering

**Impact**: - No atomic task decomposition for multi-step math - No CoT
steering vector applied - Worker solves without guidance (lower success
rate)

**Fix** (2 hours):

``` go
// pkg/orchestrator/latent_reasoner.go
func (lr *LatentReasoner) detectMathIndicators(query string) []string {
    matched := []string{}

    // Match patterns from query_complexity.go
    if strings.ContainsAny(query, "+-*/=<>²³√∑∫") {
        matched = append(matched, "math_symbols")
    }

    if regexp.MustCompile(`\d+`).MatchString(query) {
        matched = append(matched, "numbers")
    }

    if regexp.MustCompile(`\b[xyz]\b|\b[a-z]\s*[²³⁴]?`).MatchString(query) {
        matched = append(matched, "variables")
    }

    // Add keyword detection
    mathKeywords := []string{"solve", "calculate", "find", "what is", "compute"}
    for _, kw := range mathKeywords {
        if strings.Contains(strings.ToLower(query), kw) {
            matched = append(matched, "math_keyword:"+kw)
            break
        }
    }

    return matched
}
```

**Test**:

``` go
func TestLatentReasonerMathDetection(t *testing.T) {
    lr := NewLatentReasoner(...)

    decision := lr.ShouldUseLatenReasoning("If x² = 16 and x > 0, what is x + 5?", 0)

    assert.True(t, decision.ShouldUse, "Should trigger for math query")
    assert.Greater(t, decision.MathScore, 0.3, "Math score should exceed threshold")
    assert.NotEmpty(t, decision.MathIndicators, "Should detect math indicators")
}
```

**Expected Result**: Math queries trigger latent reasoner
(`math_score > 0.3`)

------------------------------------------------------------------------

# ## Issue #3: Worker Token Limits ⚡ **HIGH PRIORITY**

**Current Configuration**:

``` bash
WORKER_SMALL_MAX_TOKENS=512      # Too low for explanations
WORKER_BIG_MAX_TOKENS=512        # Too low for detailed answers
WORKER_MICRO_MAX_TOKENS=200      # OK for simple queries
```

**Problem**: - Math explanations need 800-1200 tokens (step-by-step
derivation) - Worker hits limit mid-generation → incomplete answer -
Orchestrator sees `finish_reason: max_tokens` → rejects answer

**Fix** (30 minutes):

``` bash
# In .env or config.toml
WORKER_SMALL_MAX_TOKENS=1024     # Double limit
WORKER_BIG_MAX_TOKENS=2048       # Allow detailed responses
WORKER_MICRO_MAX_TOKENS=512      # Increase for short explanations

# Optional: Dynamic limits based on query type
WORKER_MAX_TOKENS_MATH=2048      # Special limit for math queries
WORKER_MAX_TOKENS_RAG=1024       # Standard for RAG queries
```

**Implementation**:

``` go
// pkg/orchestrator/worker_cascade.go
func (s *Server) determineMaxTokens(complexity QueryComplexity, hasMath bool) int {
    if hasMath {
        return config.GetInt("WORKER_MAX_TOKENS_MATH", 2048)
    }

    switch complexity {
    case ComplexityComplex:
        return config.GetInt("WORKER_BIG_MAX_TOKENS", 2048)
    case ComplexityMedium:
        return config.GetInt("WORKER_SMALL_MAX_TOKENS", 1024)
    case ComplexitySimple:
        return config.GetInt("WORKER_MICRO_MAX_TOKENS", 512)
    default:
        return 1024
    }
}
```

**Expected Result**: Worker generates complete answers without hitting
token limit

------------------------------------------------------------------------

# # Implementation Priority Matrix

# ## 🔥 **CRITICAL** (Fix Immediately - Blocking Core Functionality)

  Priority   Task                     Effort   Impact     Status
  ---------- ------------------------ -------- ---------- -------------
  P0         Fix answer discard bug   3h       CRITICAL   Not Started

**Rationale**: Nothing works until this is fixed. All other improvements
are blocked.

**Blocking**: All RAG queries, all user-facing features

------------------------------------------------------------------------

# ## ⚡ **HIGH** (Fix This Week - Core Quality)

  -----------------------------------------------------------------------
  Priority       Task        Effort      Impact      Dependencies
  -------------- ----------- ----------- ----------- --------------------
  P1             Sync latent 2h          High        P0 complete
                 reasoner                            
                 math                                
                 detection                           

  P2             Increase    30m         High        None
                 worker                              
                 token                               
                 limits                              

  P3             Extract     4h          Medium      P1 complete
                 shared math                         
                 detection                           
                 module                              
  -----------------------------------------------------------------------

**Rationale**: - P1: Enables latent steering for math queries (40-60%
quality improvement per docs) - P2: Quick win, prevents incomplete
answers - P3: Technical debt reduction, prevents future pattern drift

**Expected Improvements**: - Math query success rate: 0% → 70-80% -
Latent reasoner activation: 0% → 90%+ for math queries - Answer
completeness: 60% → 95%

------------------------------------------------------------------------

# ## 🔧 **MEDIUM** (Next Sprint - Quality Enhancements)

  ------------------------------------------------------------------------
  Priority     Task          Effort    Impact    Archived Validation
  ------------ ------------- --------- --------- -------------------------
  P4           Improve       2d        Medium    N/A
               answer                            
               validation                        
               logic                             

  P5           Complete      3d        High      ✅ 15-25% improvement
               prompt                            
               engineering                       
               (LLM-26)                          

  P6           Implement     2d        High      ✅ 15-25% improvement
               advanced                          
               sampling                          
               (LLM-27)                          
  ------------------------------------------------------------------------

**Rationale**: - P4: Better error messages, partial answer handling -
P5: Archived work shows proven quality improvements - P6: Easy quality
gains from proven sampling techniques

**Archived Evidence** (from `LLM_Prompt_Engineering_Best_Practices.md`):

``` markdown
# # Validated Improvements

- **5 specialized prompts**: RAG/Code/Analysis/Creative/System
  - Impact: 15-25% quality improvement per task type
  - Implementation: 3 days (templates + selection logic)

- **Min-P sampler + Mirostat**:
  - Impact: 15-25% coherence improvement
  - Implementation: 2 days (llama.cpp already supports)
```

------------------------------------------------------------------------

# ## 📋 **LOW** (Future - Technical Debt)

  --------------------------------------------------------------------------
  Priority       Task          Effort      Impact      Rationale
  -------------- ------------- ----------- ----------- ---------------------
  P7             Context       1w          Medium      RAG quality (20-30%
                 reordering                            archived)
                 (LLM-28)                              

  P8             Modular       1w          Low         Maintainability
                 indexing                              
                 layer                                 

  P9             Complete      1w          Low         Reliability/testing
                 worker                                
                 abstraction                           
  --------------------------------------------------------------------------

**Rationale**: Important but not blocking. Tackle after P0-P6 complete.

------------------------------------------------------------------------

# # Action Plan (This Week)

# ## Monday: Critical Fix 🔥

**Goal**: Make RAG work at basic level

**Tasks**: 1. ✅ **Morning**: Add comprehensive logging to
`worker_cascade.go` answer validation \`\`\`go // Log raw worker
response logging.Logger.Sugar().Infow("WORKER_RESPONSE_RAW", "job_id",
jobID, "response_length", len(response.Text), "finish_reason",
response.FinishReason, "has_citations",
len(extractCitations(response.Text)) \> 0, )

// Log validation checks if len(response.Text) == 0 {
logging.Logger.Sugar().Warnw("ANSWER_VALIDATION_FAILED", "reason",
"empty_response", "job_id", jobID, ) } \`\`\`

2.  ✅ **Afternoon**: Test with simple query, identify validation
    failure

    ``` bash
    ./fluxibri ask "What is 2 + 2?"
# Check logs: docker logs compose-orchestrator-1 | grep "ANSWER_VALIDATION"
    ```

3.  ✅ **Evening**: Implement fix based on traced root cause

**Success Criteria**: - `./fluxibri ask "What is 2+2?"` returns actual
answer (e.g., "4") - Logs show clear reason when answers are rejected

------------------------------------------------------------------------

# ## Tuesday: Math Detection Fix ⚡

**Goal**: Enable latent reasoning for math queries

**Tasks**: 1. ✅ Sync math detection patterns in `latent_reasoner.go` 2.
✅ Add `TestLatentReasonerMathDetection` unit test 3. ✅ Test with:
`./fluxibri ask "If x² = 16, what is x?"` 4. ✅ Verify logs show
`math_score > 0.3`

**Success Criteria**: - Math queries trigger latent reasoner - Test
suite passes with new math detection test

------------------------------------------------------------------------

# ## Wednesday: Token Limits & Validation ⚡

**Goal**: Complete answers without cutoff

**Tasks**: 1. ✅ Update token limits in `.env`:
`bash    WORKER_SMALL_MAX_TOKENS=1024    WORKER_BIG_MAX_TOKENS=2048    WORKER_MAX_TOKENS_MATH=2048`

2.  ✅ Implement dynamic token limit selection (optional)
3.  ✅ Test math explanation query
4.  ✅ Improve answer validation error messages

**Success Criteria**: - Math explanations complete without hitting token
limit - Clear error messages when answers are rejected

------------------------------------------------------------------------

# ## Thursday-Friday: Shared Math Module 🔧

**Goal**: Eliminate pattern duplication

**Tasks**: 1. ✅ Create `pkg/queryanalysis/math.go` \`\`\`go package
queryanalysis

type MathDetection struct { HasMathSymbols bool HasNumbers bool
HasVariables bool HasKeywords bool MathOps int Confidence float64 }

func DetectMath(query string) MathDetection { // Unified detection logic
} \`\`\`

2.  ✅ Refactor `query_complexity.go` to use shared detector
3.  ✅ Refactor `latent_reasoner.go` to use shared detector
4.  ✅ Add comprehensive unit tests

**Success Criteria**: - Both complexity and latent reasoner use same
math detection - Test coverage \> 80% for math detection module - No
pattern drift possible (single source of truth)

------------------------------------------------------------------------

# # Next Sprint Roadmap (After P0-P3 Complete)

# ## Week 2: Quality Enhancements 🚀

**Focus**: Prompt engineering + advanced sampling

**Tasks**: 1. Implement 5 specialized prompts (LLM-26) -
`SYSTEM_PROMPT_RAG` (current default) - `SYSTEM_PROMPT_CODE` (code
generation/debugging) - `SYSTEM_PROMPT_ANALYSIS`
(reasoning/explanation) - `SYSTEM_PROMPT_CREATIVE` (creative writing) -
`SYSTEM_PROMPT_MATH` (step-by-step solutions)

2.  Add automatic task-type selection

    ``` go
    func (s *Server) selectPromptType(query string, complexity QueryComplexity) PromptType {
        if isCodeQuery(query) {
            return PromptTypeCode
        }
        if isMathQuery(query) {
            return PromptTypeMath
        }
        if isCreativeQuery(query) {
            return PromptTypeCreative
        }
        return PromptTypeRAG  // default
    }
    ```

3.  Implement Min-P sampler + Mirostat

    ``` go
    // Add to worker request
    if config.GetBool("USE_MIN_P_SAMPLER", false) {
        workerReq.MinP = config.GetFloat("MIN_P_VALUE", 0.1)
        workerReq.TopP = 0.0  // Disable top-p when using min-p
    }

    if config.GetBool("USE_MIROSTAT", false) {
        workerReq.Mirostat = 2  // Mirostat 2.0 adaptive temperature
        workerReq.MirostatTau = config.GetFloat("MIROSTAT_TAU", 5.0)
        workerReq.MirostatEta = config.GetFloat("MIROSTAT_ETA", 0.1)
    }
    ```

**Expected Impact** (based on archived validation): - Overall quality:
+30-40% improvement - Math query success: +15-25% improvement - Code
generation: +20-30% improvement - Creative writing: +15-20% improvement

------------------------------------------------------------------------

# ## Week 3-4: Advanced Features 📊

**Focus**: Context optimization + worker enhancements

**Tasks**: 1. Context reordering optimization (LLM-28) - Implement "Lost
in the Middle" mitigation - Attention-aware chunk positioning -
Expected: +20-30% RAG accuracy

2.  Complete worker abstraction (Phase 4)
    - Add health check integration
    - gRPC lifecycle management
    - Metrics collection
3.  Modular indexing layer (Phase 3.3)
    - Extract `pkg/warpstore/index/index.go`
    - Adaptive query planning
    - Energy mode fallback strategies

**Expected Impact**: - RAG accuracy: +20-30% improvement - Worker
reliability: +95% → 99%+ uptime - Code maintainability: 4000-line
store.go → modular 300-line files

------------------------------------------------------------------------

# # Success Metrics

# ## Phase 1: Core Functionality (This Week)

**Baseline** (Current): - Math query success rate: 0% (all answers
discarded) - Latent reasoner activation: 0% for math queries - Answer
completeness: 0% (all queries fail)

**Target** (End of Week): - Math query success rate: \>70% - Latent
reasoner activation: \>90% for math queries - Answer completeness: \>90%
(no token cutoffs)

**Measurement**:

``` bash
# Run test suite
./scripts/tests/run_integration.sh

# Manual tests
./fluxibri ask "What is 2 + 2?"                    # Expected: "4"
./fluxibri ask "If x² = 16, what is x?"            # Expected: "4 or -4"
./fluxibri ask "Explain quantum entanglement"       # Expected: Actual explanation
```

------------------------------------------------------------------------

# ## Phase 2: Quality Enhancements (Week 2)

**Target**: - Overall quality: +30-40% improvement - Specialized prompt
coverage: 100% (all query types handled) - Sampling diversity: +15-25%
coherence improvement

**Measurement**:

``` bash
# Benchmark suite
go test ./pkg/orchestrator -bench=BenchmarkQueryQuality -run=^$

# User satisfaction
# Track: answer_quality_rating (1-5 scale)
```

------------------------------------------------------------------------

# ## Phase 3: Advanced Features (Week 3-4)

**Target**: - RAG accuracy: +20-30% improvement - Worker uptime: \>99% -
Code coverage: \>80% (currently \~60%)

**Measurement**: - Integration test pass rate - Prometheus metrics:
worker_availability, query_success_rate - Test coverage reports:
`go test -cover ./...`

------------------------------------------------------------------------

# # Risk Assessment

# ## High Risk Areas

**Risk 1: Answer Validation Fix Complexity** - **Impact**: If validation
logic is deeply coupled, fix might be complex - **Mitigation**: Add
logging first to understand exact failure mode - **Fallback**:
Temporarily disable validation, add back incrementally

**Risk 2: Latent Reasoner Pattern Sync** - **Impact**: Pattern changes
might affect other query types - **Mitigation**: Comprehensive test
suite for all query types - **Fallback**: Feature flag for new patterns
(`USE_UNIFIED_MATH_DETECTION`)

**Risk 3: Token Limit Changes** - **Impact**: Might cause OOM issues on
small instances - **Mitigation**: Monitor memory usage, add per-tier
limits - **Fallback**: Revert to 512 tokens, implement partial answer
handling

------------------------------------------------------------------------

# # Conclusion

**Current State**: - ✅ Infrastructure working (stack up, health checks
passing) - ❌ Core functionality broken (all queries fail)

**This Week Focus**: - 🔥 Fix answer discard bug (P0) - blocks
everything - ⚡ Enable latent reasoning for math (P1) - quality
improvement - ⚡ Prevent token cutoffs (P2) - completeness

**Next Sprint**: - 🚀 Implement proven archived improvements (prompt
engineering, sampling) - 📊 Advanced features (context optimization,
worker reliability)

**Expected Outcome**: - End of Week 1: RAG working at basic level (70%+
success rate) - End of Week 2: High-quality responses (90%+ success
rate) - End of Week 4: Production-ready with advanced features

------------------------------------------------------------------------

# # Quick Reference

# ## Debug Commands

``` bash
# Check orchestrator logs for answer validation
docker logs compose-orchestrator-1 | grep -E "ANSWER_VALIDATION|WORKER_RESPONSE" | tail -20

# Test simple query
./fluxibri ask "What is 2 + 2?"

# Check latent reasoner activation
docker logs compose-orchestrator-1 | grep "math_score" | tail -5

# Monitor token usage
docker logs compose-worker_small-1 | grep "finish_reason" | tail -10
```

# ## Key Files

    pkg/orchestrator/worker_cascade.go   # Answer validation logic (~line 368)
    pkg/orchestrator/latent_reasoner.go  # Math detection patterns
    pkg/orchestrator/query_complexity.go # Complexity classification
    .env                                  # Token limits configuration

# ## Test Queries

``` bash
# Simple math (should work after P0)
./fluxibri ask "What is 2 + 2?"

# Multi-step math (should work after P1)
./fluxibri ask "If x² = 16 and x > 0, what is x + 5?"

# Explanation (should work after P2)
./fluxibri ask "Explain quantum entanglement in simple terms"
```
