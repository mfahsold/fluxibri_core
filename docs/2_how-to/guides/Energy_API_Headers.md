---
title: "Energy API Headers"
summary: "Energy API Headers documentation for Fluxibri."
updated: 2025-12-19
---

# # Overview

This guide defines custom HTTP headers for Fluxibri's energy-aware
inference system. These headers enable clients to communicate energy
constraints, and allow the orchestrator to respond with energy
efficiency metrics and hints for intelligent backend selection.

# # Design Principles

1.  **Standards Compliance**: Follow RFC 7231 (HTTP/1.1 Semantics)
    conventions for header naming and format
2.  **Minimalism**: Headers provide actionable data, not verbose
    telemetry
3.  **Bidirectional**: Request headers (client → orchestrator) and
    response headers (orchestrator → client)
4.  **Backward Compatibility**: Non-critical headers use conservative
    defaults
5.  **Performance**: Minimal parsing overhead; binary-safe encoding
    where practical

# # Request Headers (Client → Orchestrator)

# ## X-Energy-Budget (Request Header)

**Format**:
`X-Energy-Budget: <milliwatt-seconds> [; mode=<mode>] [; sla-ms=<milliseconds>]`

**Example**:

    X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000

**Purpose**: Communicate energy constraints for inference execution.

**Parameters**: - **Value (integer)**: Total energy budget in mW·s
(milliwatt-seconds) - Range: 1--999,999,999 mW·s - Represents: mW of
power × seconds of execution time - Example: 50,000 = 100 mW for 500
seconds - **mode**: Energy management strategy - `strict`: Fail if
energy budget exceeded (no fallback) - `dynamic` (default): Switch to
lower-power backends if primary exceeds budget - `advisory`: Log
warnings; allow overrun (best-effort) - **sla-ms**: Latency SLA in
milliseconds (optional) - Orchestrator balances energy vs. latency when
both specified - Default: No SLA (energy-only optimization)

**Validation Rules**: - If `sla-ms` \< estimated minimum latency for
given query complexity, return `400 Bad Request` - Negative or zero
values rejected with `400 Bad Request` - Invalid mode values rejected
with `400 Bad Request`

**Orchestrator Behavior**: - Parse header; extract budget + mode + SLA -
Estimate query complexity (0.0--1.0 scale) - Select backend matching:
energy budget + latency SLA - If no backend satisfies both
constraints: - `strict`: Return `503 Service Unavailable` with
`X-Energy-Status: insufficient-budget` - `dynamic`: Retry with next-best
backend (lower energy, may exceed SLA) - `advisory`: Route to optimal
backend; set `X-Energy-Status: budget-exceeded`

------------------------------------------------------------------------

# ## X-Energy-Priority (Request Header)

**Format**: `X-Energy-Priority: <priority> [; weight=<0-100>]`

**Example**:

    X-Energy-Priority: latency; weight=70

**Purpose**: Signal optimization preference when energy budget allows.

**Values**: - `latency` (default): Minimize time-to-first-token (TTFT) -
`throughput`: Maximize tokens/second (batch efficiency) - `efficiency`:
Minimize energy per token (lowest power CPU/GPU) - `balanced`: Weighted
average (configurable via weight)

**weight (0--100)**: Relative importance of priority vs. energy budget -
0: Energy budget is absolute constraint - 50 (default): Equal weight -
100: Ignore energy budget if priority improves 50%+

**Orchestrator Behavior**: - If weight \< 50: Enforce energy budget
strictly; use priority as tiebreaker - If weight ≥ 50: May exceed budget
up to 50% if priority improves ≥ weight %

------------------------------------------------------------------------

# ## X-Energy-Telemetry-Opt (Request Header)

**Format**: `X-Energy-Telemetry-Opt: in | out | both | none`

**Example**:

    X-Energy-Telemetry-Opt: both

**Purpose**: Control granularity of energy metrics in response headers.

**Values**: - `in`: Include input-stage metrics (embedding,
tokenization) - `out`: Include output-stage metrics (generation,
post-processing) - `both` (default): Full telemetry - `none`: Minimal
overhead; omit telemetry headers

**Use Case**: Clients with strict latency requirements can disable
telemetry to reduce header parsing.

------------------------------------------------------------------------

# # Response Headers (Orchestrator → Client)

# ## X-Energy-Used (Response Header)

**Format**:
`X-Energy-Used: <total-mw-s>; backend=<name>; tokens=<count>; latency-ms=<ms>`

**Example**:

    X-Energy-Used: 12500; backend=llama-cpu; tokens=256; latency-ms=2450

**Purpose**: Report actual energy consumption for request.

**Fields**: - **total-mw-s**: Total energy used (milliwatt-seconds) ---
required - **backend**: Backend identifier (llama-cpu, llama-gpu, llama-rpc,
etc.) - **tokens**: Output tokens generated - **latency-ms**: End-to-end
latency

**Precision**: Integer values only; no floating-point ambiguity

**Semantics**: - Energy = backend power draw (avg mW) × execution time
(s) - Excludes network I/O, orchestrator overhead - Measured via
backend's native telemetry (psutil, /proc, etc.)

------------------------------------------------------------------------

# ## X-Energy-Status (Response Header)

**Format**: `X-Energy-Status: <status> [; reason=<reason>]`

**Example**:

    X-Energy-Status: within-budget; reason=selected-llama-cpu
    X-Energy-Status: budget-exceeded; reason=fell-back-to-higher-power-backend

**Purpose**: Inform client whether energy budget was satisfied.

**Values**: - `within-budget`: Used energy ≤ requested budget (request
header mode: any) - `budget-exceeded`: Used energy \> requested budget -
Occurs when: dynamic mode selected lower-latency backend, or advisory
mode logged warning - `insufficient-budget`: No backend could satisfy
budget (strict mode only) - `no-budget-specified`: X-Energy-Budget
header absent (default routing applied) - `sla-missed`: Used latency \>
requested SLA, but within energy budget

**reason**: Human-readable explanation (optional)

**HTTP Status Codes**: - 200 OK: Any X-Energy-Status; client should
check header - 503 Service Unavailable:
`X-Energy-Status: insufficient-budget` (strict mode)

------------------------------------------------------------------------

# ## X-Energy-Breakdown (Response Header --- Optional)

**Format**:
`X-Energy-Breakdown: tokenize=<mw-s>; embed=<mw-s>; gen=<mw-s>; postproc=<mw-s>`

**Example**:

    X-Energy-Breakdown: tokenize=50; embed=1200; gen=8500; postproc=150

**Purpose**: Granular energy attribution for ML pipeline stages.

**Conditions**: - Only present if request header
`X-Energy-Telemetry-Opt: in` or `X-Energy-Telemetry-Opt: both` - Omitted
if telemetry cost \> 1% of inference latency

**Fields**: - **tokenize**: Input tokenization + vocab lookup -
**embed**: Embedding projection (if applicable) - **gen**: Token
generation (main inference loop) - **postproc**: Output post-processing,
logit sampling

**Sum Rule**:
`sum(tokenize, embed, gen, postproc) ≥ X-Energy-Used.total-mw-s - 5%`

------------------------------------------------------------------------

# ## X-Energy-Hint-Next (Response Header --- Optional)

**Format**:
`X-Energy-Hint-Next: backend=<name>; efficiency=<tokens-per-mw>`

**Example**:

    X-Energy-Hint-Next: backend=llama-gpu-adreno; efficiency=3.5

**Purpose**: Recommend backend for similar queries to improve
caching/batching.

**Fields**: - **backend**: Suggested backend for next query of similar
type - **efficiency**: Tokens generated per milliwatt (higher = better)

**Logic**: - Computed post-request:
`efficiency = output_tokens / energy_used_mw` - Only sent if efficiency
is 20%+ better than currently routed backend - Cached by client for 1
minute or until similar query arrives

**Example Use**:

    Request 1:  query_complexity=0.6 → routed to llama-cpu
    Response 1: X-Energy-Hint-Next: backend=llama-gpu-adreno; efficiency=3.5

    Request 2:  (30 seconds later) query_complexity=0.62 → client uses hint, routes to GPU
                → saves 40% energy vs. CPU fallback

------------------------------------------------------------------------

# ## X-Energy-Carbon (Response Header --- Optional, Future)

**Format**:
`X-Energy-Carbon: <g-co2>; grid=<grid-mix-id>; region=<region>`

**Example**:

    X-Energy-Carbon: 4.2; grid=us-west-2-2025-10-23; region=oregon

**Purpose**: Report carbon footprint of inference (future green SLA
support).

**Fields**: - **g-co2**: CO₂ emissions in grams (calculated from energy
× grid carbon intensity) - **grid**: Grid mix identifier (timestamp +
region) - **region**: Geographic region for grid carbon tracking

**Status**: Proposed; not yet implemented. Requires integration with
grid carbon APIs.

------------------------------------------------------------------------

# # Implementation Checklist

# ## Orchestrator (pkg/orchestrator/http_handler.go)

-   [ ] Parse `X-Energy-Budget`, `X-Energy-Priority`,
    `X-Energy-Telemetry-Opt` from request
-   [ ] Validate parameters; reject invalid values with 400
-   [ ] Query backend selector with energy constraints
-   [ ] Execute inference via selected backend
-   [ ] Measure energy consumption via backend telemetry
-   [ ] Populate response headers: `X-Energy-Used`, `X-Energy-Status`,
    `X-Energy-Breakdown` (optional)
-   [ ] Compute and send `X-Energy-Hint-Next` if beneficial
-   [ ] Log telemetry to Prometheus:
    - `energy_used_mw_s{backend, query_complexity_bucket}`
    - `energy_budget_honored{mode, compliance}`
    - `backend_efficiency_tokens_per_mw{backend}`

# ## Client (fluxibri CLI, context_builder)

-   [ ] Accept `--energy-budget` flag (mW·s)

-   [ ] Accept `--energy-priority` flag (latency \| throughput \|
    efficiency \| balanced)

-   [ ] Accept `--sla-ms` flag (milliseconds)

-   [ ] Serialize to headers; include in POST request

-   [ ] Parse response headers; display energy report

-   [ ] Cache `X-Energy-Hint-Next` recommendations

-   [ ] Example CLI:

    ``` bash
    ./fluxibri ask "explain quantum computing" \
      --energy-budget 50000 \
      --energy-priority latency \
      --sla-ms 5000 \
      --show-energy-breakdown

# Output:
# Energy Used: 12.5 kW·s (llama-cpu)
# Status: within-budget
# Breakdown: gen=8.5kW·s (68%), embed=1.2kW·s (9%), tokenize=50W·s (0.4%)
    ```

# ## Testing (cmd/tests/energy_headers_test.go)

-   [ ] Unit tests: Parse/serialize headers without errors
-   [ ] Integration tests: Energy budget honored in dynamic mode
-   [ ] Regression tests: Non-energy requests unaffected (backward
    compat)
-   [ ] Edge cases:
    - Zero budget (should reject 400)
    - Budget exceeded in strict mode (should return 503)
    - Invalid mode (should reject 400)
    - Missing X-Energy-Used in response (should error)

------------------------------------------------------------------------

# # Standards Compliance

# ## RFC 7231 Conformance

-   Header names: PascalCase with "X-" prefix (non-standard convention;
    registered via IANA if standardized)
-   Header values: Token syntax (alphanumeric + dash) or quoted strings
    for reason
-   Parameter syntax: `; key=value` format (RFC 2822 style, common in
    HTTP)
-   Validation: Reject non-conforming headers at parse time

# ## Content-Negotiation Pattern

-   Similar to `Accept`, `Accept-Encoding` (RFC 7231 Section 5.3)
-   Client signals preferences; server responds with actual used
-   No 406 Not Acceptable needed (energy management is advisory)

------------------------------------------------------------------------

# # Example Request/Response Cycle

# ## Request

``` http
POST /v1/completions HTTP/1.1
Host: api.fluxibri.local:8100
Content-Type: application/json
X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000
X-Energy-Priority: latency; weight=60
X-Energy-Telemetry-Opt: both

{
  "model": "mistral-7b",
  "prompt": "Explain quantum entanglement",
  "max_tokens": 256
}
```

# ## Response

``` http
HTTP/1.1 200 OK
Content-Type: application/json
X-Energy-Used: 12500; backend=llama-cpu; tokens=256; latency-ms=2450
X-Energy-Status: within-budget; reason=selected-llama-cpu
X-Energy-Breakdown: tokenize=50; embed=1200; gen=8500; postproc=150
X-Energy-Hint-Next: backend=llama-gpu-adreno; efficiency=3.5
Vary: X-Energy-Budget, X-Energy-Priority

{
  "id": "cmpl-123abc",
  "model": "mistral-7b",
  "choices": [
    {
      "text": "Quantum entanglement is a phenomenon where...",
      "finish_reason": "length"
    }
  ],
  "usage": {
    "prompt_tokens": 8,
    "completion_tokens": 256,
    "total_tokens": 264
  }
}
```

------------------------------------------------------------------------

# # Monitoring & Observability

# ## Prometheus Metrics

``` golang
// Energy usage distribution
energy_used_mw_s{backend, query_complexity_bucket}

// Budget compliance rate
energy_budget_honored{mode}

// Backend efficiency (tokens per milliwatt)
backend_efficiency_tokens_per_mw{backend}

// Energy status distribution
energy_status_total{status}

// Priority-based latency tradeoffs
energy_priority_latency_vs_efficiency{priority}
```

# ## Logging

    DEBUG: energy: parsed request headers budget=50000 priority=latency sla=5000
    INFO:  energy: selected backend=llama-cpu complexity=0.65 efficiency=3.2
    DEBUG: energy: breakdown tokenize=50 embed=1200 gen=8500 postproc=150
    INFO:  energy: response status=within-budget used=12500 hint=llama-gpu-adreno

------------------------------------------------------------------------

# # Future Extensions

1.  **X-Energy-Carbon**: CO₂ footprint tracking (requires grid carbon
    API)
2.  **X-Energy-Batch**: Request batching hints for improved efficiency
3.  **X-Energy-SLA-Strict**: Enforce SLA over energy (inverse mode)
4.  **X-Hardware-Preference**: Client signals GPU/CPU/TPU preference
5.  **X-Energy-Reserve**: Request remaining budget after inference (for
    sequential calls)

------------------------------------------------------------------------

# # References

-   RFC 7231: HTTP/1.1 Semantics and Content
    (https://httpwg.org/specs/rfc7231.html)
-   RFC 2822: Internet Message Format (parameter syntax)
-   IANA HTTP Field Name Registry:
    https://www.iana.org/assignments/http-fields/
-   Fluxibri Architecture:
    `../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md`
-   Green Computing Standards: Wikipedia (power efficiency benchmarks)
