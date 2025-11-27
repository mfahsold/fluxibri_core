# Timeout Configuration Guide

# # Overview

Fluxibri's timeout system is **fully configurable** via environment
variables. This guide explains how timeouts are calculated, what each
configuration option does, and how to tune them for your specific
hardware and model setup.

# # The Problem This Solves

**Context**: Worker generates 0 tokens with
`finish_reason=callback_stop`

**Root Cause**: Job timeout (38s) expires before model finishes
loading + generating first token (41s actual)

**Solution**: Configure timeouts based on your hardware capabilities and
model characteristics

# # Architecture

# ## Timeout Calculation Formula

    timeout = (expectedTokens / tokensPerSecond) * (1 + safetyMargin) + coldStartSec

**Example** (Medium complexity, llama.cpp backend): - Expected tokens:
75 - Tokens per second: 2.34 (measured) - Safety margin: 20% (0.20) -
Cold start penalty: 40s (Mistral-7B model loading)

    timeout = (75 / 2.34) * (1 + 0.20) + 40
            = 32.05 * 1.20 + 40
            = 38.46 + 40
            = 78.46s ≈ 78s

# ## Complexity Tiers

  -----------------------------------------------------------------------
  Complexity      Example Queries        Default Expected Tokens
  --------------- ---------------------- --------------------------------
  **Simple**      "What is 2+2?",        25 tokens (\~30 words)
                  "Define AI"            

  **Medium**      "Explain how LLMs      75 tokens (\~90 words)
                  work", "List 5 best    
                  practices"             

  **Complex**     "Write a Python        450 tokens (\~540 words)
                  class", "Detailed      
                  analysis of topic"     
  -----------------------------------------------------------------------

# # Configuration Variables

# ## 1. Tokens Per Second (TPS)

**Variable**: `INFERENCE_TOKENS_PER_SECOND`

**Purpose**: Override measured throughput for your backend

**Default Values** (ARM64, 16GB RAM): - `llama-server` (HTTP): **1.25
tps** (HTTP overhead + JSON parsing) - `llama.cpp` (CGO native): **2.34
tps** (in-process, no HTTP) - `vulkan` (GPU): **2.34 tps** (baseline,
Adreno 8cx Gen3) - `onnx` (CPU): **1.5 tps** (conservative, varies by
quantization)

**How to Measure Your TPS**:

``` bash
# Send a few test queries
./fluxibri ask "Explain quantum computing in detail"
./fluxibri ask "Write a Python function for binary search"

# Calculate average TPS from worker logs
docker logs fluxibri-worker_big-1 2>&1 | \
  grep "tokens_per_second" | \
  jq .tokens_per_second | \
  awk '{sum+=$1; n++} END {print "Average TPS:", sum/n}'
```

**Configuration**:

``` bash
# .env.local
INFERENCE_TOKENS_PER_SECOND=5.0  # For faster hardware (NVIDIA A100, etc.)
INFERENCE_TOKENS_PER_SECOND=0.8  # For slower hardware (older CPUs, swap-heavy)
```

# ## 2. Safety Margin

**Variable**: `TIMEOUT_SAFETY_MARGIN`

**Purpose**: Buffer for variance in generation speed

**Default**: `0.20` (20%)

**When to Increase**: - Unreliable hardware (thermal throttling, swap
storms) - High system load (other processes competing for CPU/GPU) -
Batch processing (multiple concurrent requests)

**When to Decrease**: - Dedicated inference server (no other
workloads) - Stable, predictable performance (cloud VMs with reserved
resources)

**Configuration**:

``` bash
# .env.local
TIMEOUT_SAFETY_MARGIN=0.30  # 30% buffer for unreliable hardware
TIMEOUT_SAFETY_MARGIN=0.10  # 10% buffer for dedicated servers
```

# ## 3. Cold Start Penalty

**Variable**: `TIMEOUT_COLD_START_SEC`

**Purpose**: Time for model loading on first request

**Default**: `40` seconds

**Measured Cold Start Times**: - **Mistral-7B Q4_K_M** (4.37 GB): -
Spinning disk HDD: **35-45s** - SATA SSD: **25-35s** - NVMe SSD:
**15-25s** - RAM disk: **5-10s** - **Phi-3-mini Q4_K_M** (2.2 GB): -
Spinning disk HDD: **15-20s** - SATA SSD: **10-15s** - NVMe SSD:
**5-10s** - RAM disk: **2-5s** - **Llama-3.1-70B Q4_K_M** (38 GB): -
NVMe SSD: **60-120s** - RAM disk: **20-40s**

**Configuration**:

``` bash
# .env.local
TIMEOUT_COLD_START_SEC=60   # For large models (70B+) or slow storage
TIMEOUT_COLD_START_SEC=20   # For small models (< 3GB) on fast NVMe
TIMEOUT_COLD_START_SEC=120  # For huge models (405B) on any storage
```

# ## 4. Expected Tokens Per Complexity

**Variables**: - `COMPLEXITY_SIMPLE_TOKENS` (default: 25) -
`COMPLEXITY_MEDIUM_TOKENS` (default: 75) - `COMPLEXITY_COMPLEX_TOKENS`
(default: 450)

**Purpose**: Expected response length for each complexity tier

**When to Adjust**: - **Increase** if your use case requires longer
responses - **Decrease** if you want stricter timeouts to catch runaway
generation

**Configuration**:

``` bash
# .env.local
# For code generation workloads (longer responses)
COMPLEXITY_SIMPLE_TOKENS=50
COMPLEXITY_MEDIUM_TOKENS=150
COMPLEXITY_COMPLEX_TOKENS=1000

# For chat/Q&A workloads (shorter responses)
COMPLEXITY_SIMPLE_TOKENS=15
COMPLEXITY_MEDIUM_TOKENS=50
COMPLEXITY_COMPLEX_TOKENS=200
```

# # Example Configurations

# ## 1. Production Server (NVIDIA A100, NVMe SSD, Mistral-7B)

``` bash
# .env.local
FLUXIBRI_BACKEND=llama.cpp
INFERENCE_TOKENS_PER_SECOND=12.5  # Measured on A100
TIMEOUT_SAFETY_MARGIN=0.15        # Stable hardware, 15% buffer
TIMEOUT_COLD_START_SEC=10         # Fast NVMe load time
```

**Result**: - Simple: `(25 / 12.5) * 1.15 + 10 = 12.3s` - Medium:
`(75 / 12.5) * 1.15 + 10 = 16.9s` - Complex:
`(450 / 12.5) * 1.15 + 10 = 51.4s`

# ## 2. Development Laptop (ARM64, 16GB RAM, Spinning HDD, Phi-3-mini)

``` bash
# .env.local
FLUXIBRI_BACKEND=llama.cpp
INFERENCE_TOKENS_PER_SECOND=2.0   # Measured on ARM laptop
TIMEOUT_SAFETY_MARGIN=0.25        # 25% buffer for thermal throttling
TIMEOUT_COLD_START_SEC=20         # Slower HDD + smaller model
```

**Result**: - Simple: `(25 / 2.0) * 1.25 + 20 = 35.6s` - Medium:
`(75 / 2.0) * 1.25 + 20 = 66.9s` - Complex:
`(450 / 2.0) * 1.25 + 20 = 301.3s`

# ## 3. Edge Device (Raspberry Pi 5, SD Card, TinyLlama)

``` bash
# .env.local
FLUXIBRI_BACKEND=onnx
INFERENCE_TOKENS_PER_SECOND=0.5   # Measured on Pi 5
TIMEOUT_SAFETY_MARGIN=0.40        # 40% buffer for SD card variability
TIMEOUT_COLD_START_SEC=45         # Slow SD card load
```

**Result**: - Simple: `(25 / 0.5) * 1.40 + 45 = 115s` - Medium:
`(75 / 0.5) * 1.40 + 45 = 255s` - Complex:
`(450 / 0.5) * 1.40 + 45 = 1305s` (⚠️ Consider reducing
COMPLEXITY_COMPLEX_TOKENS)

# # Debugging Timeout Issues

# ## 1. Check Current Configuration

``` bash
# View effective timeout configuration (orchestrator logs at startup)
docker logs fluxibri-orchestrator-1 2>&1 | grep -i "timeout config"

# Check environment variables in orchestrator
docker exec fluxibri-orchestrator-1 env | grep -E "INFERENCE|TIMEOUT|COMPLEXITY"
```

# ## 2. Analyze Worker Logs

``` bash
# Find jobs that timed out
docker logs fluxibri-worker_big-1 2>&1 | grep "🔴 CALLBACK_STOPPED_BY_CONTEXT"

# Look for ctx_cause field (requires context.Cause() debug logging)
docker logs fluxibri-worker_big-1 2>&1 | jq 'select(.ctx_cause != null) | {job_id, ctx_cause, timeout_seconds, duration_ms}'
```

**Example Output**:

``` json
{
  "job_id": "81fee4e2-5264-471f-abbf-c32c81c8d300-attempt2",
  "ctx_cause": "job timeout 38s exceeded",
  "timeout_seconds": 38,
  "duration_ms": 41392
}
```

**Interpretation**: Job took 41.4s but timeout was only 38s → Increase
`TIMEOUT_COLD_START_SEC`

# ## 3. Measure Actual Performance

``` bash
# Test cold start (restart worker first)
docker restart fluxibri-worker_big-1
sleep 5
time ./fluxibri ask "What is 2+2?"

# Test warm start (model already loaded)
time ./fluxibri ask "What is 3+3?"

# Calculate TPS from generation_ms and completion_tokens
docker logs fluxibri-worker_big-1 2>&1 | \
  grep "GENERATION_COMPLETED" | tail -1 | \
  jq '{tps: (.completion_tokens / (.duration_ms / 1000))}'
```

# # Troubleshooting

# ## Issue: All queries timeout

**Symptoms**: - `ctx_cause: "job timeout Xs exceeded"` - `duration_ms`
always exceeds `timeout_seconds`

**Solutions**: 1. Increase `TIMEOUT_COLD_START_SEC` (if first request
fails) 2. Increase `INFERENCE_TOKENS_PER_SECOND` (if measured TPS is
lower) 3. Increase `TIMEOUT_SAFETY_MARGIN` (if timeouts are
intermittent)

# ## Issue: Inconsistent timeouts

**Symptoms**: - Some queries succeed, others timeout randomly - High
variance in `duration_ms` for similar queries

**Solutions**: 1. Increase `TIMEOUT_SAFETY_MARGIN` to 0.30 or 0.40 2.
Check for system resource contention (CPU, memory, I/O) 3. Enable CPU
frequency locking (prevent thermal throttling)

# ## Issue: Timeouts too loose (wasting resources)

**Symptoms**: - Runaway generation (model continues after expected
length) - Timeouts never trigger even for bad queries

**Solutions**: 1. Decrease `TIMEOUT_SAFETY_MARGIN` to 0.10 or 0.15 2.
Reduce `COMPLEXITY_*_TOKENS` for stricter limits 3. Enable `MAX_TOKENS`
limits in model configuration

# # Best Practices

1.  **Measure First, Configure Second**
    - Run benchmark queries on your hardware
    - Calculate actual TPS from logs
    - Use measured values, not defaults
2.  **Start Conservative, Then Optimize**
    - Begin with high safety margins (30-40%)
    - Reduce gradually based on observed stability
    - Monitor timeout rates (should be \< 1% in production)
3.  **Document Your Configuration**
    - Add comments to `.env.local` explaining your values
    - Include hardware specs (CPU model, RAM, storage type)
    - Note date of last measurement
4.  **Monitor and Alert**
    - Set up Prometheus alerts for high timeout rates
    - Track `duration_ms` percentiles (p50, p95, p99)
    - Re-measure TPS after hardware/model changes
5.  **Test Cold Starts Separately**
    - First request after worker restart is always slower
    - Consider pre-warming models at startup
    - Use separate timeouts for warm vs cold starts (future feature)

# # Latent Reasoner Integration

The **latent reasoner** can answer simple queries directly without
invoking the worker cascade, significantly reducing latency for common
queries.

# ## How It Works

1.  **Query Analysis**: Orchestrator analyzes query complexity and
    confidence
2.  **Latent Prediction**: Perceiver model generates answer with
    confidence score
3.  **Threshold Check**: If confidence \>= `LATENT_CONFIDENCE_ACCEPT`,
    answer directly
4.  **Cascade Fallback**: Otherwise, route to worker cascade with full
    timeout

# ## Configuration

``` bash
# Latent Reasoner Configuration
LATENT_CONFIDENCE_ACCEPT=0.65       # Accept latent answers with >65% confidence (0.0-1.0)
LATENT_REASONING_THRESHOLD=0.3      # Enable latent reasoning when heuristic score >0.3
```

# ## Acceptance Threshold Trade-offs

  Threshold   Latent Answer Rate   Cascade Usage   Latency    Accuracy
  ----------- -------------------- --------------- ---------- ---------------------
  **0.60**    \~70% of queries     30%             Very Low   Lower (more errors)
  **0.65**    \~60% of queries     40%             Low        Good (recommended)
  **0.78**    \~40% of queries     60%             Medium     High (default)
  **0.85**    \~20% of queries     80%             High       Very High

**Recommendation**: Start with `0.65` for development, increase to
`0.78` for production if accuracy issues occur.

# ## Example: Simple Math Query

**Query**: "What is 2+2?"

**With LATENT_CONFIDENCE_ACCEPT=0.65**: - Latent confidence: 0.6845 ✅ -
Threshold: 0.65 - **Result**: Answer directly (latency \~50ms, no worker
cascade)

**With LATENT_CONFIDENCE_ACCEPT=0.78** (default): - Latent confidence:
0.6845 ❌ - Threshold: 0.78 - **Result**: Route to cascade (latency
\~5-10s with timeout configuration)

# ## Debugging Latent Acceptance

Check orchestrator logs for latent confidence values:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -i "latent.*confidence\|superseded"
```

**Expected logs**:

``` json
{"level":"info","msg":"LATENT_ANSWER_ACCEPTED","latent_confidence":0.8123,"threshold":0.65}
```

Or if threshold not met:

``` json
{"level":"info","msg":"latent answer superseded by cascade","latent_confidence":0.6845,"threshold":0.78}
```

# # Related Documentation

-   **Root Cause Analysis**:
    `docs/technical/troubleshooting/Worker_Backend_Empty_Output_Investigation.md`
-   **Context Debugging**:
    `docs/technical/debugging/Context_Cancellation_Debugging.md`
-   **Backend Configuration**:
    `docs/technical/architecture/Multi_Backend_Strategy.md`
-   **TLS Configuration**:
    `docs/technical/troubleshooting/TLS_Configuration_Architecture.md`
-   **Latent Reasoner**: `pkg/orchestrator/latent_reasoner.go`

# # Changelog

-   **2025-10-15**: Initial documentation
    - Made all timeout parameters configurable via environment
        variables
    - Added comprehensive examples and debugging guide
    - Removed hardcoded values from
        `pkg/orchestrator/timeout_config.go`
    - Fixed root cause: `TIMEOUT_COLD_START_SEC` not accounting for
        model loading time
    - Added latent reasoner integration section with acceptance
        threshold explanation
