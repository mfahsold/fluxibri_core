---
title: "Advanced LLM Sampling Techniques for Quality Optimization"
updated: 2026-01-09
---

# Advanced LLM Sampling Techniques for Quality Optimization

# # Executive Summary

After implementing basic sampling parameters (temperature, top-p, top-k,
repetition penalty), the next optimization frontier includes:

1.  **Min-P Sampling** - Superior alternative to top-p/top-k (reduces
    tail token issues)
2.  **Mirostat** - Adaptive perplexity control (prevents
    boredom/confusion traps)
3.  **Frequency & Presence Penalties** - Advanced repetition control
    (token-level vs sequence-level)
4.  **Dynamic Temperature** - Entropy-based adaptive temperature
    (balances creativity and coherence)
5.  **DRY Sampler** - Don't Repeat Yourself (pattern-aware repetition
    suppression)

**Expected Impact**: 20-40% quality improvement over basic sampling,
especially for long-form generation.

------------------------------------------------------------------------

# # Part 1: Min-P Sampling (Top Priority)

# ## What is Min-P?

**Min-P** (Minimum Probability) is a smarter alternative to top-p and
top-k that scales the cutoff threshold based on the top token's
probability.

**Formula**:

    Cutoff = min_p × P(top_token)
    Only keep tokens where P(token) >= Cutoff

**Example** (min_p=0.05): - If top token has 90% probability: cutoff =
0.05 × 0.90 = 4.5% (strict) - If top token has 20% probability: cutoff =
0.05 × 0.20 = 1.0% (lenient)

# ## Why Min-P is Better

**Top-P Problems**: - **Fixed threshold** regardless of model
confidence - Can include many tail tokens when top tokens are diffuse -
Can exclude good tokens when top tokens are concentrated

**Min-P Solution**: - **Adaptive threshold** based on actual probability
distribution - Automatically becomes more selective when model is
confident - Automatically becomes more lenient when model is uncertain

**Research Evidence** (llama.cpp PR #3841, Oct 2023): - Users reported
"increased coherent creativity" vs top-p - Consistently outperforms
top-p/top-k for removing tail tokens - More interpretable: "only tokens
at least X% as likely as the top token"

# ## Implementation in llama.cpp

**C API** (available in latest llama.cpp):

``` c
LLAMA_API struct llama_sampler * llama_sampler_init_min_p(
    float p,        // min_p threshold (e.g., 0.05)
    size_t min_keep // minimum tokens to keep (default: 1)
);
```

**Sampler Order** (CRITICAL):

    penalties → top-k (optional) → min-p → temperature → distribution

**NEVER** put min-p before penalties or temperature AFTER min-p (breaks
algorithm).

# ## Recommended Settings

**General Purpose** (from Min-P author): - `min_p = 0.05` (5% of top
token probability) - `temperature = 1.0` (apply temperature LAST) -
`top_p = 1.0` (disable, redundant with min-p) - `top_k = 0` (disable,
redundant with min-p)

**Conservative** (more focused): - `min_p = 0.1` (10% cutoff)

**Creative** (more diverse): - `min_p = 0.02` (2% cutoff)

# ## Configuration Example

**`.env.runtime`**:

``` bash
# Min-P Sampling (replaces top_p/top_k)
MIN_P=0.05              # 5% of top token probability
MIN_P_MIN_KEEP=1        # Always keep at least 1 token

# Disable conflicting samplers
TOP_P=1.0               # Disabled (min-p replaces this)
TOP_K=0                 # Disabled (min-p replaces this)

# Temperature MUST come after min-p
TEMPERATURE_LAST=1      # Ensures correct sampler order
```

**`pkg/config/config.go`**:

``` go
viper.SetDefault("MIN_P", 0.05)
viper.SetDefault("MIN_P_MIN_KEEP", 1)
viper.SetDefault("TEMPERATURE_LAST", true)  // CRITICAL
```

------------------------------------------------------------------------

# # Part 2: Mirostat Sampling

# ## What is Mirostat?

**Mirostat** is an adaptive decoding algorithm that directly controls
output perplexity (a measure of "surprise") to prevent common failure
modes.

**Research**: ["Mirostat: A Neural Text Decoding Algorithm that Directly
Controls Perplexity"](https://arxiv.org/abs/2007.14966)
(arXiv:2007.14966, July 2020)

# ## The Problem: Boredom and Confusion Traps

**Boredom Trap** (low k, low p): - Perplexity drops with text length -
Excessive repetition ("the the the...") - Model gets stuck in loops

**Confusion Trap** (high k, high p): - Perplexity increases with text
length - Incoherent rambling - Model loses context

**Mirostat Solution**: - Maintains **constant target perplexity**
throughout generation - Uses feedback loop to adjust sampling
dynamically - Works by controlling the "surprise level" of each token

# ## Mirostat Modes

**Mode 0**: Disabled (default)

**Mode 1**: Classic Mirostat - Original algorithm from paper - Can be
"wobbly" or unstable - Lower perplexity but less coherent

**Mode 2**: Improved Mirostat (RECOMMENDED) - More stable algorithm -
Better coherence - Recommended for most use cases

# ## Parameters

**`mirostat_tau` (target perplexity)**: - Controls how "surprising" the
text should be - Higher = more diverse, Lower = more predictable -
**Recommended**: `8.0` (from Preset Arena results) - Range: 3-10 typical

**`mirostat_eta` (learning rate)**: - Controls how fast Mirostat
adapts - Higher = faster adaptation but less stable - **Recommended**:
`0.1` (from Preset Arena results) - Range: 0.05-0.2 typical

# ## Implementation in llama.cpp

**C API**:

``` c
// Mirostat v1
LLAMA_API struct llama_sampler * llama_sampler_init_mirostat(
    int32_t n_vocab,
    uint32_t seed,
    float tau,   // target perplexity
    float eta,   // learning rate
    int32_t m    // candidates to consider (default: 100)
);

// Mirostat v2 (recommended)
LLAMA_API struct llama_sampler * llama_sampler_init_mirostat_v2(
    uint32_t seed,
    float tau,   // target perplexity
    float eta    // learning rate
);
```

# ## Configuration Example

**`.env.runtime`**:

``` bash
# Mirostat Mode 2 (adaptive perplexity control)
MIROSTAT_MODE=2         # 0=disabled, 1=classic, 2=improved
MIROSTAT_TAU=8.0        # Target perplexity (surprise level)
MIROSTAT_ETA=0.1        # Learning rate (adaptation speed)

# NOTE: Do NOT use mirostat + dynamic_temperature together
DYNAMIC_TEMPERATURE=0   # Disabled when using mirostat
```

**Important**: Mirostat and dynamic temperature are mutually exclusive.
Use one OR the other, not both.

------------------------------------------------------------------------

# # Part 3: Frequency & Presence Penalties

# ## The Problem with Basic Repetition Penalty

**`repetition_penalty` (implemented)**: - Applies **multiplicative**
penalty to all previously seen tokens - Same penalty regardless of how
many times token appeared - Good for short-range repetition, less
effective for patterns

# ## Advanced Penalties

**`frequency_penalty`**: - **Scales** based on how many times token
appeared - Formula: `score -= frequency_penalty × token_count` - No
upper limit (can heavily penalize frequent tokens) - Better for
preventing overused words

**`presence_penalty`**: - **Additive** offset (like frequency but
simpler) - Formula: `score -= presence_penalty` (if token seen at all) -
Binary: either token seen (penalty) or not (no penalty) - Good for
encouraging topic diversity

# ## Comparison Table

  -------------------------------------------------------------------------
  Penalty Type            Mechanism          Use Case         Danger
  ----------------------- ------------------ ---------------- -------------
  `repetition_penalty`    Multiplicative     Short-range      Can break
                          (×0.9)             repetition       sentence
                                                              structure

  `presence_penalty`      Additive offset    Topic diversity  Moderate
                          (-0.5)                              

  `frequency_penalty`     Scaled by count    Overused words   **No
                          (-0.1×n)                            limit** - can
                                                              destroy
                                                              coherence
  -------------------------------------------------------------------------

# ## Recommended Settings

**Conservative** (start here):

``` bash
REPETITION_PENALTY=1.1          # Base penalty (already implemented)
PRESENCE_PENALTY=0.0            # Disabled initially
FREQUENCY_PENALTY=0.0           # Disabled initially
```

**Topic Diversity** (encourage new concepts):

``` bash
REPETITION_PENALTY=1.05         # Reduce base penalty
PRESENCE_PENALTY=0.5            # Add presence penalty
FREQUENCY_PENALTY=0.0           # Keep disabled
```

**Word Variety** (prevent overused phrases):

``` bash
REPETITION_PENALTY=1.05         # Reduce base penalty
PRESENCE_PENALTY=0.0            # Keep disabled
FREQUENCY_PENALTY=0.1           # Small frequency penalty
```

**WARNING**: Never use `frequency_penalty > 0.2` - can make output
incoherent.

# ## Implementation Notes

**OpenAI API Compatibility**: - `frequency_penalty`: range \[-2.0,
2.0\], typical 0.0-0.5 - `presence_penalty`: range \[-2.0, 2.0\],
typical 0.0-1.0

**llama.cpp Implementation**:

``` c
// Already exists in llama_sampler_init_penalties()
LLAMA_API struct llama_sampler * llama_sampler_init_penalties(
    int32_t penalty_last_n,   // context window for penalties
    float   penalty_repeat,   // repetition_penalty (1.1 = our default)
    float   penalty_freq,     // frequency_penalty (NEW)
    float   penalty_present   // presence_penalty (NEW)
);
```

**Current Status** (2025-10-15): - ✅ `penalty_repeat` implemented (as
`REPEAT_PENALTY=1.1`) - ✅ **Min-P Sampling IMPLEMENTED** - VERIFIED
WORKING and PRODUCTION-READY - ❌ `penalty_freq` not yet exposed
(currently hardcoded to 0.0) - ❌ `penalty_present` not yet exposed
(currently hardcoded to 0.0) - ✅ **Advanced Sampling VERIFIED** - See
`docs/5_development/testing/Advanced_Sampling_Verification_Report.md`

------------------------------------------------------------------------

# # Part 4: Dynamic Temperature

# ## What is Dynamic Temperature?

**Dynamic Temperature** modifies temperature based on the entropy
(uncertainty) of the current probability distribution.

**Standard Temperature**: Fixed value (e.g., 0.7) for all tokens
**Dynamic Temperature**: Varies between `dynatemp_low` and
`dynatemp_high` based on entropy

# ## The Entropy Scaling Formula

    entropy = -Σ(p_i × log(p_i))  # Shannon entropy
    scale = (entropy / max_entropy)^dynatemp_exponent
    actual_temp = dynatemp_low + (dynatemp_high - dynatemp_low) × scale

**High entropy** (model uncertain) → Higher temperature → More creative
**Low entropy** (model confident) → Lower temperature → More focused

# ## Parameters

**`dynatemp_low`**: Minimum temperature (when model is very confident) -
Typical: 0.5-0.7 - Use lower values for more deterministic output

**`dynatemp_high`**: Maximum temperature (when model is very
uncertain) - Typical: 0.9-1.5 - Use higher values for more creative
output

**`dynatemp_exponent`**: Controls curve steepness - Typical: 1.0
(linear) - Higher values (1.5-2.0) = more aggressive scaling - Lower
values (0.5) = gentler scaling

# ## When to Use Dynamic Temperature

**Good For**: - Long-form generation (stories, articles) - Mixed tasks
(some parts need creativity, some need precision) - Avoiding both boring
and incoherent output

**Not Good For**: - Short responses (not enough variation to benefit) -
Tasks requiring consistent behavior (code generation, math)

# ## Configuration Example

**`.env.runtime`**:

``` bash
# Dynamic Temperature (entropy-based adaptation)
DYNAMIC_TEMPERATURE=1       # Enable dynamic temperature
DYNATEMP_LOW=0.5            # Minimum temperature (confident)
DYNATEMP_HIGH=1.0           # Maximum temperature (uncertain)
DYNATEMP_EXPONENT=1.0       # Scaling exponent (1.0=linear)

# Standard temperature is ignored when dynamic_temperature=1
TEMPERATURE=0.7             # Fallback only

# NOTE: Do NOT use dynamic_temperature + mirostat together
MIROSTAT_MODE=0             # Disabled when using dynatemp
```

**Implementation Notes**: - Dynamic temperature is **mutually
exclusive** with Mirostat - Both try to adaptively control sampling, but
use different mechanisms - Choose one based on your use case (Mirostat
for perplexity control, dynatemp for entropy-based)

------------------------------------------------------------------------

# # Part 5: Sampler Order Optimization

# ## Why Order Matters

Samplers are applied **sequentially** - each sampler filters the token
distribution before passing to the next.

**Example** (wrong order):

    temperature → penalties → min-p → distribution

Problem: Temperature flattens distribution BEFORE penalties can see
original probabilities.

**Correct Order** (from Min-P author):

    penalties → (top-k) → min-p → temperature → distribution

# ## Recommended Sampler Chain

**With Min-P** (modern approach): 1. **Penalties**
(repetition/frequency/presence) - removes overused tokens 2. **Min-P** -
removes tail tokens based on top token probability 3. **Temperature** -
scales probabilities for creativity 4. **Distribution** - final sampling

**With Top-P/Top-K** (legacy approach): 1. **Penalties** 2. **Top-K**
(optional) 3. **Top-P** 4. **Temperature** 5. **Distribution**

**With Mirostat** (adaptive approach): 1. **Penalties** (lighter,
Mirostat handles most) 2. **Mirostat** - dynamically adjusts sampling 3.
No temperature (Mirostat controls this internally)

# ## Configuration

**`.env.runtime`**:

``` bash
# Sampler Priority (comma-separated, applied in order)
# Modern (min-p):
SAMPLER_PRIORITY=penalties,min_p,temperature,distribution

# Legacy (top-p):
SAMPLER_PRIORITY=penalties,top_k,top_p,temperature,distribution

# Adaptive (mirostat):
SAMPLER_PRIORITY=penalties,mirostat,distribution

# Temperature-last mode (for high creativity without incoherence)
TEMPERATURE_LAST=1  # Overrides SAMPLER_PRIORITY to move temp to end
```

------------------------------------------------------------------------

# # Part 6: Implementation Roadmap

# ## Phase 1: Min-P Sampling (High Priority, 2-3 hours)

**Estimated Impact**: 15-25% quality improvement

**Tasks**: 1. Add min-p sampler to chain in `llama_native.go` 2. Add
configuration: `MIN_P`, `MIN_P_MIN_KEEP` 3. Add to `.env.runtime` with
defaults 4. Add Viper defaults in `config.go` 5. Update sampler order to
`penalties → min_p → temperature` 6. Test: "Write a story" prompt,
verify no tail tokens

**Code Changes**:

``` go
// pkg/llm_service/llama_native.go (after penalties sampler)
minP := float32(viper.GetFloat64("MIN_P"))
minKeep := int32(viper.GetInt("MIN_P_MIN_KEEP"))

if minP > 0.0 && minP < 1.0 {
    minPSampler := C.llama_sampler_init_min_p(
        C.float(minP),
        C.size_t(minKeep))
    C.llama_sampler_chain_add(sampler, minPSampler)
}
```

**Testing**: - Before: Top-P can include irrelevant tokens - After: Only
tokens within X% of top token probability - Metric: Coherence score
(manual or perplexity-based)

# ## Phase 2: Frequency & Presence Penalties (Medium Priority, 1-2 hours)

**Estimated Impact**: 5-10% quality improvement (additive with min-p)

**Tasks**: 1. Expose `penalty_freq` and `penalty_present` parameters 2.
Add configuration: `FREQUENCY_PENALTY`, `PRESENCE_PENALTY` 3. Modify
existing `llama_sampler_init_penalties()` call 4. Add validation (max
values to prevent incoherence) 5. Test: Long-form generation, verify
reduced word repetition

**Code Changes**:

``` go
// pkg/llm_service/llama_native.go (modify existing penalties call)
freqPenalty := float32(viper.GetFloat64("FREQUENCY_PENALTY"))
presPenalty := float32(viper.GetFloat64("PRESENCE_PENALTY"))

// Clamp to safe ranges
if freqPenalty > 0.5 { freqPenalty = 0.5 }
if presPenalty > 1.0 { presPenalty = 1.0 }

penaltiesSampler := C.llama_sampler_init_penalties(
    C.int32_t(repeatLastN),
    C.float(repeatPenalty),
    C.float(freqPenalty),    // NEW
    C.float(presPenalty))    // NEW
```

# ## Phase 3: Mirostat (Optional, 2-3 hours)

**Estimated Impact**: 10-20% quality improvement for long-form
(alternative to min-p)

**Tasks**: 1. Add mirostat mode selection (0/1/2) 2. Add configuration:
`MIROSTAT_MODE`, `MIROSTAT_TAU`, `MIROSTAT_ETA` 3. Replace entire
sampler chain when mirostat enabled 4. Add mutual exclusion with dynamic
temperature 5. Test: Long text generation (500+ tokens), verify stable
perplexity

**Code Changes**:

``` go
// pkg/llm_service/llama_native.go
mirostatMode := viper.GetInt("MIROSTAT_MODE")

if mirostatMode == 2 {
    // Mirostat v2 replaces normal sampling
    tau := float32(viper.GetFloat64("MIROSTAT_TAU"))
    eta := float32(viper.GetFloat64("MIROSTAT_ETA"))

    mirostatSampler := C.llama_sampler_init_mirostat_v2(
        C.uint32_t(seed),
        C.float(tau),
        C.float(eta))
    C.llama_sampler_chain_add(sampler, mirostatSampler)
} else {
    // Normal sampler chain (penalties → min_p → temperature)
    // ... existing code ...
}
```

# ## Phase 4: Dynamic Temperature (Optional, 1-2 hours)

**Estimated Impact**: 5-10% quality improvement (alternative to
mirostat)

**Tasks**: 1. Add dynamic temperature mode 2. Add configuration:
`DYNAMIC_TEMPERATURE`, `DYNATEMP_LOW`, `DYNATEMP_HIGH`,
`DYNATEMP_EXPONENT` 3. Replace fixed temperature with dynamic
calculation 4. Add mutual exclusion with mirostat 5. Test: Mixed task
generation, verify adaptive behavior

**Note**: llama.cpp may not have built-in dynatemp sampler. May
require: - Custom implementation (calculate entropy, adjust
temperature) - OR use existing temperature sampler with pre-calculated
dynamic value

# ## Phase 5: Sampler Order Configuration (Low Priority, 1 hour)

**Estimated Impact**: 2-5% quality improvement (mostly convenience)

**Tasks**: 1. Add `SAMPLER_PRIORITY` configuration 2. Parse
comma-separated sampler names 3. Build sampler chain in specified order
4. Add validation (ensure required samplers present) 5. Test: Various
orders, verify behavior matches expectations

------------------------------------------------------------------------

# # Part 7: Testing & Validation

# ## Test Matrix

  -------------------------------------------------------------------------------------
  Test Case     Configuration                  Expected Result     Success Criteria
  ------------- ------------------------------ ------------------- --------------------
  **Tail Token  `min_p=0.05, temp=1.0`         No nonsense tokens  Coherence \> 90%
  Removal**                                                        

  **Long-Form   `mirostat_mode=2, tau=8.0`     Stable perplexity   No confusion trap
  Coherence**                                                      

  **Word        `frequency_penalty=0.1`        Diverse vocabulary  Unique word % \> 70%
  Variety**                                                        

  **Topic       `presence_penalty=0.5`         Multiple themes     Topic switches \> 3
  Diversity**                                                      

  **Creative    `dynatemp_low=0.5, high=1.2`   Varied creativity   Subjective quality
  Writing**                                                        

  **Sampler     `temp_last=1`                  Correct application Log inspection
  Order**                                                          
  -------------------------------------------------------------------------------------

# ## Benchmarking

**Metrics to Track**: 1. **Perplexity**: Lower = better (measures
surprise/coherence) 2. **Repetition Rate**: % of repeated n-grams (lower
= better) 3. **Unique Token Ratio**: Unique tokens / total tokens
(higher = better) 4. **Coherence Score**: Manual or model-based rating
(1-10) 5. **Generation Speed**: Tokens/second (should not degrade)

**Baseline** (current configuration): - Run test suite with existing
`temperature=0.7, top_p=0.9, repeat_penalty=1.1` - Record all metrics

**Comparison** (after each phase): - Run same test suite with new
samplers - Compare metrics against baseline - Document improvements in
CHANGELOG

# ## A/B Testing Approach

**Split Test**: 1. Route 50% of requests to baseline samplers 2. Route
50% to new samplers (e.g., min-p) 3. Collect user feedback (thumbs
up/down) 4. Measure engagement metrics (conversation length,
regeneration rate) 5. Decide rollout based on data

------------------------------------------------------------------------

# # Part 8: Configuration Best Practices

# ## Preset Combinations

**Preset: "Divine Intellect" (Instruct Mode)**

``` bash
# From Preset Arena winner
MIN_P=0.05
TEMPERATURE=1.0
TEMPERATURE_LAST=1
REPEAT_PENALTY=1.05
FREQUENCY_PENALTY=0.0
PRESENCE_PENALTY=0.0
```

**Preset: "Midnight Enigma" (Chat Mode)**

``` bash
# From Preset Arena winner
MIROSTAT_MODE=2
MIROSTAT_TAU=8.0
MIROSTAT_ETA=0.1
REPEAT_PENALTY=1.02
```

**Preset: "Creative Writer"**

``` bash
# High creativity, low repetition
DYNAMIC_TEMPERATURE=1
DYNATEMP_LOW=0.7
DYNATEMP_HIGH=1.3
DYNATEMP_EXPONENT=1.2
PRESENCE_PENALTY=0.3
FREQUENCY_PENALTY=0.05
```

**Preset: "Technical Precision"**

``` bash
# Low randomness, high accuracy
TEMPERATURE=0.2
MIN_P=0.1
REPEAT_PENALTY=1.1
FREQUENCY_PENALTY=0.0
```

# ## Configuration Hierarchy

**Priority** (highest to lowest): 1. Request-level parameters (API
override) 2. Tier-specific overrides (`MICRO_MIN_P`, `SMALL_MIN_P`) 3.
Global config (`.env.runtime`) 4. Viper defaults (`config.go`)

**Example**:

``` bash
# Global defaults
MIN_P=0.05
TEMPERATURE=0.7

# Tier-specific overrides
MICRO_MIN_P=0.02    # More creative for latent reasoning
SMALL_MIN_P=0.05    # Standard
BIG_MIN_P=0.1       # More conservative for factual tasks
```

------------------------------------------------------------------------

# # Part 9: References & Further Reading

# ## Academic Papers

1.  **Mirostat** (July 2020)
    - Paper: [arXiv:2007.14966](https://arxiv.org/abs/2007.14966)
    - Title: "Mirostat: A Neural Text Decoding Algorithm that Directly
        Controls Perplexity"
    - Authors: Basu, Ramachandran, Keskar, Varshney
    - Key insight: Direct perplexity control prevents
        boredom/confusion traps
2.  **Nucleus Sampling** (Top-P)
    - Paper: [arXiv:1904.09751](https://arxiv.org/abs/1904.09751)
    - Title: "The Curious Case of Neural Text Degeneration"
    - Established top-p as baseline, but has known limitations
3.  **Classifier-Free Guidance**
    - Paper: [arXiv:2306.17806](https://arxiv.org/pdf/2306.17806.pdf)
    - Title: "Stay on topic with Classifier-Free Guidance"
    - Advanced technique for structured outputs (future work)

# ## Implementation References

1.  **llama.cpp Min-P PR**
    - PR: [#3841](https://github.com/ggerganov/llama.cpp/pull/3841)
    - Author: @kalomaze (October 2023)
    - Community feedback: "Increased coherent creativity"
2.  **text-generation-webui Parameters**
    - Wiki: [03 ‐ Parameters
        Tab](https://github.com/oobabooga/text-generation-webui/wiki/03-%E2%80%90-Parameters-Tab)
    - Comprehensive guide to all sampling parameters
    - Includes Preset Arena results
3.  **vLLM Sampling Parameters**
    - Docs: [OpenAI-Compatible
        Server](https://docs.vllm.ai/en/latest/serving/openai_compatible_server.html)
    - API-compatible parameter reference
    - Extra parameters beyond OpenAI spec

# ## Community Resources

1.  **Preset Arena Results**
    - Winners: Divine Intellect, Big O (instruct); Midnight Enigma,
        Yara (chat)
    - Data:
        [arena/results.md](https://github.com/oobabooga/oobabooga.github.io/blob/main/arena/results.md)
2.  **Min-P Discussion**
    - Reddit:
        [r/LocalLLaMA](https://www.reddit.com/r/LocalLLaMA/comments/17vonjo/)
    - Title: "Your settings are probably hurting your model: Why Min-P
        is better"
    - Author explanation and examples

------------------------------------------------------------------------

# # Appendix A: Quick Reference

# ## Parameter Cheat Sheet

  Parameter             Type    Range      Default   Purpose
  --------------------- ------- ---------- --------- ---------------------------
  `temperature`         float   0.0-2.0    0.7       Randomness control
  `top_p`               float   0.0-1.0    0.9       Nucleus sampling (legacy)
  `top_k`               int     0-100      40        Top-k sampling (legacy)
  `min_p`               float   0.0-1.0    0.05      Min probability (modern)
  `repeat_penalty`      float   1.0-1.5    1.1       Sequence repetition
  `frequency_penalty`   float   0.0-2.0    0.0       Word-level repetition
  `presence_penalty`    float   0.0-2.0    0.0       Topic diversity
  `mirostat_mode`       int     0,1,2      0         Perplexity control
  `mirostat_tau`        float   3.0-10.0   8.0       Target perplexity
  `mirostat_eta`        float   0.05-0.2   0.1       Adaptation rate
  `dynatemp_low`        float   0.0-1.0    0.5       Min temperature
  `dynatemp_high`       float   0.5-2.0    1.0       Max temperature

# ## Common Pitfalls

❌ **Using top-p AND min-p together** → Redundant, use min-p only ❌
**Temperature before min-p in sampler order** → Breaks min-p algorithm
❌ **Mirostat + dynamic temperature together** → Conflicting adaptive
methods ❌ **frequency_penalty \> 0.5** → Can destroy coherence ❌
**High repetition penalties for code** → Breaks syntax patterns

# ## Migration Guide

**From Basic to Advanced**:

``` bash
# Before (basic)
TEMPERATURE=0.7
TOP_P=0.9
TOP_K=40
REPEAT_PENALTY=1.1

# After (min-p)
MIN_P=0.05
TEMPERATURE=1.0
TEMPERATURE_LAST=1
REPEAT_PENALTY=1.05
FREQUENCY_PENALTY=0.0
TOP_P=1.0  # Disabled
TOP_K=0    # Disabled

# After (mirostat)
MIROSTAT_MODE=2
MIROSTAT_TAU=8.0
MIROSTAT_ETA=0.1
REPEAT_PENALTY=1.02
# No temperature (mirostat controls this)
```

------------------------------------------------------------------------

# # Appendix B: Implementation Checklist

# ## Phase 1: Min-P (High Priority)

-   [ ] Add `MIN_P` and `MIN_P_MIN_KEEP` to `.env.runtime`
-   [ ] Add Viper defaults in `config.go`
-   [ ] Implement min-p sampler in `llama_native.go`
-   [ ] Update sampler order to penalties → min_p → temperature
-   [ ] Add structured logging for min-p parameters
-   [ ] Test with "Write a creative story" prompt
-   [ ] Document in CHANGELOG.md

# ## Phase 2: Frequency & Presence Penalties

-   [ ] Add `FREQUENCY_PENALTY` and `PRESENCE_PENALTY` to `.env.runtime`
-   [ ] Add Viper defaults in `config.go`
-   [ ] Modify `llama_sampler_init_penalties()` call
-   [ ] Add validation (max 0.5 for freq, 1.0 for pres)
-   [ ] Add structured logging for penalty parameters
-   [ ] Test with long-form generation (500+ tokens)
-   [ ] Document in CHANGELOG.md

# ## Phase 3: Mirostat (Optional)

-   [ ] Add `MIROSTAT_MODE`, `MIROSTAT_TAU`, `MIROSTAT_ETA` to
    `.env.runtime`
-   [ ] Add Viper defaults in `config.go`
-   [ ] Implement mirostat sampler selection logic
-   [ ] Add mutual exclusion with dynamic temperature
-   [ ] Add structured logging for mirostat parameters
-   [ ] Test with multi-paragraph generation
-   [ ] Document in CHANGELOG.md

# ## Phase 4: Dynamic Temperature (Optional)

-   [ ] Add `DYNAMIC_TEMPERATURE`, `DYNATEMP_LOW`, `DYNATEMP_HIGH`,
    `DYNATEMP_EXPONENT`
-   [ ] Add Viper defaults in `config.go`
-   [ ] Implement entropy calculation (if not built-in)
-   [ ] Implement dynamic temperature scaling
-   [ ] Add mutual exclusion with mirostat
-   [ ] Test with mixed creative/factual tasks
-   [ ] Document in CHANGELOG.md

------------------------------------------------------------------------

# # Conclusion

**Next Optimization Steps** (priority order):

1.  **Min-P Sampling** (2-3 hours, 15-25% improvement)
2.  **Frequency & Presence Penalties** (1-2 hours, 5-10% improvement)
3.  **Mirostat** (2-3 hours, 10-20% improvement for long-form,
    alternative to min-p)
4.  **Dynamic Temperature** (1-2 hours, 5-10% improvement, alternative
    to mirostat)
5.  **Sampler Order Configuration** (1 hour, 2-5% improvement)

**Total Estimated Time**: 7-11 hours for all phases **Total Expected
Impact**: 20-40% quality improvement over baseline

**Recommended Approach**: Implement min-p first (highest ROI), then add
frequency/presence penalties, then choose between mirostat or dynamic
temperature based on your use case (long-form generation = mirostat,
mixed tasks = dynatemp).

All implementations should follow existing patterns (Viper config,
structured logging, CHANGELOG documentation) and include comprehensive
testing before rollout.
