# Confidence Scoring Investigation - October 20, 2025

# # Executive Summary

**Problem**: Micro worker generated excellent 2148-character answer to
"what is a poem?" in 59 seconds, but orchestrator rejected it
(confidence 0.60 \< threshold 0.70) and escalated to small tier
unnecessarily.

**Root Cause**: Confidence scoring uses **hardcoded static values per
query type**, not quality-based assessment.

**Impact**: System systematically rejects good answers, wastes compute
resources on unnecessary escalation.

# # Test Case Evidence

# ## Query Details

-   **Query**: "what is a poem?"
-   **Classification**: `QueryTypeDefinition` (correct)
-   **Worker Tier**: micro
-   **Generation Time**: 59 seconds
-   **Answer Length**: 2148 characters (excellent, comprehensive)
-   **User Assessment**: "answer was awesome, why was it rejected?"

# ## Confidence Calculation (Actual Log Output)

    CONFIDENCE_CALCULATION_START: query_type="definition", answer_length=2148
    base_confidence: 0.6
    length_penalty: 1.0
    task_bonus: 1.0
    uncertainty_penalty: 1.0
    final_confidence: 0.6
    calculation_breakdown: "0.60 (base) × 1.00 (length) × 1.00 (uncertainty) = 0.60"

# ## Rejection Decision

    CONFIDENCE_SCORED: confidence=0.6, threshold=0.7, confidence_delta=-0.10
    decision: "escalate"
    CASCADE_REJECTION: "Low confidence, escalating to next tier"
    verbose_reason: "Answer rejected from micro tier:
      • Confidence: 0.60 < threshold 0.70 (gap: 0.10)
      • Answer length: 2148 chars
      • Rejection factors: marginal confidence score
      • Query type: definition
      • Will preserve partial answer for small tier context"

# # Root Cause Analysis

# ## Location

-   **File**: `pkg/orchestrator/worker_cascade.go`
-   **Lines**: 953-1049 (CONFIDENCE_CALCULATION_START →
    CONFIDENCE_CALCULATION_COMPLETE)

# ## Problem: Static Hardcoded Confidence

``` go
// HARDCODED BASE CONFIDENCE PER QUERY TYPE
switch queryType {
case "definition":
    baseConfidence = 0.6  // ⚠️ STATIC, NO QUALITY CHECK
case "factual":
    baseConfidence = 0.7
case "math":
    baseConfidence = 0.8
// ... etc
}

// MULTIPLIERS (mostly 1.0 for good answers)
lengthPenalty := 1.0      // No penalty for 2148 chars
taskBonus := 1.0          // No bonus for structured task
uncertaintyPenalty := 1.0 // No uncertainty detected

// FINAL CALCULATION
finalConfidence = baseConfidence * lengthPenalty * taskBonus * uncertaintyPenalty
// Result: 0.6 * 1.0 * 1.0 * 1.0 = 0.6
```

# ## Why It Fails

1.  **No quality assessment**: Static base confidence per query type,
    ignores answer quality
2.  **Threshold mismatch**: Definition baseline (0.6) always below
    threshold (0.7)
3.  **No LLM-as-judge**: System doesn't evaluate coherence, accuracy,
    completeness
4.  **Type-based discrimination**: "definition" queries systematically
    penalized vs "math" (0.8)

# ## Comparison: Good vs Bad Answer (Same Confidence!)

Both would score 0.6: - ✅ **Good**: 2148-char comprehensive explanation
with examples, structure, clarity - ❌ **Bad**: "A poem is words" (8
chars, nonsense)

**Problem**: Current system treats them identically!

# # Related Issues Discovered

# ## 1. Retrieval Integration Status

-   **Connection**: ✅ SUCCESS

        ✅ Connected to retriever at retriever:9001
        ✅ TLS credentials configured: ServerName=retriever, CA=true, ClientCert=true

-   **Usage**: ⚠️ CONDITIONAL

    - ✅ WORKS: For non-math/code queries (see lines 896-940 in
        server.go)
    - ❌ BYPASSED: For math/code queries (Self-RAG optimization, lines
        752-894)
    - Query "what is a poem?" → definition → **retrieval WAS
        attempted**
    - Evidence: `retrieveDocumentsWithLatent()` called at line 938

# ## 2. Web Research Status

-   **Initialization**: ✅ SUCCESS

        ✅ [WEBRESEARCH_INIT] Initializing SearxNG provider
        searx_endpoint: "http://searxng:8080/search"
        fallbacks: ["https://paulgo.io","https://searx.work","http://localhost:8888"]

-   **Usage**: ⚠️ NOT INTEGRATED in Ask() method

    - Web research code exists in `pkg/service/service.go`
    - No call to web research in orchestrator Ask() flow
    - TODO: Integrate for factual queries needing external info

# ## 3. Warp Core Vector Memory

-   **Embedding Generation**: ✅ WORKS (lines 896-935)

        ✅ [QUERY_EMBEDDING] Query embedding computed successfully
        embedding_dims: 768 (typical for embedders)

-   **Vector Memory Retrieval**: ✅ CALLED (line 938)

    ``` go
    docs, _, _, err := s.retrieveDocumentsWithLatent(ctx, preparedQuery, config.CTXTopK(), true, queryEmbeds32)
    ```

-   **Status**: ✅ FUNCTIONAL (contrary to user assumption)

    - Retrieval IS integrated for non-math/code queries
    - May have returned empty docs (check logs for doc_count)

# # Solutions (Priority Order)

# ## Option A: Quick Fix - Adjust Thresholds (1 hour)

**Pros**: - Fast implementation - Immediate relief for definition
queries - No architecture changes

**Cons**: - Band-aid fix, doesn't solve root cause - Still no quality
assessment - May cause false positives for bad answers

**Implementation**:

``` go
// pkg/orchestrator/worker_cascade.go:953-1049

// BEFORE (rigid thresholds)
thresholds := map[string]float64{
    "definition": 0.70,  // Too strict
    "factual":    0.75,
    "math":       0.65,
}

// AFTER (lenient thresholds)
thresholds := map[string]float64{
    "definition": 0.55,  // Allow comprehensive answers
    "factual":    0.65,  // Slightly relaxed
    "math":       0.60,  // Math can be direct
}
```

# ## Option B: Heuristic Quality Assessment (4-6 hours)

**Pros**: - Actually evaluates answer quality - No LLM call overhead -
Research-backed metrics

**Cons**: - Heuristics can be gamed - May not catch semantic errors -
Needs tuning for edge cases

**Implementation**:

``` go
func estimateAnswerQuality(answer string, queryType string, queryLength int) float64 {
    baseScore := getBaseConfidence(queryType)

    // Length appropriateness (not too short, not rambling)
    lengthScore := 1.0
    answerLen := len(answer)
    if queryType == "definition" {
        if answerLen < 100 {
            lengthScore = 0.5  // Too brief
        } else if answerLen > 500 && answerLen < 3000 {
            lengthScore = 1.2  // Comprehensive, good
        } else if answerLen > 5000 {
            lengthScore = 0.9  // Maybe rambling
        }
    }

    // Structure indicators (paragraphs, lists, examples)
    structureScore := 1.0
    hasMultipleParagraphs := strings.Count(answer, "\n\n") >= 2
    hasBulletPoints := strings.Contains(answer, "- ") || strings.Contains(answer, "* ")
    hasNumberedList := regexp.MustCompile(`\n\d+\.`).MatchString(answer)

    if hasMultipleParagraphs {
        structureScore += 0.1
    }
    if hasBulletPoints || hasNumberedList {
        structureScore += 0.1
    }

    // Uncertainty markers (penalize hedging)
    uncertaintyPenalty := 1.0
    hedgeWords := []string{"maybe", "perhaps", "I think", "possibly", "I'm not sure"}
    hedgeCount := 0
    for _, word := range hedgeWords {
        hedgeCount += strings.Count(strings.ToLower(answer), word)
    }
    if hedgeCount > 2 {
        uncertaintyPenalty = 0.9  // Mild penalty
    }
    if hedgeCount > 5 {
        uncertaintyPenalty = 0.7  // Strong penalty
    }

    // Question responsiveness (does it address the query?)
    responsivenessScore := 1.0
    // Extract key terms from query
    queryTerms := extractKeyTerms(query)
    termsFound := 0
    for _, term := range queryTerms {
        if strings.Contains(strings.ToLower(answer), strings.ToLower(term)) {
            termsFound++
        }
    }
    if len(queryTerms) > 0 {
        responsivenessScore = 0.8 + (0.4 * float64(termsFound) / float64(len(queryTerms)))
    }

    // FINAL SCORE
    return baseScore * lengthScore * structureScore * uncertaintyPenalty * responsivenessScore
}
```

**Research Basis**: - Length appropriateness: BLEU/ROUGE metrics (Lin,
2004) - Structure indicators: Coherence modeling (Barzilay & Lapata,
2008) - Uncertainty detection: Hedge word analysis (Lakoff, 1973)

# ## Option C: LLM-as-Judge (8-12 hours, BEST)

**Pros**: - True semantic quality assessment - Can evaluate accuracy,
coherence, completeness - Robust to adversarial inputs

**Cons**: - Adds latency (1-3s per evaluation) - Requires additional LLM
call - More complex error handling

**Implementation**:

``` go
func llmJudgeConfidence(ctx context.Context, query string, answer string, queryType string) (float64, error) {
    judgePrompt := fmt.Sprintf(`You are an answer quality evaluator. Rate this answer on a scale of 0.0 to 1.0.

Query: %s
Query Type: %s

Answer:
%s

Evaluation Criteria:
- Accuracy: Does the answer correctly address the query?
- Completeness: Does it cover all aspects of the question?
- Clarity: Is it well-structured and easy to understand?
- Relevance: Does it stay on topic?

Respond with ONLY a number between 0.0 and 1.0 (e.g., 0.85)
Score: `, query, queryType, answer)

    // Call micro worker with minimal tokens (just need a number)
    judgeResp, err := callWorker(ctx, judgePrompt, maxTokens: 10, temperature: 0.1)
    if err != nil {
        return 0.5, fmt.Errorf("LLM judge failed: %w", err)
    }

    // Parse score
    score, err := strconv.ParseFloat(strings.TrimSpace(judgeResp), 64)
    if err != nil || score < 0.0 || score > 1.0 {
        return 0.5, fmt.Errorf("invalid score: %s", judgeResp)
    }

    return score, nil
}
```

**Research Basis**: - LLM-as-judge: "Judging LLM-as-a-Judge" (Zheng et
al., 2023, arXiv:2306.05685) - Self-consistency: "Self-Consistency
Improves Chain of Thought Reasoning" (Wang et al., 2022)

# # Recommendations

# ## Immediate Action (Next 1 hour)

**OPTION A**: Adjust thresholds to be more lenient - Change `definition`
threshold from 0.70 → 0.55 - Change `factual` threshold from 0.75 →
0.65 - Change `math` threshold from 0.65 → 0.60 - **Risk**: May allow
some low-quality answers through - **Benefit**: Stops rejecting good
comprehensive answers

# ## Short-Term (Next 1-2 days)

**OPTION B**: Implement heuristic quality assessment - Add length
appropriateness scoring - Add structure detection (paragraphs, lists,
examples) - Add uncertainty marker detection (hedge words) - Add query
term matching (responsiveness) - **Research-backed**, fast (no LLM call)

# ## Long-Term (Next 1-2 weeks)

**OPTION C**: Implement LLM-as-judge - True semantic quality
assessment - Can catch subtle errors heuristics miss - More robust and
maintainable - **Trade-off**: Adds 1-3s latency per query

# ## Web Research Integration (Parallel Track)

-   Integrate web research call into Ask() method
-   Use for factual queries needing external info
-   Configure when to trigger: query types, keywords, etc.
-   See `pkg/service/service.go` for existing provider code

# # Testing Plan

# ## Test Case 1: Original Regression (Definition Query)

``` bash
./fluxibri ask "what is a poem?"
```

**Expected After Fix**: - ✅ Micro tier answer ACCEPTED (not rejected) -
✅ Confidence: 0.70+ (above threshold) - ✅ No escalation to small
tier - ✅ Total time: \<70s (no cascade delay)

# ## Test Case 2: Short Bad Answer (Quality Detection)

``` bash
./fluxibri ask "what is quantum mechanics?"
# Simulate bad answer: "It's physics" (13 chars)
```

**Expected After Fix**: - ❌ Low confidence: \<0.50 (too brief) - ✅
Correctly rejected and escalated - ✅ Small tier provides comprehensive
answer

# ## Test Case 3: Math Query (Already Works)

``` bash
./fluxibri ask "what is 5 + 3?"
```

**Expected** (no change needed): - ✅ High confidence: 0.80+ (math
baseline) - ✅ Accepted immediately - ✅ Retrieval bypassed (Self-RAG
optimization)

# ## Test Case 4: Comprehensive Creative Answer

``` bash
./fluxibri ask "write a haiku about AI"
```

**Expected After Fix**: - ✅ Creative query type - ✅ Confidence: 0.75+
(quality assessed) - ✅ Accepted if coherent, good structure

# # Verification Commands

``` bash
# Check confidence calculation logs
docker logs compose-orchestrator-1 --tail 100 | grep -E "(CONFIDENCE|reject|escalate)" -i

# Monitor cascade decisions
docker logs compose-orchestrator-1 -f | grep -E "(CASCADE|REJECTION|tier)" -i

# Check retrieval status
docker logs compose-orchestrator-1 --tail 50 | grep -E "(retriev|Warp|embedding)" -i

# Check web research initialization
docker logs compose-orchestrator-1 --tail 50 | grep -E "WEBRESEARCH" -i
```

# # Related Files

# ## Confidence Scoring

-   `pkg/orchestrator/worker_cascade.go:953-1049` - Confidence
    calculation logic
-   `pkg/orchestrator/worker_cascade.go:787-865` - Cascade rejection
    logic

# ## Query Classification

-   `pkg/orchestrator/query_metadata.go` - QueryType enum,
    AnalyzeQuery()
-   `pkg/orchestrator/server.go:596-750` - Query classification in Ask()
    method

# ## Retrieval Integration

-   `pkg/orchestrator/server.go:896-940` - Query embedding generation
-   `pkg/orchestrator/server.go:938` - retrieveDocumentsWithLatent()
    call
-   `pkg/orchestrator/server.go:752-894` - Self-RAG bypass for math/code

# ## Web Research

-   `pkg/service/service.go:148-177` - SearxNG provider initialization
-   TODO: Integrate into server.go Ask() method

# # References

# ## Research Papers

1.  Self-RAG: "Self-Reflective Retrieval-Augmented Generation"
    (arXiv:2310.11511)
2.  LLM-as-judge: "Judging LLM-as-a-Judge" (Zheng et al., 2023,
    arXiv:2306.05685)
3.  BLEU/ROUGE: "ROUGE: A Package for Automatic Evaluation of Summaries"
    (Lin, 2004)
4.  Coherence: "Modeling Local Coherence" (Barzilay & Lapata, 2008)
5.  Hedge detection: "Hedges: A Study in Meaning Criteria" (Lakoff,
    1973) 

# ## AGENTS.md Guidelines

-   Follow canonical quickstart workflow: `./scripts/quickstart.sh` →
    `./fluxibri up`
-   Test with enduser path: `./fluxibri ask "test query"`
-   Update CHANGELOG.md with substantive changes
-   Run `make precommit` before committing

# # Appendix: Full Log Output (Redacted)

    {"level":"info","timestamp":"2025-10-20T11:37:44Z","caller":"orchestrator/worker_cascade.go:953","msg":"🧮 [CONFIDENCE_CALCULATION_START] Starting confidence estimation","query_type":"definition","answer_length":2148,"answer_preview":"Okay, let's explore what a poem is! Since I don't have access to specific documents at this momen..."}

    {"level":"info","timestamp":"2025-10-20T11:37:44Z","caller":"orchestrator/worker_cascade.go:1049","msg":"🧮 [CONFIDENCE_CALCULATION_COMPLETE] Confidence estimation finished","query_type":"definition","base_confidence":0.6,"answer_length":2148,"length_penalty":1,"task_bonus":1,"uncertainty_detected":false,"uncertainty_penalty":1,"final_confidence":0.6,"calculation_breakdown":"0.60 (base) × 1.00 (length) × 1.00 (task) × 1.00 (uncertainty) = 0.60"}

    {"level":"info","timestamp":"2025-10-20T11:37:44Z","caller":"orchestrator/worker_cascade.go:865","msg":"⚠️ [CASCADE_REJECTION] Low confidence, escalating to next tier","current_tier":"micro","next_tier":"small","confidence":0.6,"threshold":0.7,"confidence_gap":0.09999999999999998,"partial_answer_length":2148,"rejection_factors":"marginal confidence score","query_type":"definition","will_preserve_context":true,"verbose_reason":"Answer rejected from micro tier:\n  • Confidence: 0.60 < threshold 0.70 (gap: 0.10)\n  • Answer length: 2148 chars\n  • Rejection factors: marginal confidence score\n  • Query type: definition\n  • Will preserve partial answer for small tier context"}

# # Next Steps

1.  **IMMEDIATE**: Discuss with team which option to pursue (A/B/C)
2.  **QUICK WIN**: Implement Option A (adjust thresholds) as temporary
    relief
3.  **PROPER FIX**: Implement Option B (heuristic quality) or Option C
    (LLM-as-judge)
4.  **PARALLEL**: Integrate web research into Ask() method for factual
    queries
5.  **TEST**: Run comprehensive test suite with 4 test cases above
6.  **DOCUMENT**: Update CHANGELOG.md with confidence scoring
    improvements

------------------------------------------------------------------------

**User Feedback**: "answer was awesome, why was it rejected?"

**Our Response**: System used static confidence scores (0.6 for
definitions) instead of assessing actual answer quality. We're fixing it
with quality-based evaluation. 🚀
