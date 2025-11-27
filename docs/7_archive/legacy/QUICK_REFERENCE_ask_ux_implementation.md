# Ask Command UX - Quick Reference Guide

**Status**: Research Phase Complete ✅ \| Implementation Ready 🚀
**Date**: October 20, 2025 **Decision**: Option A (Unified QueryMetadata
System) - **APPROVED**

------------------------------------------------------------------------

# # 📚 Documentation Map

# ## For Understanding the Problem

-   **Read**: `RESEARCH_PHASE_COMPLETE.md` (this summary, \~300 lines)
-   **Details**: Problem is two broken systems (QueryComplexity +
    archived QueryType)
-   **Impact**: Definitions truncate at 150 tokens instead of 512

# ## For Implementation Details

-   **Read**:
    `docs/technical/guides/Ask_UX_Implementation_Delta_Analysis.md`
    (600+ lines)
-   **Contents**: Current state, target state, migration path,
    integration points
-   **Use**: When implementing query_metadata.go, server.go,
    worker_cascade.go changes

# ## For User Experience

-   **Read**: `docs/technical/guides/Ask_UX_User_Experience_Flows.md`
    (900+ lines)
-   **Contents**: 10 user scenarios, edge cases, success metrics,
    before/after examples
-   **Use**: When testing, writing integration tests, validating UX

# ## For Architecture Overview

-   **Read**:
    `docs/technical/diagrams/ask_ux_architecture_comparison.txt` (400+
    lines)
-   **Contents**: Visual diagrams, data flow, research foundation,
    decision matrix
-   **Use**: When explaining design to stakeholders, code review prep

# ## For Executive Summary

-   **Read**: `SUMMARY_ask_ux_dry_solution.md` (one-page)
-   **Contents**: Problem, solution, impact, research table,
    implementation checklist
-   **Use**: Quick overview, stakeholder briefing, decision
    justification

------------------------------------------------------------------------

# # 🎯 The Core Problem (Simple Explanation)

**What users see**:

``` bash
./fluxibri ask "What is quantum physics?"
# Answer: "Quantum physics is the branch of physics that deals with the
# behavior of matter and energy at the macroscop" [TRUNCATED] ❌
```

**Why it happens**: 1. System has TWO separate analysis systems
(QueryComplexity + QueryType) 2. QueryType is archived, but server.go
still tries to call it 3. Code defaults to 150 tokens when QueryType
functions don't exist 4. Definitions need 512 tokens for 2-4 paragraphs,
but only get 150

**How we fix it**: 1. Create unified QueryMetadata system 2. Single
AnalyzeQuery() function returns complete metadata 3. Allocate 512 tokens
for definitions (not 150) 4. Add keyword intelligence (explain→1024,
comprehensive→2048, briefly→256)

------------------------------------------------------------------------

# # 🚀 Implementation Checklist

# ## Phase 1: QueryMetadata Core (Day 1, 6-8 hours)

-   [ ] Create `pkg/orchestrator/query_metadata.go`
-   [ ] Copy QueryType enum
    (Math/Code/Factual/Definition/Reasoning/Creative)
-   [ ] Copy SamplingParams struct (Temperature, MinP, TopK, etc.)
-   [ ] Define QueryMetadata struct (20 fields)
-   [ ] Implement AnalyzeQuery() function
-   [ ] Implement classifyQueryType() (pattern matching)
-   [ ] Implement adjustMaxTokensWithKeywords() (explain, comprehensive,
    briefly)
-   [ ] Implement client override methods (WithMaxTokens,
    WithFastPreset, etc.)
-   [ ] Implement ToSamplingParams() conversion
-   [ ] Verify compilation: `go build ./pkg/orchestrator/...`

# ## Phase 2: Orchestrator Integration (Day 2, 2-3 hours)

-   [ ] Update `pkg/orchestrator/server.go` line 653-664 (replace broken
    Phase 1)
-   [ ] Replace with: `metadata := AnalyzeQuery(rawQuery, contextCount)`
-   [ ] Simplify lines 667-708 (client overrides with metadata methods)
-   [ ] Update executeWorkerCascade() call line 828 (pass metadata)
-   [ ] Update executeWorkerCascade() call line 1250 (pass metadata)
-   [ ] Update logging statements (use metadata fields)
-   [ ] Verify compilation: `go build ./pkg/orchestrator/...`

# ## Phase 3: Cascade Refactor (Day 2-3, 3-4 hours)

-   [ ] Update `pkg/orchestrator/worker_cascade.go` signature
-   [ ] Change: 14 parameters → 8 parameters (add metadata, remove 6
    params)
-   [ ] Extract values from metadata at function start
-   [ ] Update all references to use metadata fields
-   [ ] Update metrics collection (log metadata)
-   [ ] Verify compilation: `go build ./pkg/orchestrator/...`

# ## Phase 4: Testing & Validation (Day 3-4, 4-6 hours)

-   [ ] Create `pkg/orchestrator/query_metadata_test.go`
-   [ ] Write TestAnalyzeQuery (all 6 query types)
-   [ ] Write TestKeywordAdjustments (explain, comprehensive, briefly)
-   [ ] Write TestModePresets (fast, auto, comprehensive, expert)
-   [ ] Write TestClientOverrides (--max-tokens, --mode)
-   [ ] Update existing server_test.go tests
-   [ ] Run: `make test` (verify 80%+ coverage)
-   [ ] Rebuild: `./scripts/quickstart.sh`
-   [ ] Test: `./fluxibri ask "What is quantum physics?"` (no
    truncation)
-   [ ] Test: `./fluxibri ask "Explain quantum physics"` (1024 tokens)
-   [ ] Test: `./fluxibri ask "Comprehensive explanation"` (2048 tokens)
-   [ ] Test: `./fluxibri ask "Briefly explain"` (256 tokens)
-   [ ] Test: `./fluxibri ask "..." --mode fast` (150 tokens)
-   [ ] Test: `./fluxibri ask "..." --mode comprehensive` (1024 tokens)
-   [ ] Test: `./fluxibri ask "..." --mode expert` (2048 tokens)
-   [ ] Test: `./fluxibri ask "..." --max-tokens 3000` (3000 tokens)
-   [ ] Update CHANGELOG.md (unified QueryMetadata entry)

------------------------------------------------------------------------

# # 📊 Before/After Comparison

# ## Code Structure

**Before** (BROKEN):

``` go
queryType := ClassifyQuery(rawQuery)  // ❌ DOESN'T EXIST
complexity := evaluateQueryComplexity(rawQuery, contextCount)
samplingParams := queryType.GetOptimalSampling()  // ❌ BREAKS
maxTokens := queryType.GetMaxTokens()  // ❌ BREAKS
maxTokens = AdjustMaxTokensForComplexity(rawQuery, maxTokens)  // ❌ DOESN'T EXIST

cascadeRes, err := s.executeWorkerCascade(
    ctx, sessionID, jobID, preparedQuery, promptText,
    complexity,          // Partial metadata
    backend, clientID, adapters,
    latentAdvice, hints,
    queryType.String(),  // ❌ BROKEN
    systemPromptSuffix,  // ❌ BROKEN
    maxTokens,           // Scattered
    samplingParams,      // Scattered
) // 14 parameters total
```

**After** (UNIFIED):

``` go
metadata := AnalyzeQuery(rawQuery, contextCount)  // ✅ ONE CALL

// Apply client overrides
if clientMaxTokens > 0 {
    metadata = metadata.WithMaxTokens(clientMaxTokens)
} else if clientMode == "fast" {
    metadata = metadata.WithFastPreset()
}

cascadeRes, err := s.executeWorkerCascade(
    ctx, sessionID, jobID, preparedQuery, promptText,
    metadata,  // ✅ Complete metadata in one
    backend, clientID, adapters,
    latentAdvice, hints,
) // 8 parameters total (43% reduction)
```

# ## User Experience

**Before**:

``` bash
./fluxibri ask "What is quantum physics?"
# Output: "...at the macroscop" [TRUNCATED at 150 tokens] ❌
```

**After**:

``` bash
./fluxibri ask "What is quantum physics?"
# Output: [Full 512-token explanation, 2-4 paragraphs] ✅

./fluxibri ask "Explain quantum physics"
# Output: [1024 tokens (2x keyword)] ✅

./fluxibri ask "Comprehensive explanation"
# Output: [2048 tokens (4x keyword)] ✅

./fluxibri ask "Briefly explain"
# Output: [256 tokens (0.5x keyword)] ✅

./fluxibri ask "..." --mode fast
# Output: [150 tokens, temp=0.2] ✅

./fluxibri ask "..." --mode comprehensive
# Output: [1024 tokens, temp=0.5] ✅

./fluxibri ask "..." --max-tokens 3000
# Output: [Exactly 3000 tokens] ✅
```

------------------------------------------------------------------------

# # 🔬 Research Foundation

1.  **FrugalGPT** (Chen et al. 2023, arXiv:2305.05176)
    - Cascade routing, complexity tiers, confidence thresholds
2.  **Orca 2** (Microsoft 2023, arXiv:2311.11045)
    - Task-specific prompts, MaxTokens recommendations
3.  **RouteLLM** (Xia et al. 2024, arXiv:2406.18665)
    - Hybrid approach (keywords + classifier)
4.  **Self-Consistency** (Wang et al. 2022, arXiv:2203.11171)
    - Format compliance, task-aware scoring
5.  **Semantic Uncertainty** (Kuhn et al. 2023, arXiv:2302.09664)
    - Future: cascade escalation decisions

------------------------------------------------------------------------

# # ✅ Success Criteria (How to Verify)

# ## Compilation Test

``` bash
go build ./pkg/orchestrator/...
# Should succeed with NO errors
```

# ## Unit Test Coverage

``` bash
make test
# Should show 80%+ coverage for query_metadata.go
```

# ## Integration Tests (10 Queries)

``` bash
# Test 1: Simple definition (512 tokens)
./fluxibri ask "What is quantum physics?"

# Test 2: Explain keyword (1024 tokens)
./fluxibri ask "Explain quantum physics"

# Test 3: Comprehensive keyword (2048 tokens)
./fluxibri ask "Comprehensive explanation of quantum physics"

# Test 4: Briefly keyword (256 tokens)
./fluxibri ask "Briefly explain quantum physics"

# Test 5: Fast mode (150 tokens)
./fluxibri ask "What is quantum physics?" --mode fast

# Test 6: Comprehensive mode (1024 tokens)
./fluxibri ask "What is quantum physics?" --mode comprehensive

# Test 7: Expert mode (2048 tokens)
./fluxibri ask "What is quantum physics?" --mode expert

# Test 8: Explicit override (3000 tokens)
./fluxibri ask "What is quantum physics?" --max-tokens 3000

# Test 9: Math query (7 tokens)
./fluxibri ask "What is 2+2?"

# Test 10: Reasoning query (768 tokens)
./fluxibri ask "Why is the sky blue?"
```

# ## Expected Results

-   ✅ NO truncation mid-sentence
-   ✅ Appropriate token counts (512 for definitions, not 150)
-   ✅ Keyword multipliers work (2x, 4x, 0.5x)
-   ✅ Mode presets work (fast/comprehensive/expert)
-   ✅ Explicit overrides work (--max-tokens)
-   ✅ Streaming completes naturally

------------------------------------------------------------------------

# # 🚨 Common Pitfalls to Avoid

1.  **Don't modify archived file**: Work only on NEW query_metadata.go
2.  **Don't break existing tests**: Update function signatures carefully
3.  **Don't skip edge cases**: Test empty query, invalid mode, invalid
    max-tokens
4.  **Don't forget backward compatibility**: Existing queries must still
    work
5.  **Don't hardcode values**: Use const for MaxTokens, Temperature
    values
6.  **Don't skip documentation**: Add comprehensive code comments
7.  **Don't skip CHANGELOG.md**: Document the unified QueryMetadata
    change

------------------------------------------------------------------------

# # 📁 Files to Create/Modify

# ## CREATE (New Files)

-   `pkg/orchestrator/query_metadata.go` (\~500 lines)
-   `pkg/orchestrator/query_metadata_test.go` (\~400 lines)

# ## MODIFY (Existing Files)

-   `pkg/orchestrator/server.go` (lines 653-708, line 828, line 1250)
-   `pkg/orchestrator/worker_cascade.go` (function signature, line 60)
-   `CHANGELOG.md` (add unified QueryMetadata entry)

# ## READ (Reference)

-   `docs/archive/query_classifier.go` (copy QueryType, SamplingParams)
-   `pkg/orchestrator/query_complexity.go` (reuse
    evaluateQueryComplexity)

------------------------------------------------------------------------

# # 🎯 First Steps (Start Here)

``` bash
# 1. Create the new file
touch pkg/orchestrator/query_metadata.go

# 2. Add package declaration
echo 'package orchestrator' > pkg/orchestrator/query_metadata.go

# 3. Open in editor and start with QueryType enum
# Copy from: docs/archive/query_classifier.go lines 35-65

# 4. Add SamplingParams struct
# Copy from: docs/archive/query_classifier.go lines 278-288

# 5. Define QueryMetadata struct
# See: Ask_UX_Implementation_Delta_Analysis.md for full spec

# 6. Verify it compiles
go build ./pkg/orchestrator/...
```

**First Checkpoint**: File compiles, enums/structs defined ✅

------------------------------------------------------------------------

# # 💡 Key Implementation Notes

# ## QueryMetadata Struct (20 Fields)

``` go
type QueryMetadata struct {
    // Classification
    Type       QueryType       // Math/Code/Factual/Definition/Reasoning/Creative
    Complexity QueryComplexity // Simple/Medium/Complex

    // Routing
    WorkerTier           string  // "micro"/"small"/"big"
    ConfidenceThreshold  float64 // 0.7/0.75/0.85
    TimeoutSeconds       int     // 15/30/60

    // Generation
    MaxTokens           int     // 7-4096
    Temperature         float32 // 0.0-0.9
    MinP                float32 // Min-P sampling
    TopK                int     // Top-K (disabled when MinP active)
    TopP                float32 // Top-P (disabled when MinP active)
    RepeatPenalty       float32 // Repetition penalty
    FrequencyPenalty    float32 // Frequency penalty
    PresencePenalty     float32 // Presence penalty

    // Task-Specific
    SystemPromptSuffix  string  // Task-specific instruction
    ShouldUseCoT        bool    // Enable Chain-of-Thought
    ShouldUseWebResearch bool   // Enable web research (future)

    // Metadata
    KeywordMultiplier   float64  // 2x, 4x, 0.5x
    DetectedKeywords    []string // ["explain", "comprehensive"]
}
```

# ## AnalyzeQuery() Function Flow

``` go
func AnalyzeQuery(query string, contextCount int) QueryMetadata {
    // 1. Classify query type (Math/Code/Factual/etc.)
    queryType := classifyQueryType(query)

    // 2. Evaluate complexity (Simple/Medium/Complex)
    complexity := evaluateQueryComplexityInternal(query, contextCount)

    // 3. Get base sampling parameters
    samplingParams := queryType.GetOptimalSampling()

    // 4. Adjust MaxTokens for keywords
    baseMaxTokens := samplingParams.MaxTokens
    adjustedMaxTokens, multiplier, keywords := adjustMaxTokensWithKeywords(query, baseMaxTokens)

    // 5. Assemble metadata
    return QueryMetadata{
        Type:                 queryType,
        Complexity:           complexity,
        WorkerTier:           complexity.WorkerTier(),
        MaxTokens:            adjustedMaxTokens,
        Temperature:          samplingParams.Temperature,
        // ... (all fields)
    }
}
```

------------------------------------------------------------------------

# # 📞 Need Help?

**For technical questions**: - Read:
`docs/technical/guides/Ask_UX_Implementation_Delta_Analysis.md` -
Reference: Implementation delta, integration points, code examples

**For UX validation**: - Read:
`docs/technical/guides/Ask_UX_User_Experience_Flows.md` - Reference: 10
user scenarios, expected behavior, edge cases

**For architecture overview**: - Read:
`docs/technical/diagrams/ask_ux_architecture_comparison.txt` -
Reference: Visual diagrams, data flow, research foundation

**For quick reference**: - Read: This file
(`RESEARCH_PHASE_COMPLETE.md`) - Reference: Checklist, before/after,
success criteria

------------------------------------------------------------------------

# # 🎉 Ready to Code!

You've completed the research phase. Time to implement! 🚀

**Say "start implementation" when ready to create query_metadata.go**

------------------------------------------------------------------------

**End of Quick Reference Guide** - October 20, 2025
