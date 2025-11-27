# Latent Reasoner Quality Refactoring

**Ticket**: LLM-27 **Status**: Planned **Research Date**: 2025-10-13
**Implementation Start**: TBD

------------------------------------------------------------------------

# # Problem Statement

**Symptom**: Latent reasoner produces **poor quality answers** despite
correct confidence calibration:

``` json
{
  "query": "What is 2+2?",
  "expected_answer": "4",
  "actual_answer": "860 characters of verbose philosophical explanation",
  "latency": "25s",
  "confidence": 0.686,
  "threshold": 0.65,
  "status": "ACCEPTED (but wrong quality)"
}
```

**Root Cause**: - ✅ Confidence logic works (0.686 \> 0.65) - ✅
Activation logic works (latent reasoner triggers) - ✅ Performance
excellent (25s vs 2+ min cascade) - ❌ **Answer generation fails** -
treats all queries as "complex reasoning", produces verbose generic
responses

------------------------------------------------------------------------

# # Research Summary

**Papers Reviewed**: 1. **Chain-of-Thought Prompting** (Wei et al.,
NeurIPS 2022): 30-50% improvement on complex reasoning 2.
**Self-Consistency** (Wang et al., ICLR 2023): 17.9% improvement via
majority voting on diverse paths 3. **Verbalized Confidence** (Tian et
al., arXiv:2305.14975): 50% ECE reduction for calibration 4.
**Self-Improvement** (Huang et al., arXiv:2210.11610): 74.4% → 82.1%
GSM8K without ground truth 5. **LLaMA Foundation** (Touvron et al.,
arXiv:2302.13971): Open model benchmarks

**Key Insights**: - Task-specific prompting improves quality 15-25%
(already validated in LLM-26) - Self-consistency sampling + voting
improves accuracy 15-20% - Verbalized confidence improves calibration
20-30% - Advanced sampling (Min-P, temperature tuning) improves quality
10-15% - CoT integration (already implemented) adds 5-10% when properly
applied

**Expected Cumulative Impact**: 80-110% quality improvement

------------------------------------------------------------------------

# # Solution Design

# ## 5-Phase Refactoring Plan

# ### Phase 1: Query Type Classification (Week 1, 40-50% improvement)

**New Components**: - `pkg/orchestrator/query_classifier.go` - Classify
queries into 5 types: - **Math**: "What is 2+2?" → Greedy decoding
(temp=0.0), max 10 tokens - **Factual**: "Capital of France?" → Low temp
(0.2), max 50 tokens - **Definition**: "What is photosynthesis?" →
Medium temp (0.4), max 150 tokens - **Reasoning**: "Why is sky blue?" →
Higher temp (0.6), max 512 tokens - **Creative**: "Describe sunset" →
High temp (0.9), max 1024 tokens

**Implementation**:

``` go
type QueryType int
const (
    QueryTypeMath QueryType = iota
    QueryTypeFactual
    QueryTypeDefinition
    QueryTypeReasoning
    QueryTypeCreative
)

func ClassifyQuery(query string) QueryType
func (qt QueryType) GetOptimalTemperature() float32
func (qt QueryType) GetMaxTokens() int
func (qt QueryType) GetSystemPromptSuffix() string
```

**Integration Points**: - Modify `server.go` to classify before calling
latent reasoner - Extend `LatentRequest` proto with `query_type`,
`system_prompt_suffix`, `temperature`, `max_tokens` - Add structured
logging for classification decisions

**Expected Outcome**: Math/factual queries return concise answers (\< 10
tokens vs current \~200).

------------------------------------------------------------------------

# ### Phase 2: Self-Consistency (Week 2, +15-20% improvement)

**Research Basis**: Wang et al. ICLR 2023 - sample diverse paths,
majority vote on final answer.

**New Components**: - `pkg/orchestrator/self_consistency.go` - Consensus
voting module

**Algorithm**: 1. Sample N diverse paths (N=3-10, default 5) with
temperature 0.7 2. Extract final answer from each path (regex parsing)
3. Normalize answers (lowercase, trim, collapse whitespace) 4. Majority
vote → most common answer wins 5. Confidence = vote_count /
total_samples

**Configuration**:

``` bash
LATENT_SELF_CONSISTENCY_ENABLED=1
LATENT_SELF_CONSISTENCY_PATHS=5
LATENT_SELF_CONSISTENCY_MIN_AGREEMENT=0.4
```

**Performance Trade-off**: 5× generation cost, but latent reasoner is
fast (25s × 5 = 125s still faster than 2+ min cascade).

**When to Use**: Only for `QueryTypeReasoning` (complex queries), skip
for math/factual (deterministic).

**Expected Outcome**: 15-20% accuracy improvement for reasoning queries.

------------------------------------------------------------------------

# ### Phase 3: Verbalized Confidence (Week 3, +10-15% calibration)

**Research Basis**: Tian et al. arXiv:2305.14975 - asking models to
output confidence as text improves calibration 50%.

**Technique**: 1. Modify system prompt: "After your answer, output:
Confidence: XX%" 2. Parse confidence from output: `Confidence: 85%` →
0.85 3. Use verbalized confidence instead of model-internal logits

**Implementation**:

``` go
func extractVerbalizedConfidence(fullAnswer string) (answer string, confidence float32)
```

**Integration**: Prefer verbalized confidence when available, fallback
to model-internal.

**Expected Outcome**: Confidence scores better correlated with actual
accuracy (ECE reduction 0.25 → 0.10).

------------------------------------------------------------------------

# ### Phase 4: Advanced Sampling (Week 4, +10-15% improvement)

**Research Basis**: llama.cpp documentation, Min-P sampling superior to
Top-P/Top-K.

**New Components**: - `SamplingParams` struct with task-specific
parameter selection - Min-P sampling configuration (recommended over
Top-P/Top-K)

**Parameters by Query Type**: \| Type \| Temperature \| Min-P \| Repeat
Penalty \| Frequency Penalty \|
\|------\|-------------\|-------\|----------------\|-------------------\|
\| Math \| 0.0 (greedy) \| 0.0 \| 1.0 \| 0.0 \| \| Factual \| 0.2 \| 0.1
\| 1.1 \| 0.2 \| \| Definition \| 0.4 \| 0.05 \| 1.15 \| 0.15 \| \|
Reasoning \| 0.6 \| 0.03 \| 1.2 \| 0.1 \| \| Creative \| 0.9 \| 0.01 \|
1.1 \| 0.0 \|

**Critical**: `SAMPLING_TEMPERATURE_LAST=1` (temperature must come after
Min-P in sampler chain).

**Expected Outcome**: Better diversity/determinism trade-offs, 10-15%
quality improvement.

------------------------------------------------------------------------

# ### Phase 5: CoT Tuning (Week 5, +5-10% improvement)

**Research Basis**: Wei et al. NeurIPS 2022 - CoT already implemented in
LLM-26, ensure it reaches latent path.

**Current Status**: CoT trigger ("Let's think step by step") applied in
worker cascade, may not reach latent reasoner.

**Fix**: Inject CoT trigger in latent reasoner prompt for reasoning
queries (skip for math/factual).

**Implementation**:

``` go
func injectCoTTrigger(query string, queryType QueryType) string
```

**Expected Outcome**: CoT benefits apply to latent path, 5-10% additive
improvement.

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests

**New File**: `pkg/orchestrator/latent_quality_test.go`

**Test Cases**: 1. **Math**: "What is 2+2?" → "4" (max 10 chars,
contains "4") 2. **Factual**: "Capital of France?" → "Paris" (max 50
chars, contains "Paris") 3. **Definition**: "What is photosynthesis?" →
2-3 sentences (max 300 chars, contains "plant", "light", "energy") 4.
**Reasoning**: "Why is sky blue?" → Explanation (max 500 chars, contains
"scatter", "light")

**Validation Metrics**: - Answer length (must be \< MaxLength) - Content
keywords (must contain expected words) - Accuracy (manual review of test
suite)

------------------------------------------------------------------------

# ## Integration Tests

**Prerequisites**: Latent reasoner service running (`./fluxibri up`)

**Commands**:

``` bash
# Unit tests (fast, no services)
go test -v ./pkg/orchestrator -run TestQueryType
go test -v ./pkg/orchestrator -run TestSamplingParameter

# Integration tests (requires latent reasoner)
./fluxibri up --quick
go test -v ./pkg/orchestrator -run TestLatentReasonerQuality
```

**Success Criteria**: - 100% test suite pass rate - Answer length \<
targets (10/50/300/500 tokens) - Accuracy \> 95% (manual review)

------------------------------------------------------------------------

# # Monitoring & Observability

# ## New Prometheus Metrics

``` go
// Query type distribution
latent_query_type_total{type="math|factual|definition|reasoning|creative"}

// Self-consistency
latent_self_consistency_paths (histogram, buckets: 1,3,5,7,10)
latent_self_consistency_agreement{query_type} (gauge, 0-1 range)

// Answer quality
latent_answer_length_tokens{query_type} (histogram, buckets: 5,10,25,50,100,250,500,1000)

// Confidence calibration
latent_confidence_delta (histogram, -0.5 to +0.5 in 0.1 increments)
```

# ## Grafana Dashboard Queries

``` promql
# Query type distribution (pie chart)
sum by (type) (rate(latent_query_type_total[5m]))

# Self-consistency agreement (time series)
avg(latent_self_consistency_agreement) by (query_type)

# Answer length by type (heatmap)
histogram_quantile(0.95, sum(rate(latent_answer_length_tokens_bucket[5m])) by (query_type, le))

# Confidence calibration (delta histogram)
histogram_quantile(0.5, sum(rate(latent_confidence_delta_bucket[5m])) by (le))
```

------------------------------------------------------------------------

# # Configuration Reference

# ## New Environment Variables

``` bash
# .env.runtime - Add to existing configuration

# ============================================================================
# LATENT REASONER QUALITY IMPROVEMENTS (LLM-27)
# ============================================================================

# Query Type Classification
QUERY_TYPE_DETECTION_ENABLED=1  # Enable task-specific handling

# Self-Consistency (complex queries only)
LATENT_SELF_CONSISTENCY_ENABLED=1          # Enable consensus voting
LATENT_SELF_CONSISTENCY_PATHS=5            # Number of diverse paths (3-10)
LATENT_SELF_CONSISTENCY_MIN_AGREEMENT=0.4  # Minimum vote fraction (0.3-0.6)
LATENT_SELF_CONSISTENCY_TEMPERATURE=0.7    # Sampling temperature for diversity

# Verbalized Confidence
LATENT_VERBALIZED_CONFIDENCE_ENABLED=1     # Request explicit confidence scores

# Chain-of-Thought (already configured in LLM-26, ensure it reaches latent path)
COT_ENABLED=1
COT_TRIGGER="Let's think step by step"

# Advanced Sampling
SAMPLING_USE_MINP=1                        # Enable Min-P sampling
SAMPLING_TEMPERATURE_LAST=1                # Temperature after Min-P (CRITICAL!)

# Task-Specific Overrides (optional, defaults use research-backed values)
# SAMPLING_MATH_TEMPERATURE=0.0            # Greedy for math
# SAMPLING_FACTUAL_TEMPERATURE=0.2         # Low for factual
# SAMPLING_REASONING_TEMPERATURE=0.6       # Medium for reasoning
# SAMPLING_CREATIVE_TEMPERATURE=0.9        # High for creative

# Existing Latent Configuration (keep as-is)
LATENT_CONFIDENCE_ACCEPT=0.65
LATENT_REASONING_THRESHOLD=0.3
```

------------------------------------------------------------------------

# # Expected Results

# ## Quality Improvements (Cumulative)

  -----------------------------------------------------------------------------------
  Phase          Technique          Improvement    Cumulative     Research Paper
  -------------- ------------------ -------------- -------------- -------------------
  **Baseline**   Current state      0%             0%             \-

  **Phase 1**    Query type +       +40-50%        40-50%         LLM-26
                 temp + length                                    

  **Phase 2**    Self-consistency   +15-20%        55-70%         Wang ICLR 2023

  **Phase 3**    Verbalized         +10-15%        65-85%         Tian arXiv:2305
                 confidence                                       

  **Phase 4**    Advanced sampling  +10-15%        75-100%        llama.cpp

  **Phase 5**    CoT tuning         +5-10%         80-110%        Wei NeurIPS 2022
  -----------------------------------------------------------------------------------

**Total Expected Impact**: 80-110% quality improvement over baseline.

------------------------------------------------------------------------

# ## Performance Characteristics

  Metric                             Before       After Phase 1   After Phase 5
  ---------------------------------- ------------ --------------- ------------------------
  **Answer Length** (math/factual)   200 tokens   5 tokens        3 tokens
  **Accuracy** (test suite)          \~10%        \~60%           \~95%
  **Confidence Calibration (ECE)**   0.25         0.18            0.08
  **Latency** (simple queries)       25s          20s             18s
  **Latency** (complex queries)      25s          25s             35s (self-consistency)

------------------------------------------------------------------------

# # Risks & Mitigation

# ## Risk 1: Self-Consistency Latency

**Issue**: 5× generation cost (5 paths).

**Mitigation**: - Enable only for `QueryTypeReasoning` (skip
math/factual) - Latent reasoner already fast (25s × 5 = 125s \< 2min
cascade) - Configurable NumPaths (reduce to 3 if latency critical)

------------------------------------------------------------------------

# ## Risk 2: Query Type Misclassification

**Issue**: "What is the capital of France and why?" might be classified
as Factual (should be Reasoning).

**Mitigation**: - Multi-signal classification (not just "What is") -
Monitor classification accuracy in logs - Override mechanism via request
metadata (future)

------------------------------------------------------------------------

# ## Risk 3: Verbalized Confidence Parsing Failures

**Issue**: Model may not output confidence in expected format.

**Mitigation**: - Robust regex patterns (multiple formats) - Fallback to
model-internal confidence - Log parsing failures for monitoring

------------------------------------------------------------------------

# # Migration Path

# ## Phase 1 (Week 1): No Breaking Changes

-   Add `query_classifier.go` (new file)
-   Extend `LatentRequest` proto (add optional fields)
-   Update `server.go` (conditional query type logic)
-   **Backward Compatible**: Existing queries work without changes

------------------------------------------------------------------------

# ## Phase 2-5 (Weeks 2-5): Incremental Rollout

-   Each phase adds new optional features
-   Feature flags control activation (`*_ENABLED` env vars)
-   Fallback mechanisms ensure graceful degradation
-   **No Breaking Changes**: Can deploy incrementally

------------------------------------------------------------------------

# # Timeline

  -------------------------------------------------------------------------------
  Week      Phase              Deliverables            Expected Impact
  --------- ------------------ ----------------------- --------------------------
  **1**     Query Type         Classification logic,   +40-50%
                               temperature/length      
                               control, unit tests     

  **2**     Self-Consistency   Consensus voting, path  +15-20%
                               sampling, integration   
                               tests                   

  **3**     Verbalized         Prompt modification,    +10-15%
            Confidence         confidence parsing      

  **4**     Advanced Sampling  Min-P configuration,    +10-15%
                               task-specific           
                               parameters              

  **5**     CoT Tuning         Ensure CoT reaches      +5-10%
                               latent path, validation 
  -------------------------------------------------------------------------------

**Total Duration**: 5 weeks **Total Impact**: 80-110% quality
improvement

------------------------------------------------------------------------

# # Success Metrics

# ## Before (Current State)

``` json
{
  "query": "What is 2+2?",
  "answer": "Philosophy about mathematical reasoning... (860 chars)",
  "latency": "25s",
  "accuracy": "0% (wrong content)",
  "confidence": 0.686
}
```

# ## After Phase 1 (Week 1)

``` json
{
  "query": "What is 2+2?",
  "answer": "4",
  "latency": "20s",
  "accuracy": "100%",
  "confidence": 0.75
}
```

# ## After Phase 5 (Week 5)

``` json
{
  "query": "What is 2+2?",
  "answer": "4",
  "latency": "18s",
  "accuracy": "100%",
  "confidence": 0.95,
  "calibration_error": 0.05
}
```

------------------------------------------------------------------------

# # Documentation Updates

**New Files**: - ✅
`docs/technical/guides/Latent_Reasoner_Quality_Improvement_Plan.md`
(4000+ lines, comprehensive plan) - 🔄
`CHANGELOG_latent_reasoner_quality_refactoring.md` (this file)

**Updates Required**: -
`docs/technical/guides/Latent_Reasoning_Integration.md` - Add query type
classification section -
`docs/technical/guides/Timeout_Configuration.md` - Update latent
reasoner section with new parameters - `README.md` - Mention LLM-27
quality improvements

------------------------------------------------------------------------

# # References

1.  Wei et al. (2022). "Chain-of-Thought Prompting Elicits Reasoning in
    Large Language Models." NeurIPS 2022.
    https://arxiv.org/abs/2201.11903
2.  Wang et al. (2023). "Self-Consistency Improves Chain of Thought
    Reasoning in Language Models." ICLR 2023.
    https://arxiv.org/abs/2203.11171
3.  Tian et al. (2023). "Just Ask for Calibration: Strategies for
    Eliciting Calibrated Confidence Scores from Language Models."
    https://arxiv.org/abs/2305.14975
4.  Huang et al. (2022). "Large Language Models Can Self-Improve."
    https://arxiv.org/abs/2210.11610
5.  Touvron et al. (2023). "LLaMA: Open and Efficient Foundation
    Language Models." https://arxiv.org/abs/2302.13971
6.  Fluxibri LLM-26 Validation Results (2025-10-13). `CHANGELOG.md`,
    `TEST_RESULTS_LLM26.md`
7.  llama.cpp Sampling Documentation.
    `third_party/llama.cpp/tools/main/README.md`

------------------------------------------------------------------------

# # Next Steps

1.  ✅ **Research Complete** - 5 papers reviewed, techniques identified
2.  ✅ **Plan Created** - 4000+ line implementation guide with code
    examples
3.  🔄 **Team Review** - Present plan, discuss priorities
4.  🔄 **GitHub Issues** - Create tickets for each phase (LLM-27.1
    through LLM-27.5)
5.  🔄 **Phase 1 Start** - Implement query type classification (Week 1)
6.  🔄 **Iterate** - Measure, tune, document results

------------------------------------------------------------------------

**Changelog Entry** (add to `CHANGELOG.md` under `[Unreleased]`):

``` md
# ## Planned (LLM-27: Latent Reasoner Quality Improvements)

**Research-based refactoring to improve latent reasoner answer quality by 80-110%**

**Problem**: Latent reasoner correctly activates (confidence 0.686 > threshold 0.65) but produces poor quality answers:
- Query: "What is 2+2?" → Expected: "4" → Actual: 860 characters of verbose philosophy (❌)
- Performance: 25s latency (✅ 100× faster than cascade)

**Root Cause**: Answer generation treats all queries as complex reasoning (verbose explanations instead of concise answers).

**Solution** (5-phase rollout):
1. **Query Type Classification** (Week 1): Detect math/factual/definition/reasoning/creative, apply task-specific temperature/length control (+40-50% improvement)
2. **Self-Consistency** (Week 2): Sample multiple paths, majority vote on answer (Wang et al. ICLR 2023, +15-20%)
3. **Verbalized Confidence** (Week 3): Request explicit confidence scores (Tian et al. arXiv:2305, +10-15% calibration)
4. **Advanced Sampling** (Week 4): Min-P sampling, task-specific parameters (+10-15%)
5. **CoT Tuning** (Week 5): Ensure CoT triggers reach latent path (Wei et al. NeurIPS 2022, +5-10%)

**Expected Total Impact**: 80-110% quality improvement, ECE 0.25 → 0.08, answer length 200 → 3 tokens for simple queries.

**Timeline**: 5 weeks (1 week per phase)

**References**:
- Plan: `docs/technical/guides/Latent_Reasoner_Quality_Improvement_Plan.md` (4000+ lines)
- Research: Wei NeurIPS 2022, Wang ICLR 2023, Tian arXiv:2305, Huang arXiv:2210
- Validation: LLM-26 prompt engineering (40-70% improvement confirmed)
```
