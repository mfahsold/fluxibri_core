# # Executive Summary

This document synthesizes current scientific research on **task
orchestration, worker scheduling, and resource allocation** for
distributed LLM inference systems. The goal is to inform Fluxibri's
orchestrator design with evidence-based heuristics for dynamically
assigning inference tasks to workers based on:

1.  **Query Complexity Classification** (simple/medium/complex)
2.  **Operating Modes** (Eco/Power/Performance)
3.  **Power Budget Constraints** (mW·s available)
4.  **Node Availability** (healthy nodes in cluster)
5.  **Hardware Capabilities** (GPU presence, CPU cores, memory)

------------------------------------------------------------------------

# # 1. Foundational Framework: FrugalGPT Cascade Routing

# ## Paper: "FrugalGPT: How to Use Large Language Models While Reducing Cost and Improving Performance"

-   **Authors**: Lingjiao Chen, Matei Zaharia, James Zou (Stanford)
-   **Published**: May 2023 (arXiv:2305.05176)
-   **Key Insight**: Cascade routing with confidence thresholds reduces
    cost by **98%** while maintaining/improving accuracy

# ### Core Principles:

1.  **Cost-Quality Tradeoff**: Different models for different query
    types

    - Cheap/small models for simple queries
    - Expensive/large models for complex queries
    - Escalate if confidence too low

2.  **Confidence-Based Escalation**:

        Query → Small Model → Check Confidence
            ↓ (Low Confidence)
        Medium Model → Check Confidence
            ↓ (Still Low)
        Large Model → Return Result

3.  **Query Complexity Routing**:

    - **Simple queries** (FAQ, lookup): Route to cheapest/smallest
        model
    - **Medium queries** (multi-step, RAG): Route to mid-tier model
    - **Complex queries** (reasoning, synthesis): Route to best model

# ### Mathematical Foundation:

-   Confidence threshold τ(q) varies by query type
-   Escalation strategy: if confidence(result) \< τ, escalate to next
    tier
-   Empirical finding: **35-40% cost reduction** without accuracy loss

------------------------------------------------------------------------

# # 2. Energy-Aware Scheduling: PowerInfer

# ## Paper: "PowerInfer: Fast Large Language Model Serving with a Consumer-grade GPU"

-   **Authors**: Song Yixin, Zeyu Mi, et al. (National University of
    Singapore)
-   **Published**: December 2023, updated December 2024
    (arXiv:2312.12456, SOSP 2024)
-   **Key Insight**: Exploit **power-law distribution of neuron
    activation** for CPU-GPU hybrid inference

# ### Core Mechanism: Hot/Cold Neuron Decomposition

1.  **Power-Law Distribution**:

    - \~10% of neurons (hot neurons) activated consistently across all
        inputs
    - \~90% of neurons (cold neurons) activated only for specific
        inputs

2.  **Hybrid Execution Strategy**:

        Hot neurons → GPU (always available, fast)
        Cold neurons → CPU (computed on-demand, reduces memory)

3.  **Performance Gains**:

    - **11.69x speedup** vs llama.cpp on RTX 4090 GPU
    - OPT-30B achieves 82% of A100 GPU throughput on consumer GPU

# ### Relevance to Fluxibri:

-   **Eco Mode**: Use CPU for cold neurons, minimize GPU power
-   **Power Mode**: Preload hot neurons, maximize parallelism
-   **Power Budget Aware**: Estimate neuron sets required for power
    budget

------------------------------------------------------------------------

# # 3. Throughput Optimization: FlexGen

# ## Paper: "FlexGen: High-Throughput Generative Inference of Large Language Models with a Single GPU"

-   **Authors**: Ying Sheng, Lianmin Zheng, et al. (Stanford)
-   **Published**: March 2023, updated June 2023 (arXiv:2303.06865)
-   **Key Insight**: Optimize tensor placement (GPU/CPU/Disk) via
    **linear programming** for batched inference

# ### Tensor Placement Strategy:

1.  **Three-Tier Memory Hierarchy**:

    - **GPU Memory** (fast, limited): \~16GB
    - **CPU RAM** (medium, abundant): \~64GB+
    - **Disk** (slow, unlimited): SSD storage

2.  **Optimization Problem**:

        Minimize: total_latency(batch_size)
        Subject to: GPU_memory_limit, CPU_memory_limit
        Strategy: Solve LP to find optimal tensor placement

3.  **Batch Size & Throughput**:

    - Linear scaling: throughput ∝ batch_size
    - Larger batches → more throughput, higher latency
    - Trade-off: throughput vs latency SLA

4.  **Results on OPT-175B**:

    - Effective batch size: 144 (with 4-bit quantization)
    - Throughput: 1 token/s (first time on consumer GPU)
    - Trade-off: P95 latency \~30-50s, but P99 throughput target met

# ### Relevance to Fluxibri:

-   **Eco Mode**: Aggressive disk buffering, minimize GPU power
-   **Power Mode**: Preload more tensors to GPU, reduce disk I/O
-   **Throughput Optimization**: Dynamic batch size selection based on
    power budget

------------------------------------------------------------------------

# # 4. Structured Output Efficiency: SGLang

# ## Paper: "SGLang: Efficient Execution of Structured Language Model Programs"

-   **Authors**: Lianmin Zheng, Liangsheng Yin, et al. (Stanford/UC
    Berkeley)
-   **Published**: December 2023, updated June 2024 (arXiv:2312.07104)
-   **Key Insight**: **RadixAttention** (KV cache reuse) and
    **compressed FSM** for structured output → **6.4x throughput**

# ### Radix Attention (KV Cache Reuse):

1.  **Problem**: Each inference call regenerates KV cache for prefixes

        Request 1: "Explain machine learning" → KV cache for prefix
        Request 2: "Explain deep learning" → Regenerate same prefix KV cache (wasteful!)

2.  **Solution - Radix Tree of KV Caches**:

        /          (root)
        ├── "Explain" (shared prefix)
        │   ├── " machine learning" (cache reused)
        │   └── " deep learning" (cache reused)

3.  **Performance**: \~50-70% KV cache reduction for RAG/few-shot
    scenarios

# ### Compressed FSM for Structured Output:

1.  **Problem**: JSON/Code decoding forces \~50 tokens per output field

    - Standard: Random sampling with rejection
    - Result: \~60% rejection rate, 2-3x slower

2.  **Solution - Finite State Machine**:

        State Machine enforces valid JSON: {"name": <STRING>, "age": <INT>}
        → Immediate rejection of invalid sequences
        → 90%+ format compliance vs 40-60% with few-shot

# ### Relevance to Fluxibri:

-   **Caching Strategy**: Radix attention for multi-turn conversations
-   **Throughput**: Structured output formatting accelerates specific
    task types
-   **Task Routing**: JSON/Code tasks benefit from SGLang backend

------------------------------------------------------------------------

# # 5. Load Balancing & Dynamic Scheduling: Distributed Systems

# ## Key Concepts from Operations Research:

1.  **Greedy Scheduling** (fastest):
    - Route to worker with **lowest queue depth**
    - Pro: Simple, \~O(log n) complexity
    - Con: Doesn't account for task heterogeneity
2.  **Least-Load Balancing**:
    - Route to worker with **lowest total load** (queue_depth ×
        task_weight)
    - Pro: Accounts for task complexity
    - Con: Requires load forecasting
3.  **Power-of-Two Choices** (recommended):
    - Sample 2 random workers, route to least-loaded
    - Pro: \~log(log n) convergence, minimal overhead
    - Con: Requires good load estimation

# ## Energy-Aware Scheduling:

1.  **State Machine for Operating Modes**:

        ECO: Use CPU cores only, minimize GPU
        POWER: Balance CPU/GPU
        PERFORMANCE: Max parallelism, GPU first
        TURBO: Disable frequency scaling, max performance

2.  **Power Budget Constraints**:

    - Define: `PowerBudget(mW·s) = avg_power × duration`
    - Monitor: Real-time power consumption
    - Action: Throttle workers if budget exceeded

3.  **Node Availability Signals**:

    - Heartbeat frequency: \~100ms
    - Timeout threshold: 1-3 seconds
    - Health status: Healthy/Degraded/Offline

------------------------------------------------------------------------

# # 6. Multi-Objective Optimization: Latency vs Throughput vs Energy

# ## Pareto Optimality Framework:

Fluxibri can't optimize for all three simultaneously. Instead, define
**operating point**:

1.  **Latency-Optimized** (Interactive/Real-time):
    - SLA: P99 latency \< 2s
    - Throughput: Single-digit requests/sec
    - Strategy: Fast path, small batch size, GPU preloaded
2.  **Throughput-Optimized** (Batch/Offline):
    - SLA: Aggregate throughput \> 100 tokens/sec
    - Latency: P99 \> 30s acceptable
    - Strategy: Large batch size, flexgen tensor placement
3.  **Energy-Optimized** (Power-constrained):
    - SLA: Power budget: 50W average
    - Latency/Throughput: Secondary
    - Strategy: CPU-first, cold neuron computation, disk buffering

# ## Decision Matrix:

  Mode          Complexity   Tier         Batch   GPU    CPU   Strategy
  ------------- ------------ ------------ ------- ------ ----- ------------------------
  Eco           Simple       pico/micro   1       No     Yes   CPU-only, cold neurons
  Eco           Medium       small        4       30%    Yes   30% GPU util, throttle
  Power         Simple       micro        2       50%    Yes   Balanced
  Power         Medium       small        8       70%    Yes   GPU primary
  Performance   Complex      big          32      95%    Yes   Max GPU, batch large
  Turbo         Complex      big          64+     100%   Yes   Frequency scaling off

------------------------------------------------------------------------

# # 7. Practical Heuristics for Fluxibri

# ## 7.1 Query Complexity → Worker Tier Mapping

**Current Implementation** (needs fixing):

``` go
Simple  → micro tier  (TinyLlama 1.1B on Ollama)
Medium  → small tier  (Mistral 7B on LocalAI)
Complex → big tier    (Future: larger model)
```

**Problem**: Tiers are outdated CGO worker names. In HTTP-only mode: -
LocalAI should handle **all tiers** (it's the powerful option) - Ollama
should handle **simple/medium** tiers (it's the efficient option)

**Proposed HTTP Backend Mapping**:

    Query Complexity | LocalAI | Ollama | Strategy
    Simple           | Yes     | Yes    | Route to Ollama (cheaper)
    Medium           | Yes     | No     | Route to LocalAI
    Complex          | Yes     | No     | Route to LocalAI with larger context

# ## 7.2 Operating Mode → Resource Allocation

``` go
type OperatingMode string
const (
    ModeEco         OperatingMode = "eco"          // Power budget tight
    ModePower       OperatingMode = "power"        // Normal operation
    ModePerformance OperatingMode = "performance"  // User-interactive
    ModeTurbo       OperatingMode = "turbo"        // Benchmark/stress test
)

type ResourceAllocation struct {
    GPUUtilTarget     float64  // e.g., 0.3 for eco, 1.0 for turbo
    MaxBatchSize      int      // e.g., 1 for eco, 64 for turbo
    CPUThreads        int      // CPU cores allocated
    MemoryTarget      int64    // MB
    DiskBuffering     bool     // Use disk for tensors?
    FreqScaling       bool     // CPU frequency scaling enabled?
}
```

# ## 7.3 Power Budget Aware Scheduling

``` go
type PowerConstraint struct {
    PowerBudgetMW   float64  // mW average
    DurationSeconds float64  // seconds
    TotalBudgetMWs  float64  // mW·s (computed)

    // Runtime tracking
    PowerUsedMWs    float64  // cumulative mW·s used
    TimeElapsed     time.Duration
    IsExceeded() bool {
        return PowerUsedMWs > TotalBudgetMWs
    }
}

// In cascadeJob selection:
if !constraint.IsExceeded() {
    // Estimate power for tier
    estimatedPowerMW := estimatePower(tier, batchSize, duration)
    if wouldExceedBudget(estimatedPowerMW) {
        // Downgrade to cheaper tier or throttle
        tier = degradeTier(tier)
    }
}
```

# ## 7.4 Node Health & Availability

``` go
type NodeCapability struct {
    Name              string
    Tier              string        // "pico", "micro", "small", "big"
    HealthStatus      HealthStatus  // Healthy, Degraded, Offline
    LastHeartbeat     time.Time
    CPUCores          int
    GPUPresent        bool
    MemoryMB          int64
    EstimatedLatencyMS int           // P50 inference latency
}

func (n *NodeCapability) IsSuitableFor(q Query, powerBudget PowerConstraint) bool {
    // Check tier suitability
    if !tierSuitableForComplexity(n.Tier, q.Complexity) {
        return false
    }

    // Check health
    if n.HealthStatus == Offline {
        return false
    }

    // Check power budget
    estimatedPower := estimatePower(n.Tier, 1, q.TimeoutSec)
    if powerBudget.IsExceeded() {
        return false
    }

    // Check latency SLA
    if n.EstimatedLatencyMS > q.SLALatencyMS {
        return false
    }

    return true
}
```

------------------------------------------------------------------------

# # 8. Concrete Implementation Strategy for Fluxibri

# ## Phase 1: Fix HTTP Backend Registration (Immediate)

1.  **Register Backends as Pseudo-Workers**:

    - LocalAI → Register with tier "big" (most capable)
    - Ollama → Register with tier "small" (efficient)

2.  **Worker Registry Update**:

    ``` go
    type HttpBackendWorker struct {
        Name           string    // "localai" or "ollama"
        Tier           string    // Tier level
        Endpoint       string    // HTTP URL
        Model          string    // Model name
        Capabilities   []string  // ["vision", "structured_output"]
        HealthStatus   HealthStatus
        LastHeartbeat  time.Time
    }
    ```

3.  **Registry Check in Cascade**:

    ``` go
    if !s.hasActiveBackend(currentTier) {
        // Escalate or use best-effort fallback
        return s.useAvailableBackend()
    }
    ```

# ## Phase 2: Operating Mode Integration (Week 1-2)

1.  Define `OperatingMode` enum (eco/power/performance/turbo)
2.  Map mode → resource allocation parameters
3.  Expose via config:
    `FLUXIBRI_OPERATING_MODE=eco|power|performance|turbo`
4.  Integrate with power monitoring

# ## Phase 3: Power Budget Constraints (Week 2-3)

1.  Add power estimation model:

    ``` go
    EstimatePowerMW(tier, modelSize, batchSize, duration) float64
    ```

2.  Track cumulative power usage

3.  Trigger throttling when budget exceeded

4.  Expose via config: `FLUXIBRI_POWER_BUDGET_MW=100`

# ## Phase 4: Advanced Routing (Week 3-4)

1.  Implement power-of-two-choices load balancer
2.  Add latency SLA enforcement
3.  Implement Radix attention caching (if using vLLM in Phase 2)
4.  Add dynamic batch size selection

------------------------------------------------------------------------

# # 9. Research Papers Summary

# ## Directly Relevant:

1.  **FrugalGPT** (Stanford 2023)
    - Cascade routing with confidence thresholds
    - Cost reduction: 98%
    - **Use Case**: Query → complexity → tier routing
2.  **PowerInfer** (NUS/SOSP 2024)
    - Hot/cold neuron decomposition
    - 11.69x speedup on consumer GPU
    - **Use Case**: Eco/Power mode selection
3.  **FlexGen** (Stanford 2023)
    - Tensor placement optimization
    - Throughput/latency tradeoff
    - **Use Case**: Batch size selection, disk buffering
4.  **SGLang** (Stanford/Berkeley 2024)
    - RadixAttention for KV cache reuse
    - 6.4x throughput for structured output
    - **Use Case**: Task-type specific routing (JSON, code)

# ## Supporting Research:

5.  **Collaborative Safety-Critical Control** (2024)
    - Networked system optimization
    - Decentralized scheduling
    - **Use Case**: Multi-zone scheduler
6.  **Distributionally Robust Optimization** (ICML 2024)
    - Decision-making under uncertainty
    - Ambiguity sets for constraints
    - **Use Case**: Power budget uncertainty handling

------------------------------------------------------------------------

# # 10. Decision Tree for Task Orchestration

    ┌─ Query Arrives ──────────────────────────────────────┐
    │                                                       │
    ├─ 1. Classify Complexity (NLP heuristics)            │
    │    ├─ Simple (FAQ, lookup): complexity_score < 0.3  │
    │    ├─ Medium (RAG, multi-step): 0.3 ≤ score < 0.7   │
    │    └─ Complex (reasoning, synthesis): score ≥ 0.7   │
    │                                                       │
    ├─ 2. Check Operating Mode ────────────────────────────┤
    │    ├─ Eco: Prefer CPU, minimal GPU                  │
    │    ├─ Power: Balance CPU/GPU                        │
    │    ├─ Performance: Maximize throughput              │
    │    └─ Turbo: Full power, batch aggressive           │
    │                                                       │
    ├─ 3. Verify Power Budget ─────────────────────────────┤
    │    ├─ Budget exceeded? → Downgrade tier             │
    │    ├─ Budget tight? → Reduce batch size             │
    │    └─ Budget OK? → Proceed                          │
    │                                                       │
    ├─ 4. Select Worker Tier ──────────────────────────────┤
    │    ├─ Simple + Eco → Ollama (pico/micro)            │
    │    ├─ Medium + Power → LocalAI (small)              │
    │    ├─ Complex + Performance → LocalAI (big)         │
    │    └─ No worker available? → Escalate or fallback   │
    │                                                       │
    ├─ 5. Estimate & Execute ──────────────────────────────┤
    │    ├─ Estimate latency & power                      │
    │    ├─ Execute on selected backend                   │
    │    ├─ Monitor actual power usage                    │
    │    └─ Track confidence for cascading                │
    │                                                       │
    └──────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # 11. Key References

# ## Academic Papers:

-   arXiv:2305.05176 - FrugalGPT
-   arXiv:2312.12456 - PowerInfer (SOSP 2024)
-   arXiv:2303.06865 - FlexGen
-   arXiv:2312.07104 - SGLang
-   arXiv:2310.03289 - Collaborative Control (networked systems)
-   arXiv:2406.16571 - Distributionally Robust Optimization (ICML 2024)

# ## Relevant Tooling:

-   vLLM (Berkeley): Efficient LLM serving with PagedAttention
-   SGLang (Stanford/Berkeley): Structured output optimization
-   PowerInfer: Consumer-grade GPU optimization
-   FlexGen: Tensor placement for memory-limited inference

# ## Standards:

-   Semantic Versioning 2.0.0 for dependency versioning
-   Energy measurement: RAPL (Running Average Power Limit) on Intel
-   Load balancing: Consistent hashing, power-of-two-choices algorithm

------------------------------------------------------------------------

# # 12. Next Steps

1.  **Immediate** (Today):
    - Register LocalAI/Ollama as HTTP backend workers in
        workerregistry
    - Fix `hasActiveWorkerTier()` to recognize HTTP backends
2.  **Week 1**:
    - Add `OperatingMode` configuration
    - Create tier mapping for HTTP backends
    - Document backend capabilities
3.  **Week 2**:
    - Implement power budget constraints
    - Add power estimation model
    - Test cascade routing with HTTP backends
4.  **Week 3+**:
    - Advanced optimization (batch sizing, latency SLA)
    - Radix attention for multi-turn (if vLLM adopted)
    - Multi-zone scheduling

------------------------------------------------------------------------

**Document Version**: 1.0 **Last Updated**: 2025-10-22 **Author**:
Research Synthesis (October 2025) **Status**: Research Foundation for
Orchestrator Redesign
