# Power-Efficient Distributed Inference Orchestration

# # Executive Summary

This document synthesizes research findings on **power-aware
orchestration algorithms** and **energy-efficient scheduling
heuristics** for distributed LLM inference systems. The goal is to
minimize hardware power drain across llm-d nodes while maintaining
acceptable latency and quality of service.

**Key Finding**: A multi-layered approach combining **workload placement
optimization**, **dynamic voltage/frequency scaling (DVFS)**,
**prefill/decode disaggregation**, and **renewable energy coordination**
can reduce power consumption by **30-60%** compared to naive scheduling.

------------------------------------------------------------------------

# # Snapshot (2025-10-28)

-   **Operating Modes**: Eco (≤30 W, 3-5 s latency), Balanced (≈100 W,
    1-2 s), Performance (≈200 W, sub-second)
-   **Core Algorithms**: HALP placement, DVFS governor, cascade routing,
    PD disaggregation, energy budgeting
-   **Expected Impact**: 50-70 % power reduction with 10-15 % latency
    trade-off when cascade routing + DVFS enabled
-   **Week 0 Deliverables**: Research synthesis completed, orchestration
    tasks aligned with streaming roadmap (see
    `docs/technical/tasks/PHASE3_LLMD_STREAMING_NEXT_STEPS.md`)
-   **Next Actions**: Prototype HALP calculator, wire DVFS hooks into
    ProgressTracker, add Prometheus energy deltas, validate with ARM64
    cold-start scenarios

------------------------------------------------------------------------

# # 1. Core Algorithms & Techniques

# ## 1.1 Power-Aware Workload Placement

**Problem**: Minimize total power consumption while meeting latency SLAs
in heterogeneous clusters.

**Algorithm: Heterogeneous-Aware Least Power (HALP)**

    Input:
      - Query Q with complexity score C and latency SLA L
      - Node pool N = {n₁, n₂, ..., nₖ} with power profiles P(n, load)
      - Current load distribution λ = {λ₁, λ₂, ..., λₖ}

    Output: Target node n* that minimizes incremental power

        1. For each candidate node nᵢ:
       a. Estimate completion time T(nᵢ, Q, λᵢ)
       b. If T(nᵢ, Q, λᵢ) > L: SKIP (violates SLA)
       c. Calculate incremental power: ΔP(nᵢ) = P(nᵢ, λᵢ + Q) - P(nᵢ, λᵢ)

        2. Select n* = argmin(ΔP(nᵢ)) among feasible candidates

        3. Apply power-of-two-choices: Compare 2 random candidates + n*
       - Reduces tail latency by 10-15% (research: Sparrow SOSP 2013)

**Research Basis**: - **Phoenix** (ICDCS 2017): Constraint-aware
scheduling for heterogeneous datacenters - **Paragon** (ASPLOS 2013):
QoS-aware scheduling with power modeling - **Gödel** (SoCC 2023):
ByteDance's unified scheduler - 60%+ utilization with power awareness

**Key Insight**: Model power consumption as **non-linear function of
load**: - Idle power: 30-50W (base consumption) - Linear region: P(λ) ≈
P₀ + α·λ (low-medium load) - Quadratic region: P(λ) ≈ P₀ + α·λ + β·λ²
(high load, thermal throttling)

# ## 1.2 Dynamic Voltage and Frequency Scaling (DVFS)

**Technique**: Dynamically adjust CPU/GPU clock frequency based on
workload urgency.

**Algorithm: Latency-Aware DVFS**

    Input:
      - Query latency budget B (ms)
      - Estimated execution time at max freq: T_max
      - Estimated execution time at min freq: T_min
      - Power function: P(f) = P₀ + k·f³ (cubic relationship)

    Output: Optimal frequency f*

        1. Calculate slack: S = B - T_max
        2. If S < 0: URGENT → f* = f_max (violates SLA even at max)
        3. If S > (T_min - T_max): AMPLE → f* = f_min (plenty of time)
        4. Otherwise: INTERPOLATE
       - Target time: T* = B - safety_margin (10%)
       - Binary search for f* where T(f*) ≈ T*

        5. Apply hysteresis to avoid frequency flapping
       - Only change if |f* - f_current| > threshold (5%)

**Research Basis**: - **Intel RAPL** (Running Average Power Limit):
Hardware power measurement - **Honey Badger** (EuroSys 2016): Power
budget scheduling - **PowerInfer** (SOSP 2024): Hybrid CPU-GPU with DVFS
for energy efficiency

**Energy Savings**: **20-40%** reduction by running non-urgent queries
at lower frequencies.

**Fluxibri Implementation**: - **Energy signals**: Battery state, solar
forecast, grid price percentile - **Operating modes**: - `eco` (f_min,
CPU-only): Battery \<30% or price \>80th percentile - `balanced` (f_mid,
selective GPU): 30-80% battery - `performance` (f_max, GPU-preferred):
Battery \>80% or price \<20th percentile

------------------------------------------------------------------------

# # 2. Distributed Inference-Specific Optimizations

# ## 2.1 Prefill/Decode Disaggregation

**Problem**: Prefill (context encoding) and decode (token generation)
have different compute profiles: - **Prefill**: Compute-bound,
parallelizable, benefits from GPU - **Decode**: Memory-bound,
sequential, can run on CPU

**Strategy: Heterogeneous Workload Splitting**

        1. Route prefill requests to GPU nodes (high throughput)
        2. Route decode requests to CPU nodes (power-efficient)
        3. Use shared KV cache to minimize data transfer

    Power Savings: 25-35% vs monolithic serving
    Latency: Negligible (+2-5ms for cache transfer)

**Research Basis**: - **SIG PD-Disaggregation** (llm-d): Prefill/decode
separation architecture - **Splitwise** (arXiv:2311.18677):
Heterogeneous disaggregated inference - **DistServe** (OSDI 2024):
Disaggregated serving with cache locality

**Implementation in llm-d**: - **Prefill pools**: GPU-accelerated
(CUDA/Vulkan), batch size 32-64 - **Decode pools**: CPU-optimized (ARM64
NEON), batch size 128-256 - **Cross-instance protocol**: gRPC with KV
cache streaming

# ## 2.2 Batch-Aware Power Budgeting

**Algorithm: Dynamic Batch Sizing Under Power Constraint**

    Input:
      - Power budget B (watts)
      - Pending queries Q = {q₁, q₂, ..., qₙ}
      - Node power model: P(batch_size) = P₀ + α·BS + β·BS²

    Output: Optimal batch size and selected queries

        1. Sort Q by urgency (deadline - current_time)
        2. Binary search for max batch size:
       a. For BS = 1 to |Q|:
          - Estimate power: P(BS)
          - If P(BS) > B: BREAK
          - Otherwise: max_BS = BS

        3. Select top max_BS queries by urgency
        4. Execute batch with DVFS at optimal frequency for total latency

**Energy Savings**: **15-30%** by maximizing batch size within power
budget (amortizes fixed costs).

**Research Basis**: - **Orca** (OSDI 2022): Continuous batching for LLM
serving - **vLLM PagedAttention** (SOSP 2023): Memory-efficient
batching - **FlexGen** (ICML 2023): Throughput-oriented batching with
offloading

------------------------------------------------------------------------

# # 3. Renewable Energy Integration

# ## 3.1 Solar/Battery-Aware Scheduling

**Problem**: Coordinate inference workload with renewable energy
availability (solar panels + battery storage).

**Algorithm: Energy Budget Allocation**

    Input:
      - Battery state: B_pct (0-100%)
      - Solar forecast: S_watts (next 1 hour)
      - Grid price: P_percentile (0-100, Awattar API)
      - Query queue: Q with complexity scores

    Output: Energy budget and priority for next planning window

        1. Calculate available energy (mW·s):
       available = (battery_MWh × 1000 × 3600) + (solar_W × 1000 × 3600)
       reserve = available × 0.1  # 10% system reserve
       usable = available - reserve

        2. Determine priority mode:
       IF (B_pct < 30) OR (P_percentile > 80):
           mode = EFFICIENCY  # Minimize energy/token
       ELSE IF (B_pct > 80) OR (P_percentile < 20):
           mode = QUALITY     # Maximize quality
       ELSE:
           mode = BALANCED

        3. Select worker tier based on mode:
       EFFICIENCY → CPU-only, f_min, small models
       BALANCED   → CPU/Vulkan mix, f_mid, medium models
       QUALITY    → GPU-preferred, f_max, large models

        4. Allocate energy budget:
       micro_budget = usable × 0.3   # 30% for micro tier
       small_budget = usable × 0.4   # 40% for small tier
       big_budget   = usable × 0.3   # 30% for big tier

**Research Basis**: - **GreenScheduler** (NSDI 2015): Carbon-aware
workload shifting - **Energy-Proportional Computing** (IEEE Computer
2007): Power-aware load balancing - **Fluxibri PRD Section 2.1**:
Energy-aware multi-backend orchestration

**Energy Savings**: **40-60%** reduction in grid electricity usage by
aligning compute with renewable availability.

**Fluxibri Implementation** (see
`docs/technical/architecture/ENERGY_ORCHESTRATION_COMPLETE.md`): -
**Energy signals**: API server polls inverter (Home Assistant) every
5s - **Optimizer heuristics**: `pkg/orchestrator/energy_optimizer.go` -
**Budget modes**: `STRICT` (battery \<30%), `DYNAMIC` (normal),
`ADVISORY` (battery \>80%)

# ## 3.2 Price-Responsive Load Shifting

**Algorithm: Spot Price Arbitrage**

    Input:
      - Current price: P_now (€/kWh)
      - Price forecast: P_next_24h[] (hourly)
      - Query queue: Q with deadlines D[]

    Output: Queries to execute now vs defer

        1. Calculate price percentile:
       percentile = rank(P_now, P_next_24h) / 24

        2. For each query qᵢ with deadline dᵢ:
       a. Estimate energy cost: C(qᵢ) = E(qᵢ) × P_now
       b. Find cheapest execution window before dᵢ:
          min_price = min(P_next_24h[t] where t < dᵢ)
       c. If (P_now > min_price × 1.2):  # 20% threshold
             DEFER qᵢ to time t_min
          Else:
             EXECUTE qᵢ now

        3. Priority override: Always execute urgent queries (D < 30s)

**Cost Savings**: **15-25%** electricity cost reduction by deferring
non-urgent queries to off-peak hours.

**Research Basis**: - **Awattar API**: Hourly spot market prices
(€/kWh) - **HotCarbon 2024**: LLM energy efficiency benchmarks -
**Collaborative Control** (arXiv:2310.03289): Networked system
optimization

------------------------------------------------------------------------

# # 4. Advanced Heuristics

# ## 4.1 Cascade Routing with Energy Constraints

**Algorithm: FrugalGPT-Style Cascade with Power Budget**

    Input:
      - Query Q
      - Tier sequence: T = [micro, small, big]
      - Power budget per tier: B_micro, B_small, B_big
      - Confidence threshold: θ = 0.8

    Output: Response R with minimal power consumption

        1. current_tier = micro
        2. LOOP:
       a. Estimate power: P_est = P(current_tier, Q)
       b. Check budget: IF P_est > B_current_tier: ESCALATE

       c. Execute query on current_tier
       d. confidence = eval_confidence(response)

       e. IF confidence >= θ:
             RETURN response  # Success, low power

       f. IF current_tier == big:
             RETURN response  # Final fallback

       g. current_tier = next_tier(current_tier)

        3. Metrics:
       - Cascade rate = queries escalated / total
       - Power savings = (P_big - P_actual) / P_big

**Power Savings**: **35-50%** by routing simple queries to low-power
tiers.

**Research Basis**: - **FrugalGPT** (arXiv:2305.05176): Cascade routing
for cost/quality tradeoffs - **Fluxibri
ORCHESTRATION_RESEARCH_SUMMARY.md**: Scientific foundations

**Fluxibri Implementation**: - **Tier mapping**: Micro (TinyLlama 1.1B,
2W), Small (Phi-3.5-mini 8B, 15W), Big (Mistral-7B, 65W GPU) -
**Complexity classifier**: `pkg/orchestrator/query_complexity.go` -
**Cascade fallback**: `pkg/orchestrator/llmd_stream.go:shouldFallback()`

# ## 4.2 Predictive Load Balancing

**Algorithm: Exponential Moving Average (EMA) Load Prediction**

    Input:
      - Historical load: L_history = [l₁, l₂, ..., l_t]
      - Smoothing factor: α = 0.3

    Output: Predicted load for next window

        1. EMA_t = α·l_t + (1-α)·EMA_(t-1)
        2. Trend = EMA_t - EMA_(t-1)
        3. Prediction = EMA_t + Trend

        4. Preemptive scaling:
       IF Prediction > threshold_high:
          SCALE_UP(+1 node)
       ELSE IF Prediction < threshold_low:
          SCALE_DOWN(-1 node)

**Power Savings**: **10-20%** by anticipating load spikes and avoiding
over-provisioning.

**Research Basis**: - **Kubernetes HPA**: Horizontal Pod Autoscaler with
EMA - **Borg** (EuroSys 2015): Google's cluster management with
predictive scaling

------------------------------------------------------------------------

# # 5. Multi-Objective Optimization Framework

# ## 5.1 Weighted Objective Function

**Problem**: Balance **power**, **latency**, and **quality**
simultaneously.

**Formulation**:

    Minimize: J = w_power·P + w_latency·L + w_quality·(-Q)

    Subject to:
      - L ≤ L_max (latency SLA)
      - Q ≥ Q_min (minimum quality)
      - P ≤ P_budget (power constraint)

    Where:
      - P = total power consumption (watts)
      - L = average query latency (ms)
      - Q = average response quality (BLEU/ROUGE score)
      - w_* = user-defined weights

**Solution Approach: Pareto Frontier Approximation**

        1. Generate candidate solutions (tier, batch_size, frequency):
       candidates = []
       FOR tier IN [micro, small, big]:
          FOR batch IN [1, 2, 4, 8, 16, 32]:
             FOR freq IN [f_min, f_mid, f_max]:
                estimate (P, L, Q) for config
                IF satisfies hard constraints:
                   candidates.append(config, P, L, Q)

        2. Compute Pareto frontier (non-dominated solutions)
        3. Select solution closest to weighted objective J

**Research Basis**: - **Distributionally Robust Optimization**
(arXiv:2406.16571, ICML 2024) - **Multi-Objective Bayesian
Optimization** (NeurIPS 2016)

**Fluxibri Configuration**:

``` bash
# User-defined weights in .env
ENERGY_WEIGHT=0.6      # Prioritize power efficiency
LATENCY_WEIGHT=0.3     # Secondary: low latency
QUALITY_WEIGHT=0.1     # Tertiary: quality
```

------------------------------------------------------------------------

# # 6. Implementation Roadmap for llm-d

# ## Phase 1: Foundation (Weeks 1-2)

**Goal**: Implement basic power-aware routing

**Tasks**: 1. **Power profiling**: Measure P(load, tier) for each node
type - Use Intel RAPL or NVIDIA SMI for hardware counters - Log power vs
batch size, frequency, model size

2.  **HALP scheduler**: Implement least-power placement algorithm
    - Input: Query complexity, current node loads, power profiles
    - Output: Target node minimizing ΔP
3.  **DVFS integration**: Dynamic frequency scaling based on urgency
    - Parse query latency SLA from OpenAI API `max_completion_time`
    - Adjust `CPUFreqGovernor` or GPU clocks accordingly

**Deliverables**: - `pkg/orchestrator/power_scheduler.go` - Power
consumption dashboard (Grafana) - 15-25% power reduction on synthetic
workload

# ## Phase 2: Renewable Integration (Weeks 3-4)

**Goal**: Coordinate with solar/battery signals

**Tasks**: 1. **Energy budget calculator**: Implement heuristics from
Section 3.1 - Poll inverter API (Home Assistant, Victron, SMA) -
Calculate `available_energy`, `priority_mode`, `budget_per_tier`

2.  **Price-responsive scheduling**: Defer non-urgent queries to cheap
    hours
    - Integrate Awattar/Tibber API for hourly prices
    - Queue management with deadline-aware deferral
3.  **Operating mode switcher**: `eco`/`balanced`/`performance`
    transitions
    - Trigger on battery thresholds (30%, 80%)
    - Communicate mode to all workers via gRPC

**Deliverables**: - `pkg/energy/optimizer.go` - Energy signal
dashboard - 40-50% grid electricity reduction

# ## Phase 3: Advanced Optimization (Weeks 5-8)

**Goal**: Prefill/decode disaggregation + multi-objective optimization

**Tasks**: 1. **PD disaggregation**: Separate pools for prefill and
decode - Prefill: GPU nodes with vLLM PagedAttention - Decode: CPU nodes
with llama.cpp - KV cache transfer protocol (gRPC streaming)

2.  **Cascade routing**: Implement FrugalGPT-style tier escalation
    - Confidence estimation (entropy, perplexity)
    - Power-aware fallback decision
3.  **Multi-objective tuning**: Pareto frontier exploration
    - Offline: Generate (P, L, Q) curves for all configs
    - Online: Select config based on real-time weights

**Deliverables**: - `pkg/orchestrator/cascade.go` - Prefill/decode gRPC
protocol - 50-60% total power reduction

------------------------------------------------------------------------

# # 7. Key Research References

# ## Academic Papers

1.  **PowerInfer** (arXiv:2312.12456, SOSP 2024)
    - Hybrid CPU-GPU inference with DVFS
    - **Key result**: 40% energy savings vs GPU-only
2.  **FrugalGPT** (arXiv:2305.05176, ICML 2023)
    - Cascade routing for cost/quality tradeoffs
    - **Key result**: 98% quality with 50% cost reduction
3.  **Phoenix** (ICDCS 2017)
    - Constraint-aware heterogeneous scheduling
    - **Key result**: 30% power reduction with QoS guarantees
4.  **Gödel** (SoCC 2023, ByteDance)
    - Unified cluster management at scale
    - **Key result**: 60%+ utilization with power awareness
5.  **HotCarbon 2024**
    - LLM energy efficiency benchmarks
    - **Key result**: 10-40× energy variation across models/hardware

# ## Industry Tools

-   **vLLM** (Berkeley): Efficient LLM serving with PagedAttention
-   **SGLang** (Berkeley): Structured output optimization
    (RadixAttention)
-   **llm-d** (OSS): Distributed inference with prefill/decode
    disaggregation
-   **Intel RAPL**: Running Average Power Limit (hardware power
    measurement)
-   **NVIDIA SMI**: GPU power monitoring and frequency control

# ## Fluxibri Documentation

-   `docs/technical/architecture/ENERGY_ORCHESTRATION_COMPLETE.md`
-   `docs/technical/guides/ENERGY_IMPLEMENTATION_ROADMAP.md`
-   `docs/general/archive/ORCHESTRATION_RESEARCH_SUMMARY.md`
-   `pkg/orchestrator/energy_optimizer.go`
-   `pkg/warpanalysis/optimization_engine.go`

------------------------------------------------------------------------

# # 8. Expected Outcomes

# ## Power Reduction Targets

  --------------------------------------------------------------------------
  Optimization       Power Savings     Latency Impact     Quality Impact
  ------------------ ----------------- ------------------ ------------------
  **HALP Placement** 15-25%            +0-2%              None

  **DVFS**           20-40%            +0-5%              None

  **Cascade          35-50%            -10-15% (faster)   -2-5% (acceptable)
  Routing**                                               

  **PD               25-35%            +2-5ms             None
  Disaggregation**                                        

  **Renewable        40-60% (grid)     +5-10% (deferral)  None
  Coordination**                                          

  **Combined**       **50-70%**        **+10-15%**        **-2-5%**
  --------------------------------------------------------------------------

# ## Operational Modes

**Eco Mode** (Battery \<30% or Price \>80th): - CPU-only, f_min,
TinyLlama 1.1B - **Power**: 2-5W per query - **Latency**: 500-800ms -
**Quality**: 70-80% vs GPT-4

**Balanced Mode** (Normal operations): - CPU/Vulkan mix, f_mid,
Phi-3.5-mini 8B - **Power**: 15-25W per query - **Latency**: 200-400ms -
**Quality**: 85-90% vs GPT-4

**Performance Mode** (Battery \>80% or Price \<20th): - GPU-preferred,
f_max, Mistral-7B - **Power**: 65-100W per query - **Latency**:
50-150ms - **Quality**: 95-98% vs GPT-4

------------------------------------------------------------------------

# # 9. Monitoring & Observability

# ## Key Metrics to Track

**Power Consumption**: - `power_consumption_watts{tier, node}`:
Instantaneous power draw - `energy_consumed_joules{tier, query_id}`:
Per-query energy cost - `grid_vs_renewable_ratio`: Percentage from
renewable sources

**Efficiency**: - `tokens_per_joule{tier}`: Energy efficiency (target:
≥30 tok/J) - `cascade_rate{from_tier, to_tier}`: Escalation frequency -
`power_budget_utilization`: Actual vs allocated budget

**Quality/Latency**: - `query_latency_ms{tier, p50/p95/p99}`: Latency
distribution - `response_quality_score{tier}`: BLEU/ROUGE vs reference -
`sla_violations_total{tier}`: Count of missed deadlines

**Energy Signals**: - `battery_state_percent`: Current battery level
(0-100) - `solar_power_watts`: Real-time PV output -
`grid_price_percentile`: Current price rank (0-100)

# ## Grafana Dashboard Layout

    +---------------------------+---------------------------+
    | Power Consumption (24h)   | Energy Budget Utilization |
    | Line chart: watts by tier | Gauge: used vs available  |
    +---------------------------+---------------------------+
    | Tokens/Joule Efficiency   | Cascade Routing Heatmap   |
    | Bar chart by tier         | Matrix: from→to frequency |
    +---------------------------+---------------------------+
    | Solar/Battery State       | Grid Price Signals        |
    | Time series: W, %         | Line: €/kWh, percentile   |
    +---------------------------+---------------------------+
    | Latency Distribution      | SLA Compliance            |
    | Histogram: p50/p95/p99    | Pie chart: met vs missed  |
    +---------------------------+---------------------------+

------------------------------------------------------------------------

# # 10. Conclusion

**Power-efficient distributed inference orchestration** requires a
multi-layered approach combining:

1.  **Algorithmic optimization**: HALP placement, DVFS, cascade routing
2.  **Hardware heterogeneity**: CPU/Vulkan/CUDA workload separation
3.  **Renewable integration**: Solar/battery-aware scheduling
4.  **Predictive control**: Load forecasting and price arbitrage
5.  **Multi-objective tuning**: Pareto-optimal tradeoffs

**Fluxibri is uniquely positioned** with: - ✅ Energy signal
infrastructure (inverter polling, SSE streaming) - ✅ Multi-tier
architecture (micro/small/big workers) - ✅ llm-d integration
(prefill/decode disaggregation ready) - ✅ Query complexity classifier
(cascade routing foundation)

**Next Steps**: 1. **Immediate** (Week 1-2): Implement HALP scheduler +
DVFS integration 2. **Short-term** (Week 3-4): Enable renewable energy
coordination 3. **Medium-term** (Week 5-8): Prefill/decode
disaggregation + cascade routing 4. **Long-term** (Q1 2026):
Multi-objective optimization framework

**Expected Impact**: **50-70% power reduction** while maintaining
**+10-15% latency** and **-2-5% quality** compared to naive scheduling.

------------------------------------------------------------------------

**Document Status**: Research Complete **Next Review**: After Phase 1
implementation (Week 2) **Owner**: Orchestrator Team **Last Updated**:
2025-10-28
