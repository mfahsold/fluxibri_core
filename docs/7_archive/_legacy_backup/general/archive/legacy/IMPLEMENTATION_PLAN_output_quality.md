# Output Quality & Structured Logging Implementation

**Status**: Research complete, ready to implement **Tickets**: LLM-24
(quality), LLM-25 (logging) **Priority**: HIGH (fixes repetition bug,
enables data-driven optimization)

------------------------------------------------------------------------

# # Phase 1: Inference Parameters (IMMEDIATE - Low Hanging Fruit)

# ## Problem

Test 3 showed severe repetition:

    [Your Department]
    [Your Department]
    [Your Department]
    ... (50+ repetitions)

**Root Cause**: No repetition penalty configured

# ## Solution

Add llama.cpp sampling parameters to worker configuration.

# ## Files to Modify

1.  **`deploy/compose/.env.runtime`** - Add configuration
2.  **`pkg/llm_service/llama_native.go`** - Read params, apply to
    sampler
3.  **`pkg/config/env.go`** - Add defaults with `viper.SetDefault()`

# ## Implementation Steps

# ### Step 1: Add Configuration (5 min)

**File**: `deploy/compose/.env.runtime`

``` bash
# === Inference Quality Parameters ===
# Sampling configuration for output quality
# See docs/technical/guides/LLM_Output_Quality_Best_Practices.md

# Temperature: Controls randomness (0.0=deterministic, 1.0=creative)
TEMPERATURE=0.7

# Top-P (nucleus sampling): Probability mass cutoff
TOP_P=0.9

# Top-K: Maximum tokens to consider
TOP_K=40

# Repetition Penalty: Reduces repeated phrases (1.0=off, 1.3=strong)
REPEAT_PENALTY=1.1

# Repeat Last N: Context window for repetition penalty (tokens)
REPEAT_LAST_N=64

# Per-tier overrides (optional)
# MICRO_TEMPERATURE=0.7
# SMALL_TEMPERATURE=0.3
# BIG_TEMPERATURE=0.2
```

# ### Step 2: Add Viper Defaults (10 min)

**File**: `pkg/config/env.go`

``` go
func setLLMDefaults() {
    // Inference quality parameters
    viper.SetDefault("TEMPERATURE", 0.7)
    viper.SetDefault("TOP_P", 0.9)
    viper.SetDefault("TOP_K", 40)
    viper.SetDefault("REPEAT_PENALTY", 1.1)
    viper.SetDefault("REPEAT_LAST_N", 64)

    // Per-tier overrides (fallback to global)
    viper.SetDefault("MICRO_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))
    viper.SetDefault("SMALL_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))
    viper.SetDefault("BIG_TEMPERATURE", viper.GetFloat64("TEMPERATURE"))
}

// Call from LoadAll()
func LoadAll() error {
    // ... existing code ...
    setLLMDefaults()
    // ... rest ...
}
```

# ### Step 3: Apply Parameters in Generate() (20 min)

**File**: `pkg/llm_service/llama_native.go`

**Location**: In `Generate()` function, after context creation, before
sampling loop

``` go
// NEW: Configure sampling parameters from environment
temperature := viper.GetFloat64("TEMPERATURE")
topP := viper.GetFloat64("TOP_P")
topK := viper.GetInt32("TOP_K")
repeatPenalty := viper.GetFloat64("REPEAT_PENALTY")
repeatLastN := viper.GetInt32("REPEAT_LAST_N")

// Create sampler chain with configured parameters
cTemperature := C.float(temperature)
cTopP := C.float(topP)
cTopK := C.int32_t(topK)
cRepeatPenalty := C.float(repeatPenalty)
cRepeatLastN := C.int32_t(repeatLastN)

// Initialize sampler with our parameters
sampler := C.llama_sampler_init_chain(
    cTemperature,
    cTopP,
    cTopK,
    cRepeatPenalty,
    cRepeatLastN,
)
defer C.llama_sampler_free(sampler)
```

**Alternative (if llama_sampler_init_chain doesn't exist)**:

``` go
// Use llama_sampling_params struct
var sparams C.struct_llama_sampling_params
sparams.temp = C.float(temperature)
sparams.top_p = C.float(topP)
sparams.top_k = C.int32_t(topK)
sparams.penalty_repeat = C.float(repeatPenalty)
sparams.penalty_last_n = C.int32_t(repeatLastN)

// Apply to sampling context
// (check llama.cpp examples for exact API)
```

# ## Testing

``` bash
# 1. Rebuild workers
./scripts/quickstart.sh --build-only --prebuild-workers

# 2. Restart stack
./fluxibri down && ./fluxibri up --quick

# 3. Test repetition fix
./fluxibri ask "Count from 1 to 10"
# Expected: "1, 2, 3, 4, 5, 6, 7, 8, 9, 10" (no repetition)
# Before: [Your Department] repeated 50+ times

./fluxibri ask "List 5 colors"
# Expected: "Red, Blue, Green, Yellow, Purple"
# Before: Could repeat color names

# 4. Test temperature impact
TEMPERATURE=0.0 ./fluxibri ask "What is 2+2?"
# Run 3 times, expect identical answers (deterministic)

TEMPERATURE=0.9 ./fluxibri ask "Write a short poem"
# Run 3 times, expect different poems (creative)
```

# ## Success Criteria

-   ✅ No phrase repetition in outputs
-   ✅ Temperature=0.0 produces identical results on repeat
-   ✅ Temperature=0.9 produces varied creative outputs
-   ✅ Configuration via `.env.runtime` works

# ## Time Estimate

-   Configuration: 5 min
-   Code changes: 20 min
-   Build/test: 15 min
-   **Total: \~40 minutes**

------------------------------------------------------------------------

# # Phase 2: Structured Logging (HIGH VALUE)

# ## Problem

Current logs are unstructured text:

    2025-10-12T23:43:46+02:00  INFO  Generate finished in 1.631582786s

**Issues**: - Can't query by inference parameters - No performance
metrics (tokens/sec) - Hard to aggregate for analysis - No request
correlation

# ## Solution

Migrate to structured JSON logging with zap (already in use!).

# ## Implementation Steps

# ### Step 1: Add Structured Fields to Generation (15 min)

**File**: `pkg/llm_service/llama_native.go`

``` go
// At start of Generate()
import (
    "go.uber.org/zap"
    "github.com/spf13/viper"
)

func (l *llamaService) Generate(ctx context.Context, prompt string, maxTokens int) (string, error) {
    startTime := time.Now()
    requestID := ctx.Value("request_id").(string) // From gRPC metadata

    // Log generation start with inference params
    zap.L().Info("generation_started",
        zap.String("request_id", requestID),
        zap.String("model", l.modelPath),
        zap.Int("max_tokens", maxTokens),
        zap.Int("prompt_length", len(prompt)),
        zap.Float64("temperature", viper.GetFloat64("TEMPERATURE")),
        zap.Float64("top_p", viper.GetFloat64("TOP_P")),
        zap.Int("top_k", viper.GetInt("TOP_K")),
        zap.Float64("repeat_penalty", viper.GetFloat64("REPEAT_PENALTY")),
    )

    // ... generation logic ...

    // At end of Generate()
    duration := time.Since(startTime)
    tokensPerSec := float64(tokenCount) / duration.Seconds()

    zap.L().Info("generation_complete",
        zap.String("request_id", requestID),
        zap.Int64("duration_ms", duration.Milliseconds()),
        zap.Int("completion_tokens", tokenCount),
        zap.Int("prompt_tokens", promptTokenCount),
        zap.Float64("tokens_per_second", tokensPerSec),
        zap.String("finish_reason", finishReason), // "eog_token", "max_tokens", etc.
        zap.Int("stop_token_id", eogTokenID),
    )

    return result, nil
}
```

# ### Step 2: Add Performance Timing Breakdown (10 min)

``` go
// Track phase timings
promptEvalStart := time.Now()
// ... tokenize prompt ...
promptEvalTime := time.Since(promptEvalStart)

generationStart := time.Now()
// ... generate tokens ...
generationTime := time.Since(generationStart)

timeToFirstToken := firstTokenTime.Sub(startTime)

// Log detailed performance
zap.L().Info("generation_performance",
    zap.String("request_id", requestID),
    zap.Int64("prompt_eval_ms", promptEvalTime.Milliseconds()),
    zap.Int64("generation_ms", generationTime.Milliseconds()),
    zap.Int64("time_to_first_token_ms", timeToFirstToken.Milliseconds()),
    zap.Float64("prompt_tokens_per_sec", float64(promptTokenCount)/promptEvalTime.Seconds()),
    zap.Float64("generation_tokens_per_sec", float64(tokenCount)/generationTime.Seconds()),
)
```

# ### Step 3: Enhance Token Stream Logging (5 min)

**Current**: `LOG_TOKEN_STREAM=1` emits raw text **Enhancement**: Add
token metadata

``` go
if viper.GetBool("LOG_TOKEN_STREAM") {
    zap.L().Debug("token_generated",
        zap.String("request_id", requestID),
        zap.Int("token_index", tokenIndex),
        zap.Int("token_id", tokenID),
        zap.String("token_text", tokenText),
        // TODO: Add log probability from llama.cpp
        // zap.Float64("log_prob", logProb),
    )
}
```

# ## Testing

``` bash
# 1. Enable JSON logging (if not default)
# In .env.runtime: LOG_FORMAT=json

# 2. Generate test request
./fluxibri ask "hello"

# 3. Check structured logs
docker logs compose-worker_micro-1 2>&1 | grep "generation_complete" | jq .

# Expected output:
{
  "level": "INFO",
  "ts": 1697123456.789,
  "msg": "generation_complete",
  "request_id": "f69a4e2a-...",
  "duration_ms": 1631,
  "completion_tokens": 12,
  "prompt_tokens": 45,
  "tokens_per_second": 7.35,
  "finish_reason": "eog_token",
  "temperature": 0.7,
  "top_p": 0.9,
  "repeat_penalty": 1.1
}
```

# ## Success Criteria

-   ✅ All generation events logged as JSON
-   ✅ Inference parameters included in logs
-   ✅ Performance metrics (latency, tokens/sec) present
-   ✅ Request ID correlation across logs
-   ✅ Logs queryable with `jq`

# ## Time Estimate

-   Code changes: 30 min
-   Testing: 10 min
-   **Total: \~40 minutes**

------------------------------------------------------------------------

# # Phase 3: Prometheus Metrics (MEDIUM PRIORITY)

# ## New Metrics

``` go
// In pkg/llm_service/metrics.go
package llm_service

import "github.com/prometheus/client_golang/prometheus"

var (
    InferenceLatency = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name: "llm_inference_latency_seconds",
            Help: "LLM inference latency distribution",
            Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30},
        },
        []string{"model", "tier", "backend"},
    )

    TokenThroughput = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "llm_tokens_per_second",
            Help: "Current LLM generation speed",
        },
        []string{"model", "tier"},
    )

    GenerationCount = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "llm_generations_total",
            Help: "Total number of LLM generations",
        },
        []string{"model", "tier", "finish_reason"},
    )
)

func init() {
    prometheus.MustRegister(InferenceLatency, TokenThroughput, GenerationCount)
}
```

# ## Usage in Generate()

``` go
// At end of Generate()
InferenceLatency.WithLabelValues(modelName, tier, "llama.cpp").Observe(duration.Seconds())
TokenThroughput.WithLabelValues(modelName, tier).Set(tokensPerSec)
GenerationCount.WithLabelValues(modelName, tier, finishReason).Inc()
```

# ## Grafana Dashboard

Create `deploy/monitoring/dashboards/llm_performance.json`: - Latency
percentiles (p50, p95, p99) by tier - Tokens/sec time series -
Generation count by finish_reason - Parameter impact correlation (temp
vs latency)

# ## Time Estimate

-   Metrics code: 15 min
-   Dashboard JSON: 30 min
-   Testing: 15 min
-   **Total: \~1 hour**

------------------------------------------------------------------------

# # Phase 4: Chain-of-Thought (ADVANCED)

# ## Implementation

**Trigger**: `COT_ENABLED=1` in environment

**Modified System Prompt**:

``` go
systemPrompt := viper.GetString("SYSTEM_PROMPT")
if viper.GetBool("COT_ENABLED") {
    systemPrompt += "\n\nWhen answering questions, first extract relevant quotes or reasoning steps in a <scratchpad> section, then provide your final answer."
}
```

**Response Parsing**:

``` go
// Extract scratchpad for logging
scratchpadRegex := regexp.MustCompile(`<scratchpad>(.*?)</scratchpad>`)
if matches := scratchpadRegex.FindStringSubmatch(response); len(matches) > 1 {
    zap.L().Debug("cot_scratchpad",
        zap.String("request_id", requestID),
        zap.String("reasoning", matches[1]),
    )
}
```

# ## Testing

``` bash
COT_ENABLED=1 ./fluxibri ask "Based on the Fluxibri documentation, what is the purpose of the Warp-Core index?"

# Expected output format:
# <scratchpad>
# Relevant quote: "Warp-Core: 50-80% token reduction..."
# </scratchpad>
# 
# Answer: The Warp-Core index is designed to reduce token usage by 50-80%...
```

# ## Time Estimate

-   Implementation: 20 min
-   Testing: 10 min
-   **Total: \~30 minutes**

------------------------------------------------------------------------

# # Testing Matrix

  -------------------------------------------------------------------------------------------------------------------
  Test                  Command                                     Expected Result                   Success Metric
  --------------------- ------------------------------------------- --------------------------------- ---------------
  **Repetition Fix**    `./fluxibri ask "Count to 10"`              `1, 2, 3, 4, 5, 6, 7, 8, 9, 10`   No repeated
                                                                                                      words

  **Temperature=0**     `TEMPERATURE=0.0 ./fluxibri ask "2+2"`      Identical on 3 runs               Deterministic

  **Temperature=0.9**   `TEMPERATURE=0.9 ./fluxibri ask "haiku"`    Different on 3 runs               Creative
                                                                                                      variety

  **Structured Logs**   `docker logs ... | jq .`                    Valid JSON                        All fields
                                                                                                      present

  **Metrics**           `curl localhost:9090/metrics | grep llm_`   Prometheus metrics                Values
                                                                                                      populated

  **CoT**               `COT_ENABLED=1 ./fluxibri ask "..."`        `<scratchpad>...</scratchpad>`    Reasoning
                                                                                                      visible
  -------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Rollout Plan

# ## Week 1: Core Quality (Phase 1 + 2)

**Day 1-2**: Implement repetition penalty - Add configuration - Modify
llama_native.go - Test repetition fix

**Day 3-4**: Structured logging - Add zap structured fields - Test log
queryability - Document schema

**Day 5**: Integration testing - Run full test matrix - Validate in
production - Monitor for regressions

# ## Week 2: Observability (Phase 3 + 4)

**Day 1-2**: Prometheus metrics - Implement metrics - Deploy to
monitoring stack - Create Grafana dashboard

**Day 3-4**: Chain-of-thought - Implement CoT prompt modification - Add
scratchpad parsing - Test RAG accuracy improvement

**Day 5**: Documentation & training - Update guides - Create runbooks -
Team demo

------------------------------------------------------------------------

# # Success Metrics

# ## Quantitative

-   **Repetition incidents**: 0 (currently: 100% on certain prompts)
-   **Log query time**: \<1s with `jq` (currently: impossible)
-   **Monitoring latency**: \<5s (Grafana refresh)
-   **Parameter tuning time**: \<10 min (restart containers)

# ## Qualitative

-   **Output quality**: No repetition loops
-   **Observability**: Can diagnose issues from logs alone
-   **Optimization**: Data-driven parameter tuning
-   **Developer experience**: Easy to experiment with configs

------------------------------------------------------------------------

# # Risk Mitigation

# ## Risk 1: Breaking Changes

**Mitigation**: - Test in dev environment first - Use feature flags
(e.g., `COT_ENABLED`) - Maintain backward compatibility (defaults) -
Document rollback procedure

# ## Risk 2: Performance Regression

**Mitigation**: - Benchmark before/after - Monitor tokens/sec metrics -
A/B test sampling parameters - Quick rollback via env vars

# ## Risk 3: llama.cpp API Changes

**Mitigation**: - Check llama.cpp version compatibility - Review
examples for API updates - Test with current llama.cpp version (b6743) -
Document API assumptions

------------------------------------------------------------------------

# # Documentation Updates

# ## Files to Update

1.  **`docs/technical/guides/LLM_Output_Quality_Best_Practices.md`** ✅
    (created)
2.  **`docs/technical/guides/Environment.md`** - Add new env vars
3.  **`CHANGELOG.md`** - Document LLM-24, LLM-25
4.  **`README.md`** - Mention quality improvements
5.  **`deploy/compose/.env.runtime`** ✅ (pending)

# ## New Documentation

-   **Monitoring Guide**: How to use Grafana dashboards
-   **Parameter Tuning Guide**: When to adjust temperature, top-p, etc.
-   **Troubleshooting Guide**: Common quality issues and fixes

------------------------------------------------------------------------

# # Next Actions

1.  **IMMEDIATE**: Implement Phase 1 (repetition penalty)
    - Estimate: 40 minutes
    - Owner: AI Agent
    - Blocker: None
2.  **HIGH PRIORITY**: Implement Phase 2 (structured logging)
    - Estimate: 40 minutes
    - Owner: AI Agent
    - Blocker: None (can run in parallel)
3.  **MEDIUM PRIORITY**: Implement Phase 3 (Prometheus)
    - Estimate: 1 hour
    - Owner: AI Agent
    - Blocker: Phase 2 (needs structured logs)
4.  **FUTURE**: Implement Phase 4 (CoT)
    - Estimate: 30 minutes
    - Owner: AI Agent
    - Blocker: Phase 1 (needs quality baseline)

------------------------------------------------------------------------

**Ready to proceed with Phase 1 implementation!**
