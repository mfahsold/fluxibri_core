# Energy-Aware LLM Inference Research Findings (2024-2025)

**Research Date**: 2025-10-28
**Purpose**: Inform Fluxibri's Energy-Aware Orchestration Implementation

---

## Major Research Papers & Frameworks

### 1. TAPAS: Thermal- and Power-Aware Scheduling (2025)

**Source**: ACM ASPLOS 2025
**Paper**: https://dl.acm.org/doi/10.1145/3676641.3716025
**arXiv**: https://arxiv.org/html/2501.02600v1

**Key Findings**:
- Thermal and power management for LLM inference in cloud platforms
- GPU thermal throttling significantly impacts performance
- Co-optimizes scheduling with thermal/power constraints

**Relevance for Fluxibri**:
- Implement thermal headroom monitoring
- Consider GPU temperature in backend selection
- Avoid thermal throttling during high-power queries

---

### 2. DynamoLLM: Energy-Management Framework (2025)

**Source**: IEEE HPCA 2025
**Paper**: https://iacoma.cs.uiuc.edu/iacoma-papers/hpca25_2.pdf

**Key Findings**:
- **First energy-management framework** for LLM inference environments
- Exploits **heterogeneity and workload fluctuations**
- GPUs are power-hungry: 150-400W per GPU
- Opportunities for efficiency via intelligent scheduling

**Relevance for Fluxibri**:
- Heterogeneous backend routing (CPU/GPU/NPU)
- Workload-aware scheduling (batch during solar peaks)
- Power-aware tier selection

---

### 3. EcoServe: Carbon-Aware AI Inference (February 2025)

**Source**: arXiv 2502.05043
**Paper**: https://arxiv.org/abs/2502.05043

**Key Findings**:
- **47% carbon emission reduction** vs performance-optimized baselines
- Four pillars: **Reduce, Reuse, Rightsize, Recycle**
- GPUs dominate **operational carbon**, CPUs dominate **embodied carbon**
- Offline/batch inference accounts for **55% of serving capacity**

**Relevance for Fluxibri**:
- **Carbon intensity** (gCO2/kWh) more important than just Watts
- Defer non-urgent queries to low-carbon windows
- Rightsize: Use smallest model that meets SLO
- Reuse: Cache inference results

**Fluxibri Implementation**:
```go
// Add carbon intensity to energy signals
type EnergyStatus struct {
    ElectricityPrice  float64
    CarbonIntensity   float64 // gCO2/kWh (NEW)
    SolarGeneration   float64
}

// Prefer low-carbon power
if carbonIntensity > 400 { // High carbon (coal)
    preferCPU = true // Use less power
} else if carbonIntensity < 100 { // Low carbon (solar/wind)
    allowGPU = true // OK to use more power
}
```

---

### 4. Green-LLM: Renewable Energy Workload Allocation (2024)

**Source**: arXiv 2507.09942
**Paper**: https://arxiv.org/html/2507.09942

**Key Findings**:
- Optimal allocation across **heterogeneous edge data centers**
- Each DC has **on-site renewable generation** (solar)
- **Spatiotemporal variability** in renewable availability
- Route workloads to DCs with abundant solar + low electricity prices

**Relevance for Fluxibri**:
- **Solar forecasting** integration (predict next 1h generation)
- **Batch scheduling**: Defer queries to solar peak hours
- Multi-site orchestration (future: route to datacenter with cheapest energy)

**Fluxibri Implementation**:
```go
// Solar forecasting (simple heuristic)
func (bc *BudgetCalculator) PredictSolarNextHour(currentSolar float64, timeOfDay int) float64 {
    // Peak solar: 11:00 - 14:00
    if timeOfDay >= 11 && timeOfDay <= 14 {
        return currentSolar * 1.2 // Expect 20% increase
    }
    return currentSolar * 0.8 // Expect 20% decrease
}

// Defer non-urgent queries to solar peak
if !urgent && timeUntilSolarPeak < 2*time.Hour {
    return ErrDeferQuery // Retry in 30 minutes
}
```

---

### 5. Offline Energy-Optimal LLM Serving (2024)

**Source**: arXiv 2407.04014, HotCarbon 2024
**Paper**: https://arxiv.org/html/2407.04014v1

**Key Findings**:
- **Workload-based energy models** for heterogeneous systems
- Energy-aware scheduling outperforms best practices
- **Batch size** significantly impacts energy efficiency
- GPU frequency scaling (DVFS) reduces power by 20-30%

**Relevance for Fluxibri**:
- **Batch multiple queries** during high-power availability
- GPU DVFS: Lower frequency during eco mode
- Measure actual power consumption per backend

**Fluxibri Implementation**:
```go
// Batch accumulator for solar peak
type QueryBatcher struct {
    pending []QueryRequest
    solarThreshold float64 // e.g., 1500W
}

// Accumulate queries when solar is low
if solarGeneration < solarThreshold && !urgent {
    batcher.Add(req)
    return ErrQueryBatched
}

// Execute batch when solar peaks
if solarGeneration > solarThreshold {
    executeBatch(batcher.Flush())
}
```

---

### 6. CATransformers: Carbon-Aware Co-Optimization (2025)

**Source**: arXiv 2505.01386

**Key Findings**:
- **30% total carbon reduction** via model-hardware co-optimization
- Integrates **operational + embodied carbon**
- Joint optimization of model architecture and accelerator design

**Relevance for Fluxibri**:
- Consider **embodied carbon** of hardware (GPU manufacturing)
- Prefer CPU backends when carbon savings > performance loss
- Track cumulative carbon footprint

---

### 7. Sprout: Generation Directives for Carbon Reduction (2024)

**Source**: arXiv 2403.12900

**Key Findings**:
- **40% carbon reduction** via token generation directives
- Shorter responses during high-carbon periods
- Quality-carbon tradeoff management

**Relevance for Fluxibri**:
- **Dynamic max_tokens** based on energy availability
- Eco mode: Limit to 256 tokens
- Performance mode: Allow 4096 tokens

**Fluxibri Implementation**:
```go
// Adjust max_tokens based on power budget
func (bc *BudgetCalculator) AdjustMaxTokens(
    requestedTokens int,
    availablePower float64,
) int {
    if availablePower < 20 {
        return min(requestedTokens, 256) // Emergency: short answers
    } else if availablePower < 50 {
        return min(requestedTokens, 512) // Eco: medium answers
    }
    return requestedTokens // Full request
}
```

---

### 8. Energy Efficiency Optimizations (2025)

**Source**: arXiv 2504.17674

**Key Findings**:
- **73% energy reduction** from unoptimized baselines
- Quantization, pruning, distillation reduce power
- Batch processing significantly improves efficiency

---

## Industry Best Practices

### NVIDIA Climate Week NYC (2024)

**Key Findings**:
- Energy efficiency improved **100,000x in 10 years**
- AI accelerators (GPUs) optimized for performance/watt
- Data center energy availability is **biggest challenge**

### MLOps for Green AI

**Key Findings**:
- **40% cost savings, 100 tons CO2 reduction** via:
  - Carbon-aware training schedules
  - Auto-scaling inference clusters
  - Horizontal Pod Autoscaling (HPA)

**Relevance for Fluxibri**:
- Kubernetes HPA for llm-d InferencePools
- Auto-scale based on solar availability

---

## Research-Informed Design Decisions for Fluxibri

### 1. Carbon-Intensity Awareness (Priority: HIGH)

**Rationale**: EcoServe showed 47% reduction by optimizing for carbon, not just power

**Implementation**:
```go
type EnergyStatus struct {
    SolarGeneration  float64
    BatteryPercent   float64
    ElectricityPrice float64
    CarbonIntensity  float64 // gCO2/kWh (NEW)
}

// Backend selection: Prefer low-carbon over low-power
score := (1 / carbonIntensity) * availablePower
```

**Data Source**: Grid carbon intensity APIs (e.g., Electricity Maps, WattTime)

---

### 2. Solar Forecasting (Priority: MEDIUM)

**Rationale**: Green-LLM showed benefits of routing to high-solar regions

**Implementation**:
```go
// Simple heuristic: Time-of-day based prediction
func PredictSolarNextHour(current float64, hour int) float64 {
    // Peak: 11:00-14:00
    peakMultiplier := map[int]float64{
        10: 1.1, 11: 1.2, 12: 1.3, 13: 1.2, 14: 1.1,
    }
    mult := peakMultiplier[hour]
    if mult == 0 {
        mult = 0.8
    }
    return current * mult
}
```

**Advanced**: Integrate weather API for cloud cover prediction

---

### 3. Query Batching During Solar Peaks (Priority: MEDIUM)

**Rationale**: Offline Energy-Optimal LLM Serving showed batch efficiency

**Implementation**:
```go
// Defer non-urgent queries to solar peak
if !urgent && solarGeneration < 1500 && timeUntilPeak < 2h {
    return QueryBatchedResponse{
        message: "Query deferred to solar peak (Est: 30 min)",
        eta: time.Now().Add(30 * time.Minute),
    }
}
```

---

### 4. Dynamic Max Tokens (Priority: HIGH)

**Rationale**: Sprout achieved 40% carbon reduction via generation directives

**Implementation**:
```go
// Already implemented in budget.go
maxTokens := AdjustMaxTokens(req.MaxTokens, availablePower)
```

---

### 5. GPU DVFS (Priority: LOW - future enhancement)

**Rationale**: 20-30% power reduction via frequency scaling

**Implementation**: Requires nvidia-smi integration
```bash
# Lower GPU frequency during eco mode
nvidia-smi -lgc 1200 # Lock GPU clock to 1200 MHz
```

---

### 6. Thermal Awareness (Priority: MEDIUM)

**Rationale**: TAPAS showed thermal throttling impacts performance

**Implementation**:
```go
// Monitor GPU temperature
if gpuTemp > 75°C {
    // Prefer CPU backend to let GPU cool down
    preferCPU = true
}
```

---

## Updated Energy Decision Matrix

Based on research, the decision matrix should include **carbon intensity**:

| Solar (W) | Battery (%) | Price (€/kWh) | Carbon (gCO2/kWh) | Backend | Reason |
|-----------|-------------|---------------|-------------------|---------|--------|
| 2500 | 85 | 0.18 | 50 | llmd-vllm-gpu | Solar peak + low carbon |
| 800 | 55 | 0.32 | 200 | llmd-tensorrt | Balanced |
| 0 | 25 | 0.58 | 600 | ollama-micro | High carbon + low battery |
| 1500 | 70 | 0.25 | 80 | llmd-vllm-gpu | Renewable energy (wind) |
| 500 | 40 | 0.45 | 450 | ollama-small | High carbon → minimize power |

**Key Insight**: **Carbon intensity > Price** for eco-conscious routing

---

## Implementation Priorities

### Phase 2 (Current - Orchestrator Integration)
1. ✅ Power-aware backend selection
2. ✅ Dynamic max_tokens adjustment
3. 🔨 Carbon intensity integration (if API available)
4. 🔨 Solar forecasting heuristic

### Phase 3 (Future Enhancements)
1. Query batching during solar peaks
2. GPU DVFS integration
3. Thermal monitoring
4. Multi-datacenter routing (Green-LLM style)
5. Embodied carbon tracking

---

## References

1. TAPAS (2025): https://arxiv.org/html/2501.02600v1
2. DynamoLLM (2025): https://iacoma.cs.uiuc.edu/iacoma-papers/hpca25_2.pdf
3. EcoServe (2025): https://arxiv.org/abs/2502.05043
4. Green-LLM (2024): https://arxiv.org/html/2507.09942
5. Offline Energy-Optimal (2024): https://arxiv.org/html/2407.04014v1
6. CATransformers (2025): https://arxiv.org/html/2505.01386
7. Sprout (2024): https://arxiv.org/html/2403.12900v1
8. Energy Optimizations (2025): https://arxiv.org/abs/2504.17674

---

**Conclusion**: Fluxibri's energy-aware orchestration aligns with state-of-the-art research. Key additions based on findings:
- **Carbon intensity awareness** (EcoServe: 47% savings)
- **Solar forecasting** (Green-LLM: workload allocation)
- **Dynamic token limits** (Sprout: 40% savings)
- **Heterogeneous hardware routing** (DynamoLLM: efficiency)

**Next**: Implement Orchestrator integration with these research-informed enhancements.
