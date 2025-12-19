---
title: "Energy Headers Quick Ref"
summary: "Energy Headers Quick Ref documentation for Fluxibri."
updated: 2025-12-19
---

# # Quick Start

# ## Minimal Energy Budget (Client)

``` bash
**Diagnosis**:

```bash
# Check: What was the actual usage?**Problem**: Returned in 6000ms but SLA was 5000ms

**Solution**:

```bash
# Option 1: Increase SLA
--sla-ms 10000  # was 5000

# Option 2: Reduce output size
--max-tokens 100  # was 256

# Option 3: Request efficiency priority
--energy-priority efficiency  # prefer speed over power
``` debug logs: "selected backend=... actual_power=... mW"
# → Estimated time: query_complexity=0.6 → ~2 sec for CPU

# Solution 1: Increase budget
--energy-budget 75000  # was 50000

# Solution 2: Switch mode to dynamic
--energy-budget 50000; mode=dynamic  # may accept fallback

# Solution 3: Reduce output tokens
--max-tokens 100  # was 256
```tp://api.fluxibri.local:8100/v1/completions \
  -H "X-Energy-Budget: 50000; mode=dynamic" \
  -H "Content-Type: application/json" \
  -d '{"model":"mistral","prompt":"hello","max_tokens":256}'
```

**What it does**: Route query to most energy-efficient backend, up to 50
kW·s.

------------------------------------------------------------------------

# ## With Latency SLA (Client)

``` bash
./fluxibri ask "explain AI" \
  --energy-budget 50000 \
  --sla-ms 5000 \
  --energy-priority latency
```

**What it does**: Find backend ≤ 5000ms latency AND ≤ 50 kW·s energy.

------------------------------------------------------------------------

# ## Check Response Energy (Client)

``` bash
# Response headers:
X-Energy-Used: 12500; backend=llama-cpu; tokens=256; latency-ms=2450
X-Energy-Status: within-budget
X-Energy-Breakdown: tokenize=50; embed=1200; gen=8500; postproc=150
X-Energy-Hint-Next: backend=llama-gpu-adreno; efficiency=3.5

# Parsed output:
echo "Energy: 12.5 kW·s (status: OK)"
echo "Breakdown: gen=8.5kW·s(68%), embed=1.2kW·s(9%), other=1.2kW·s(9%)"
echo "Next run: try llama-gpu-adreno for 3.5 tokens/mW"
```

------------------------------------------------------------------------

# # Request Header Reference

  -------------------------------------------------------------------------------------------------------------------
  Header                     Example                              Purpose                         Required
  -------------------------- ------------------------------------ ------------------------------- -------------------
  `X-Energy-Budget`          `50000; mode=dynamic; sla-ms=5000`   Set energy limit + mode +       No (default:
                                                                  latency SLA                     unlimited)

  `X-Energy-Priority`        `latency; weight=70`                 Optimize for                    No (default:
                                                                  latency/throughput/efficiency   latency)

  `X-Energy-Telemetry-Opt`   `both`                               Control response telemetry      No (default: both)
                                                                  verbosity                       
  -------------------------------------------------------------------------------------------------------------------

# ## X-Energy-Budget Modes

  ------------------------------------------------------------------------
  Mode             Behavior                    Use Case
  ---------------- --------------------------- ---------------------------
  `strict`         Fail (503) if budget        Hard power limits (battery,
                   exceeded                    SLA)

  `dynamic`        Fall back to lower-power    Prefer latency within
                   backend                     budget

  `advisory`       Log warning, allow overrun  Best-effort + monitoring
  ------------------------------------------------------------------------

------------------------------------------------------------------------

# # Response Header Reference

  ---------------------------------------------------------------------------------------------------------------
  Header                 Example                                                   When Present
  ---------------------- --------------------------------------------------------- ------------------------------
  `X-Energy-Used`        `12500; backend=llama-cpu; tokens=256; latency-ms=2450`   Always

  `X-Energy-Status`      `within-budget`                                           Always

  `X-Energy-Breakdown`   `tokenize=50; embed=1200; gen=8500; postproc=150`         If `Telemetry-Opt: in/both`

  `X-Energy-Hint-Next`   `backend=llama-gpu-adreno; efficiency=3.5`                If ≥20% better efficiency
                                                                                   found
  ---------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Common Scenarios

# ## Scenario 1: Mobile Client (Battery-Limited)

**Goal**: Minimize energy, accept slower response

``` bash
curl -X POST http://api.fluxibri.local:8100/v1/completions \
  -H "X-Energy-Budget: 5000; mode=dynamic" \
  -H "X-Energy-Priority: efficiency; weight=100" \
  -d '{"model":"mistral","prompt":"hi","max_tokens":50}'

# Likely response:
# X-Energy-Used: 3200; backend=ollama-tinyLLM
# X-Energy-Status: within-budget
```

**Explanation**:

-   Budget: 5 kW·s (very tight for inference)
-   Priority: efficiency (minimize mW), not latency
-   Result: Routed to TinyLLM (0.5B params), \~1-2 sec response

------------------------------------------------------------------------

# ## Scenario 2: API Gateway (Throughput-Focused)

**Goal**: Process many queries with balanced energy/latency

``` bash
curl -X POST http://api.fluxibri.local:8100/v1/completions \
  -H "X-Energy-Budget: 100000; mode=dynamic" \
  -H "X-Energy-Priority: balanced; weight=50" \
  -H "X-Energy-Telemetry-Opt: out" \
  -d '{"model":"mistral","prompt":"...","max_tokens":256}'

# Likely response:
# X-Energy-Used: 45000; backend=llama-cpu
# X-Energy-Status: within-budget
# (no breakdown to reduce latency)
```

**Explanation**:

-   Budget: 100 kW·s (moderate)
-   Priority: balanced + weight=50 (equal energy/latency importance)
-   Telemetry: `out` (skip breakdown, save \~5ms parsing)
-   Result: Routed to CPU baseline, good latency/energy ratio

------------------------------------------------------------------------

# ## Scenario 3: Research (Debug Mode)

**Goal**: Understand energy breakdown for all queries

``` bash
./fluxibri ask "analyze this data" \
  --energy-budget 200000 \
  --energy-priority throughput \
  --show-energy-breakdown
```

**Output**:

``` bash
Prompt tokens: 8
Completion tokens: 256
---
Energy breakdown:
  Tokenize: 50 mW·s (0.4%)
  Embedding: 1,200 mW·s (9.6%)
  Generation: 8,500 mW·s (68%)
  Postproc: 1,750 mW·s (14%)
  ─────────────────────
  Total: 12,500 mW·s = 12.5 kW·s

Throughput: 256 tokens / 2.45s = 104 tokens/sec
Efficiency: 256 tokens / 12.5 kW·s = 20.5 tokens/kW·s

Hint for next query: try llama-gpu-adreno (3.5 tokens/mW, 40% better)
```

------------------------------------------------------------------------

# # Energy Budget Estimation

# ## Formula

    Energy (mW·s) = Avg Power (mW) × Execution Time (s)

# ## Typical Values

  ------------------------------------------------------------------------
  Scenario         Backend        Avg Power         TTFT      Budget
  ---------------- -------------- ----------------- --------- ------------
  Small query (50  llama-cpu      100 mW            1 sec     5,000 mW·s
  tokens)                                                     

  Medium query     llama-cpu      100 mW            2.5 sec   50,000 mW·s
  (256 tokens)                                                

  Large query      llama-gpu      1000 mW           5 sec     250,000 mW·s
  (1024 tokens)                                               
  ------------------------------------------------------------------------

# ## Calculator

``` bash
# Budget = power (mW) × time (s)
# Example: 100 mW × 2.5 seconds = 250 mW·s

python3 -c "
power_mw = 100
latency_sec = 2.5
budget = power_mw * latency_sec
print(f'Budget: {budget:.0f} mW·s')
"
```

------------------------------------------------------------------------

# # Debugging

# ## Issue: "Budget Exceeded" (Strict Mode)

**Problem**: `X-Energy-Status: insufficient-budget` returned 503

**Diagnosis**:

``` bash
# Check: What was the actual usage?
# → Look for debug logs: "selected backend=... actual_power=... mW"
# → Estimated time: query_complexity=0.6 → ~2 sec for CPU

# Solution 1: Increase budget
--energy-budget 75000  # was 50000

# Solution 2: Switch mode to dynamic
--energy-budget 50000; mode=dynamic  # may accept fallback

# Solution 3: Reduce output tokens
--max-tokens 100  # was 256
```

------------------------------------------------------------------------

# ## Issue: "Status: No Budget Specified"

**Problem**: `**Problem**:`X-Energy-Status: no-budget-specified\`

**Diagnosis**: Client didn't send `X-Energy-Budget` header

**Solution**: Add header

``` bash
-H "X-Energy-Budget: 100000; mode=dynamic"
```

**Diagnosis**: Client didn't send `X-Energy-Budget` header

**Solution**: Add header

``` bash
-H "X-Energy-Budget: 100000; mode=dynamic"
```

------------------------------------------------------------------------

# ## Issue: Latency SLA Missed

**Problem**: `X-Energy-Status: sla-missed`

**Diagnosis**: Returned in 6000ms but SLA was 5000ms

**Solution**:

``` bash
# Option 1: Increase SLA
--sla-ms 10000  # was 5000

# Option 2: Reduce output size
--max-tokens 100  # was 256

# Option 3: Request efficiency priority
--energy-priority efficiency  # prefer speed over power
```

------------------------------------------------------------------------

# # Monitoring Query

# ## View Energy Metrics (Prometheus)

``` bash
curl http://orchestrator:9000/metrics | grep energy_
```

**Key Metrics**:

``` bash
energy_used_mw_s_bucket{backend="llama_cpu",le="10000"} 150
energy_used_mw_s_bucket{backend="llama_cpu",le="50000"} 890
energy_budget_honored{mode="dynamic"} 0.98  # 98% honored
backend_efficiency_tokens_per_mw{backend="llama_gpu"} 3.5
```

# ## Check Backend Selector Decision

``` bash
# Enable debug logging
export LOG_LEVEL=debug

./fluxibri ask "query" --energy-budget 50000

# Look for:
# DEBUG: energy: query_complexity=0.65, budget=50000, priority=latency
# DEBUG: energy: backend_scores: llama-cpu=0.8, llama-gpu=0.6, ollama=0.4
# INFO:  energy: selected backend=llama-cpu (score=0.8)
```

------------------------------------------------------------------------

# # Header Limits (Validation)

  -----------------------------------------------------------------------
  Constraint                  Limit             Behavior
  --------------------------- ----------------- -------------------------
  Max budget                  999,999,999 mW·s  Reject if exceeded

  Min budget                  1 mW·s            Reject if zero/negative

  Invalid mode                (any)             Reject with 400

  Missing backend field in    N/A               Treat as malformed
  `X-Energy-Used`                               response

  `sla-ms` \< estimated TTFT  N/A               Reject with 400
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # Reference Links

-   **Full Spec**: `docs/2_how-to/guides/Energy_API_Headers.md`
-   **Architecture**:
    `../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md`
-   **HTTP RFC**: [RFC 7231](https://httpwg.org/specs/rfc7231.html)
-   **Backend Selection**: `pkg/orchestrator/backend_selector.go`
