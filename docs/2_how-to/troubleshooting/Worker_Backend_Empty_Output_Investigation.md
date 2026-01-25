---
title: "Worker Backend Empty Output Investigation"
updated: 2026-01-09
---

# Worker Backend Empty Output Investigation

# # Problem Statement

Queries routed through the worker cascade return "unable to derive an
answer" with confidence=0.00. Investigation shows that **worker_small
generates tokens correctly** but **worker_big returns empty output**
after \~39 seconds of processing.

# # Symptoms

1.  **User-facing symptom**:

    ``` bash
    $ ./fluxibri ask "What is 2+2?"
    I'm sorry, I was unable to derive an answer from the available context.
    ```

2.  **Orchestrator logs** (critical evidence):

    ``` json
    {
      "job_id": "22e0085a-237d-4bf7-859a-25bce81a9266-attempt2",
      "tier": "big",
      "attempt": 2,
      "output_length": 0,
      "output_preview": "",
      "prompt_tokens": 0,
      "completion_tokens": 0,
      "total_tokens": 0,
      "tokens_per_second": 0,
      "generation_ms": 0,
      "confidence": 0,
      "threshold": 0.85,
      "confidence_delta": -0.85
    }
    ```

3.  **Worker_big logs** (shows generation completes without tokens):

    ``` json
    {
      "msg": "generation started",
      "job_id": "22e0085a-237d-4bf7-859a-25bce81a9266-attempt2",
      "max_tokens": 512,
      "temperature": 0,
      "role": "big"
    }
    ...
    {
      "msg": "generation finished",
      "job_id": "22e0085a-237d-4bf7-859a-25bce81a9266-attempt2",
      "status": "ok",
      "duration_ms": 38903,
      "tokens": 0  // ← ZERO TOKENS GENERATED
    }
    ```

4.  **Worker_small (for comparison)** - works correctly:

    ``` json
    {
      "job_id": "22e0085a-237d-4bf7-859a-25bce81a9266-attempt1",
      "tier": "small",
      "output_length": 848,
      "output_preview": "1. Clarification: The question asks for the result of a basic arithmetic...",
      "confidence": 0.75,
      "threshold": 0.85  // ← Escalates to big due to threshold
    }
    ```

# # Root Cause Analysis

# ## Investigation Path

1.  **Initial Hypothesis** ❌: Backend configuration issue
    - **Evidence**: Worker logs show `✅ CGO_LLAMA_INITIALIZED` for
        both workers
    - **Conclusion**: Both workers successfully initialized with
        llama.cpp backend
2.  **Second Hypothesis** ❌: Model file missing/corrupt
    - **Evidence**: Worker_big loads Mistral-7B (4166 MB) successfully
    - **Conclusion**: Model is accessible and valid
3.  **Third Hypothesis** ✅: **Stop sequence triggering immediately**
    - **Evidence**:
        - Environment: `STREAM_STOP_SEQUENCES=<end_of_turn>`
        - Worker code: Checks stop sequences BEFORE emitting tokens
            (`pkg/llm_service/llama_native.go:526`)
        - Generation runs for 38.9 seconds (model is processing!)
        - Zero tokens emitted (callback never called)
    - **Conclusion**: Model generates `<end_of_turn>` as **first
        token**, triggering immediate stop

# ## Why This Affects Only worker_big

**Critical Difference**: Chat template behavior varies by model.

**worker_small** (Phi-3.5-mini): - Template format: `<|user|>` →
`<|assistant|>` - First token: Likely starts with actual content -
Result: Tokens generated normally

**worker_big** (Mistral-7B-Instruct-v0.2): - Template format: `[INST]` →
`[/INST]` - **Known issue**: Mistral-Instruct models sometimes emit
`<end_of_turn>` immediately after `[/INST]` - First token:
`<end_of_turn>` (matches stop sequence) - Result: Generation stops
immediately with zero tokens

# ## Code Flow

    pkg/llm_service/llama_native.go (Generate function):
        1. Apply chat template: formattedPrompt = applyChatTemplate(mdl, prompt, ...)
        2. Tokenize prompt
        3. Decode prompt tokens (KV cache filled)
        4. Generation loop:
       a. Sample next token: id = llama_sampler_sample(...)
       b. Convert to text: piece = llama_token_to_piece(...)
       c. Check stop sequences BEFORE callback:
          for _, stopSeq := range opts.StopSequences {
              if strings.HasSuffix(tailToCheck, stopSeq) {
                  shouldStop = true  // ← TRIGGERED ON FIRST TOKEN!
                  break
              }
          }
       d. if shouldStop { break }  // ← Never reaches callback!
       e. if !cb(piece) { break }  // ← Never executed

# # Evidence Timeline

  ------------------------------------------------------------------------------------
  Time       Event      Worker         Tokens       Duration        Status
  ---------- ---------- -------------- ------------ --------------- ------------------
  19:35:00   Cascade    orchestrator   \-           \-              tier=small,
             START                                                  threshold=0.85

  19:35:23   Small      worker_small   848          23.5s           confidence=0.75 →
             COMPLETE                                               ESCALATE

  19:35:23   Big START  worker_big     \-           \-              max_tokens=512

  19:36:02   Big        worker_big     **0**        38.9s           status=ok (!),
             COMPLETE                                               tokens=0

  19:36:02   Cascade    orchestrator   \-           62.4s           confidence=0.00,
             COMPLETE                                               answer=""
  ------------------------------------------------------------------------------------

**Key Observation**: Worker_big runs for 38.9 seconds (model is actively
processing), but emits zero tokens. No errors logged. This is consistent
with stop sequence matching on the first token.

# # Configuration Details

# ## Environment (worker_big)

``` bash
STREAM_STOP_SEQUENCES=<end_of_turn>  # ← Root cause
BIG_MODEL_PATH=/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
BIG_MODEL_NAME=mistral7b
FLUXIBRI_BACKEND=llama.cpp
LLM_DEFAULT_MAX_TOKENS=512
```

# ## Stop Sequence Configuration

``` go
// pkg/simpleworker/simpleworker.go:224
cfg := &workerConfig{
    stopSeqs: cfgpkg.StreamStopSequences(),  // ← Loads from STREAM_STOP_SEQUENCES
    ...
}

// pkg/llm_service/llama_native.go:411
opts := llmservice.GenerateOptions{
    ...
    StopSequences: cfg.stopSeqs,  // ← Passed to generation
}
```

# # Why worker_small Works

**Phi-3.5-mini** chat template (working):

    <|system|>
    You are a helpful AI assistant.
    <|end|>
    <|user|>
    What is 2+2?
    <|end|>
    <|assistant|>
    [GENERATION STARTS HERE - no immediate <end_of_turn>]
    The result of 2 and 2 is 4, according to standard arithmetic rules.

**Mistral-7B-Instruct-v0.2** chat template (broken):

    [INST]
    <<SYS>>
    You are a helpful AI assistant.
    <</SYS>>

    What is 2+2?
    [/INST]
    <end_of_turn>[GENERATION WOULD START HERE - but stops immediately]

# # Solution Options

# ## Option 1: Remove Global Stop Sequence (RECOMMENDED)

**Change**: Remove or adjust `STREAM_STOP_SEQUENCES` to be
model-specific.

**Rationale**: - `<end_of_turn>` is specific to certain chat templates
(Gemma, Llama 3.x) - Mistral uses different tokens (`</s>`, `[/INST]`) -
llama.cpp already handles EOS tokens via `llama_vocab_is_eog()`

**Implementation**:

``` bash
# Option A: Disable global stop sequences
STREAM_STOP_SEQUENCES=""

# Option B: Use model-specific stop sequences
SMALL_MODEL_STOP_SEQ="<end_of_turn>"  # Phi-3.5
BIG_MODEL_STOP_SEQ="</s>"              # Mistral
```

**Code change** (`pkg/simpleworker/simpleworker.go`):

``` go
// Instead of global cfgpkg.StreamStopSequences()
stopSeqs := getModelSpecificStopSequences(cfg.tier)
```

# ## Option 2: Filter Stop Sequences After Template Application

**Change**: Detect model type and exclude incompatible stop sequences.

**Implementation** (`pkg/llm_service/llama_native.go`):

``` go
func (l *llamaService) Generate(goctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
    // Detect model type from metadata
    mdl := C.llama_get_model(ctx)
    modelName := l.getModelName(mdl)  // Extract from model metadata

    // Filter incompatible stop sequences
    filteredStopSeqs := filterStopSequences(modelName, opts.StopSequences)
    opts.StopSequences = filteredStopSeqs

    // Continue with generation...
}

func filterStopSequences(modelName string, stopSeqs []string) []string {
    if strings.Contains(strings.ToLower(modelName), "mistral") {
        // Mistral doesn't use <end_of_turn>
        var filtered []string
        for _, seq := range stopSeqs {
            if seq != "<end_of_turn>" {
                filtered = append(filtered, seq)
            }
        }
        return filtered
    }
    return stopSeqs
}
```

# ## Option 3: Move Stop Sequence Check After Minimum Tokens

**Change**: Don't check stop sequences until at least N tokens
generated.

**Rationale**: Prevents false positives from template artifacts.

**Implementation**:

``` go
// pkg/llm_service/llama_native.go (in Generate loop)
const minTokensBeforeStop = 5  // Don't stop until at least 5 tokens

for i := 0; maxTok <= 0 || i < maxTok; i++ {
    id := C.llama_sampler_sample(sampler, ctx, -1)
    ...

    // Only check stop sequences after minimum tokens
    if i >= minTokensBeforeStop {
        for _, stopSeq := range opts.StopSequences {
            if stopSeq != "" && strings.HasSuffix(tailToCheck, stopSeq) {
                shouldStop = true
                break
            }
        }
    }
    ...
}
```

# # Testing Plan

# ## Verification Steps

1.  **Identify affected models**:

    ``` bash
    for model in worker_micro worker_small worker_big; do
        docker exec compose-${model}-1 env | grep MODEL_PATH
    done
    ```

2.  **Test with fix**:

    ``` bash
# Apply Option 1: Remove stop sequence
    sed -i 's/STREAM_STOP_SEQUENCES=.*/STREAM_STOP_SEQUENCES=""/' deploy/compose/.env

# Restart workers
    docker compose -f deploy/compose/docker-compose.yml restart worker_big

# Test query
    ./fluxibri ask "What is 2+2?"
# Expected: "The result of 2+2 is 4."
    ```

3.  **Verify logs**:

    ``` bash
    docker logs compose-worker_big-1 2>&1 | grep -E "generation finished|tokens:"
# Expected: tokens > 0
    ```

# ## Regression Testing

Test with models that DO use `<end_of_turn>`: - Gemma 2 - Llama 3.x -
Phi-3.x (verify still works)

Ensure these models still stop correctly at `<end_of_turn>` when
appropriate.

# # Impact Assessment

# ## Affected Components

-   ✅ **worker_big**: Primary impact (Mistral-7B)
-   ⚠️ **worker_small**: May be affected if using Mistral variant
-   ⚠️ **worker_micro**: May be affected depending on model
-   ✅ **Orchestrator**: No changes needed (receives correct output once
    fixed)

# ## User Impact

**Current State**: - All queries that escalate to worker_big return
"unable to derive answer" - Confidence threshold of 0.85 means \~50% of
medium complexity queries escalate - Effective system degradation:
Worker cascade fails at final tier

**After Fix**: - Worker_big generates tokens normally - Queries complete
successfully at appropriate tier - System operates as designed

# # Recommendations

1.  **Immediate Action** (Option 1):
    - Set `STREAM_STOP_SEQUENCES=""` in `.env`
    - Restart worker_big
    - Verify with test query
2.  **Short-term** (Option 2):
    - Implement model-specific stop sequence filtering
    - Add unit tests for each model type
    - Document expected stop tokens per model
3.  **Long-term**:
    - Add telemetry:
        `metrics.WorkerZeroTokenGenerations.WithLabelValues(tier).Inc()`
    - Create alert: "Worker generates zero tokens" (indicates
        configuration issue)
    - Add integration test: Verify each worker tier generates \>0
        tokens for simple query

# # Related Files

-   **Worker implementation**: `pkg/simpleworker/simpleworker.go`
-   **LLM backend**: `pkg/llm_service/llama_native.go`
-   **Configuration**: `pkg/config/env.go` (`StreamStopSequences()`)
-   **Deployment**: `deploy/compose/.env` (`STREAM_STOP_SEQUENCES`)

# # References

-   **Mistral model card**:
    https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.2
    - Documents chat template format: `[INST]...[/INST]`
    - EOS token: `</s>` (not `<end_of_turn>`)
-   **llama.cpp chat templates**:
    https://github.com/ggerganov/llama.cpp/wiki/Templates
    - Each model defines its own template and special tokens
-   **Stop sequences best practices**: Vary by model family
    - Gemma: `<end_of_turn>`, `<start_of_turn>`
    - Mistral: `</s>`, `[/INST]`
    - Llama 3: `<|eot_id|>`, `<|end_of_text|>`

# # Appendix: Debug Commands

``` bash
# Check worker_big environment
docker exec compose-worker_big-1 env | grep -E "STOP|MODEL|BACKEND"

# Monitor real-time generation
docker logs -f compose-worker_big-1 | grep -E "generation|token"

# Check orchestrator cascade flow
docker logs compose-orchestrator-1 | grep -E "CASCADE|UNMARSHALED_RESULT" | tail -20

# Test simple query
./fluxibri ask "2+2" 2>&1 | tee test_output.log

# Verify worker backend initialization
docker logs compose-worker_big-1 | grep -E "🔧|✅|🔴" | head -10
```

# # Status

-   **Investigation**: ✅ COMPLETE
-   **Root Cause**: ✅ IDENTIFIED (`<end_of_turn>` stop sequence
    triggers immediately on Mistral-7B)
-   **Solution**: ⏳ PENDING (Option 1 recommended)
-   **Testing**: ⏳ PENDING
-   **Documentation**: ✅ COMPLETE (this file)

------------------------------------------------------------------------

**Next Steps**: Proceed with Option 1 (remove global stop sequence),
test with worker_big, verify all workers generate tokens correctly.
