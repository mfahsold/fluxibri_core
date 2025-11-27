# Energy-Aware llm-d Orchestration Architecture

**Version**: v1.0.0
**Date**: 2025-10-28
**Status**: Design Complete, Ready for Implementation

---

## Executive Summary

Fluxibri extends the upstream **llm-d distributed inference platform** with **energy-aware orchestration**, creating the first LLM gateway that optimizes inference routing based on real-time energy signals (solar generation, battery state, electricity price).

**Key Innovation**: Multi-tier backend selection that balances **query complexity**, **energy availability**, and **power consumption** to minimize cost and maximize renewable energy utilization.

---

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                     CLIENT LAYER                                 │
├─────────────────────────────────────────────────────────────────┤
│  Open WebUI | Cline | curl                                      │
│  X-Energy-Mode: eco|balanced|performance (optional override)    │
└──────────────┬──────────────────────────────────────────────────┘
               │ HTTP POST /v1/chat/completions
               ▼
┌─────────────────────────────────────────────────────────────────┐
│         API SERVER (8100) - OpenAI-compatible                    │
├─────────────────────────────────────────────────────────────────┤
│  • Parse X-Energy-* headers (Solar, Battery, Price, Hardware)   │
│  • Forward to Orchestrator via gRPC (EnergySignals proto)       │
└──────────────┬──────────────────────────────────────────────────┘
               │ gRPC: QueryRequest{energy_signals: {...}}
               ▼
┌─────────────────────────────────────────────────────────────────┐
│    FLUXIBRI ORCHESTRATOR (Energy-Aware Intelligence)            │
├─────────────────────────────────────────────────────────────────┤
│  1️⃣ Query Complexity Analysis                                  │
│     • Token count, keywords, language complexity                │
│     → complexity_score: 0.0-1.0                                 │
│                                                                  │
│  2️⃣ Energy Status Evaluation                                   │
│     • Solar generation (W)                                       │
│     • Battery state (%), available (mWh)                        │
│     • Electricity price (€/kWh)                                 │
│     • User override mode (eco/balanced/performance)             │
│     → energy_score: 0.0-1.0 (low=constrained, high=abundant)   │
│                                                                  │
│  3️⃣ Power Budget Calculation                                   │
│     • Available power (Watt)                                     │
│     • Estimated query power (W·s per backend)                   │
│     → power_budget: max_watts_per_query                         │
│                                                                  │
│  4️⃣ Backend Selection Strategy                                 │
│     • Match: complexity_score × energy_score → backend tier     │
│     • Power constraint: filter backends by power_budget         │
│     → selected_backend: ollama|llmd-vllm|llmd-tensorrt|axera   │
│                                                                  │
│  5️⃣ Power Consumption Tracking                                 │
│     • Record: backend, tokens, duration, estimated_watts        │
│     • Export to: Prometheus, Redis, Grafana                     │
└─────┬────────────┬────────────────┬─────────────────────────────┘
      │            │                │
      ▼            ▼                ▼
 ┌──────────┐ ┌─────────────┐ ┌──────────────────────┐
 │  Ollama  │ │  llm-d      │ │  AX8850 NPU          │
 │  (11434) │ │  Gateway    │ │  (edge-inference)    │
 ├──────────┤ ├─────────────┤ ├──────────────────────┤
 │ ECO Tier │ │ PERFORMANCE │ │ BALANCED Tier        │
 │          │ │ Tier        │ │                      │
 │ Power:   │ │             │ │ Power:               │
 │ ~5-15W   │ │ ┌─────────┐ │ │ ~10-30W              │
 │          │ │ │  vLLM   │ │ │                      │
 │ Models:  │ │ │  (GPU)  │ │ │ Models:              │
 │ • 0.5B   │ │ │ 150W    │ │ │ • Quantized 7B       │
 │ • 1.1B   │ │ │         │ │ │ • Axera-optimized    │
 │ • 7B     │ │ └─────────┘ │ │                      │
 │   CPU    │ │             │ │ Use Case:            │
 │          │ │ Models:     │ │ • Edge deployment    │
 │ Use Case:│ │ • 8B-70B    │ │ • Power-efficient    │
 │ • Simple │ │ • High TTFT │ │ • Local inference    │
 │   queries│ │ • Multi-GPU │ │                      │
 │ • Low    │ │             │ └──────────────────────┘
 │   power  │ └─────────────┘
 │ • Fast   │
 │   boot   │
 └──────────┘
```

---

## Energy-to-Backend Mapping Strategy

### Backend Power Profiles

| Backend | Hardware | Model Size | Power (W) | Latency (TTFT) | Tokens/s | Use Case |
|---------|----------|------------|-----------|----------------|----------|----------|
| **Ollama (Micro)** | CPU (i7-7500U) | 0.5B-7B | 5-15W | 200-500ms | 20-50 | Simple queries, eco mode |
| **Ollama (Small)** | CPU | 7B Q4 | 15-25W | 500-1000ms | 15-30 | Medium complexity, balanced |
| **llm-d → vLLM (Big)** | GPU (NVIDIA) | 8B-70B | 100-300W | 50-150ms | 80-200 | Complex queries, performance mode |
| **llm-d → TensorRT-LLM** | GPU (TensorRT) | 7B-13B | 40-80W | 80-200ms | 100-150 | Balanced performance/power |
| **AX8850 NPU** | NPU (AX650A) | 7B Quantized | 10-30W | 150-400ms | 40-80 | Edge deployment, balanced |

### Energy Mode Decision Matrix

| Energy Condition | Mode | Backend Selection | Power Budget | Max Tokens |
|------------------|------|-------------------|--------------|------------|
| 🌞 Solar Peak (>800W)<br/>Battery >80%<br/>Price <0.25€/kWh | **Performance** | llm-d → vLLM (GPU)<br/>Use largest model | Unlimited | 4096 |
| ⚡ Solar Active (400-800W)<br/>Battery 40-80%<br/>Price 0.25-0.40€/kWh | **Balanced** | TensorRT-LLM or AX8850<br/>Medium models | 100W | 2048 |
| 🔋 Battery Low (<40%)<br/>No solar<br/>Price >0.40€/kWh | **Eco** | Ollama CPU<br/>Small models | 20W | 512 |
| 🚨 Battery Critical (<20%)<br/>Price >0.60€/kWh | **Emergency Eco** | Ollama Micro (0.5B)<br/>Reject complex queries | 10W | 256 |

---

## Implementation Components

### 1. Backend Power Profiling

**File**: `pkg/energy/power_profile.go` (NEW)

```go
package energy

// PowerProfile defines power consumption characteristics of a backend
type PowerProfile struct {
    BackendName       string  // "ollama", "llmd-vllm", "llmd-tensorrt", "axera"
    HardwareType      string  // "cpu", "gpu", "npu"
    IdlePowerW        float64 // Watts when idle
    PerTokenPowerW    float64 // Watts per token generated
    PerPromptTokenW   float64 // Watts per prompt token processed
    BaseLatencyMs     int64   // Base latency (TTFT)
    ThroughputTPS     float64 // Tokens per second
    MaxConcurrent     int     // Max concurrent requests
}

// EstimatePowerConsumption calculates estimated Watt-seconds for a query
func (p *PowerProfile) EstimatePowerConsumption(promptTokens, maxTokens int) float64 {
    promptPower := float64(promptTokens) * p.PerPromptTokenW
    generationPower := float64(maxTokens) * p.PerTokenPowerW
    latencyPower := (float64(p.BaseLatencyMs) / 1000.0) * p.IdlePowerW
    return promptPower + generationPower + latencyPower
}

// Default power profiles (can be overridden via config)
var DefaultPowerProfiles = map[string]PowerProfile{
    "ollama-micro": {
        BackendName:     "ollama",
        HardwareType:    "cpu",
        IdlePowerW:      8.0,
        PerTokenPowerW:  0.05,   // 50mW per token
        PerPromptTokenW: 0.02,
        BaseLatencyMs:   300,
        ThroughputTPS:   30,
        MaxConcurrent:   1,
    },
    "ollama-small": {
        BackendName:     "ollama",
        HardwareType:    "cpu",
        IdlePowerW:      15.0,
        PerTokenPowerW:  0.08,
        PerPromptTokenW: 0.03,
        BaseLatencyMs:   600,
        ThroughputTPS:   20,
        MaxConcurrent:   1,
    },
    "llmd-vllm-gpu": {
        BackendName:     "llmd-vllm",
        HardwareType:    "gpu",
        IdlePowerW:      120.0,
        PerTokenPowerW:  0.5,    // 500mW per token
        PerPromptTokenW: 0.3,
        BaseLatencyMs:   80,
        ThroughputTPS:   150,
        MaxConcurrent:   8,
    },
    "llmd-tensorrt": {
        BackendName:     "llmd-tensorrt",
        HardwareType:    "gpu",
        IdlePowerW:      40.0,
        PerTokenPowerW:  0.2,
        PerPromptTokenW: 0.15,
        BaseLatencyMs:   120,
        ThroughputTPS:   100,
        MaxConcurrent:   4,
    },
    "axera-npu": {
        BackendName:     "axera",
        HardwareType:    "npu",
        IdlePowerW:      10.0,
        PerTokenPowerW:  0.1,
        PerPromptTokenW: 0.05,
        BaseLatencyMs:   250,
        ThroughputTPS:   60,
        MaxConcurrent:   2,
    },
}
```

### 2. Energy Budget Calculator

**File**: `pkg/energy/budget.go` (NEW)

```go
package energy

import (
    "math"
)

// BudgetCalculator computes available power budget based on energy signals
type BudgetCalculator struct {
    profiles map[string]PowerProfile
}

// NewBudgetCalculator creates a new calculator with power profiles
func NewBudgetCalculator() *BudgetCalculator {
    return &BudgetCalculator{
        profiles: DefaultPowerProfiles,
    }
}

// CalculateAvailablePower returns max Watts available for inference
func (bc *BudgetCalculator) CalculateAvailablePower(signals *EnergyStatus) float64 {
    // Heuristics for power budget
    solar := signals.SolarGeneration
    batteryPct := signals.BatteryPercent
    batteryAvail := signals.BatteryAvailable
    price := signals.ElectricityPrice

    var availablePower float64

    // Solar generation available
    if solar > 0 {
        // Use up to 80% of solar generation for inference
        availablePower = solar * 0.8
    }

    // Battery available (convert mWh to Watts, assume 1h usage)
    if batteryAvail > 0 {
        batteryPower := batteryAvail * 1000 // mWh → Wh
        // Conservative: allow 10% of battery per query
        availablePower += batteryPower * 0.1
    }

    // Apply constraints based on battery level
    if batteryPct < 20 {
        availablePower = math.Min(availablePower, 15) // Emergency: max 15W
    } else if batteryPct < 40 {
        availablePower = math.Min(availablePower, 50) // Low: max 50W
    }

    // Apply price constraints
    if price > 0.60 {
        availablePower = math.Min(availablePower, 20) // Very expensive: eco mode
    } else if price > 0.40 {
        availablePower = math.Min(availablePower, 100) // Expensive: balanced
    }

    // User override mode
    switch signals.CurrentMode {
    case "eco":
        availablePower = math.Min(availablePower, 20)
    case "performance":
        availablePower = math.Max(availablePower, 200) // Force high power if requested
    }

    return availablePower
}

// SelectBackendByPower chooses backend that fits within power budget
func (bc *BudgetCalculator) SelectBackendByPower(
    availablePower float64,
    complexity float64, // 0.0-1.0
    promptTokens, maxTokens int,
) string {
    // Sort backends by power consumption (ascending)
    backends := []string{
        "ollama-micro",
        "ollama-small",
        "axera-npu",
        "llmd-tensorrt",
        "llmd-vllm-gpu",
    }

    // If complexity is high, prioritize performance backends
    if complexity > 0.7 {
        backends = []string{
            "llmd-vllm-gpu",
            "llmd-tensorrt",
            "axera-npu",
            "ollama-small",
            "ollama-micro",
        }
    }

    // Find first backend within power budget
    for _, name := range backends {
        profile, ok := bc.profiles[name]
        if !ok {
            continue
        }

        estimatedPower := profile.EstimatePowerConsumption(promptTokens, maxTokens)
        if estimatedPower <= availablePower {
            return name
        }
    }

    // Fallback: always allow micro tier (emergency)
    return "ollama-micro"
}
```

### 3. Backend Registry Extension

**File**: `pkg/config/backend_registry.go` (UPDATE)

```go
// Backend configuration with power profile
type Backend struct {
    Name          string   `yaml:"name"`
    Type          string   `yaml:"type"`      // "ollama", "llmd", "axera"
    Endpoint      string   `yaml:"endpoint"`
    Hardware      string   `yaml:"hardware"`  // "cpu", "gpu", "npu"
    Models        []string `yaml:"models"`
    PowerProfile  string   `yaml:"power_profile"` // NEW: Reference to power profile
    Enabled       bool     `yaml:"enabled"`
}

// LoadBackends now includes power profile lookup
func (br *BackendRegistry) LoadBackends(configPath string) error {
    // ... existing YAML loading ...

    // Link power profiles
    for i := range br.Backends {
        backend := &br.Backends[i]
        if backend.PowerProfile == "" {
            // Auto-detect from hardware type
            backend.PowerProfile = inferPowerProfile(backend.Type, backend.Hardware)
        }
    }

    return nil
}

func inferPowerProfile(backendType, hardware string) string {
    switch {
    case backendType == "ollama" && strings.Contains(hardware, "cpu"):
        return "ollama-micro"
    case backendType == "llmd" && strings.Contains(hardware, "gpu"):
        return "llmd-vllm-gpu"
    case backendType == "axera":
        return "axera-npu"
    default:
        return "ollama-small"
    }
}
```

### 4. Orchestrator Integration

**File**: `pkg/orchestrator/server.go` (UPDATE)

```go
import (
    "github.com/mfahsold/fluxibri_core/pkg/energy"
    "github.com/mfahsold/fluxibri_core/pkg/backendselector"
)

func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    // 1. Extract energy signals
    energySignals := req.GetEnergySignals()
    if energySignals == nil {
        // Fallback: get from telemetry
        energySignals = convertToProto(energy.GlobalTelemetry.GetLatestStatus())
    }

    // 2. Calculate power budget
    calculator := energy.NewBudgetCalculator()
    energyStatus := protoToStatus(energySignals)
    availablePower := calculator.CalculateAvailablePower(energyStatus)

    // 3. Analyze query complexity
    complexity := s.analyzer.AnalyzeComplexity(req.GetQueryText())

    // 4. Select backend based on energy + complexity
    promptTokens := estimateTokens(req.GetQueryText())
    maxTokens := req.GetMaxTokens()
    if maxTokens == 0 {
        maxTokens = 512 // default
    }

    backendName := calculator.SelectBackendByPower(
        availablePower,
        complexity,
        promptTokens,
        maxTokens,
    )

    // 5. Execute query on selected backend
    logging.Logger.Sugar().Infow("Energy-aware backend selection",
        "backend", backendName,
        "available_power_w", availablePower,
        "complexity", complexity,
        "solar_w", energyStatus.SolarGeneration,
        "battery_pct", energyStatus.BatteryPercent,
        "price_eur_kwh", energyStatus.ElectricityPrice,
    )

    // 6. Route to backend using existing selector
    backend, err := s.backendSelector.GetBackendByName(backendName)
    if err != nil {
        return nil, fmt.Errorf("backend not found: %w", err)
    }

    // 7. Execute inference (existing code)
    response, err := s.executeOnBackend(ctx, backend, req)

    // 8. Track power consumption
    s.trackPowerConsumption(backendName, promptTokens, maxTokens, response)

    return response, err
}
```

### 5. Docker Compose Configuration

**File**: `deploy/compose/docker-compose.yml` (UPDATE)

```yaml
services:
  # ... existing services ...

  # llm-d Gateway Service (optional, for performance tier)
  llmd-gateway:
    profiles: ["llmd", "performance"]
    image: ${LLMD_GATEWAY_IMAGE:-ghcr.io/llm-d/gateway:v0.3}
    ports:
      - "${LLMD_GATEWAY_PORT:-8200}:8000"
    environment:
      # Backend routing configuration
      LLMD_BACKENDS: "vllm:http://vllm:8000,tensorrt:http://tensorrt:8001"
      LLMD_DEFAULT_BACKEND: "vllm"
      LLMD_LOAD_BALANCING: "least_loaded"
      # Power monitoring
      LLMD_ENABLE_METRICS: "true"
      PROMETHEUS_PORT: "9090"
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8000/health"]
      interval: 30s
      timeout: 10s
      retries: 3
    networks:
      - fluxibri_net

  # vLLM Backend (GPU, high performance)
  vllm:
    profiles: ["llmd", "performance", "gpu"]
    image: ${VLLM_IMAGE:-vllm/vllm-openai:latest}
    # ... (existing vllm config) ...
    environment:
      # Power monitoring via nvidia-smi
      VLLM_ENABLE_GPU_METRICS: "true"

  # TensorRT-LLM Backend (GPU, optimized)
  tensorrt:
    profiles: ["llmd", "performance", "gpu"]
    image: ${TENSORRT_IMAGE:-nvcr.io/nvidia/tensorrt:latest}
    ports:
      - "8001:8001"
    environment:
      TENSORRT_MODEL: ${TENSORRT_MODEL:-llama-7b-int8}
      TENSORRT_GPU_ID: "0"
    networks:
      - fluxibri_net
```

---

## Energy Metrics & Observability

### Prometheus Metrics (NEW)

```go
// File: pkg/metrics/energy.go

var (
    // Power consumption per backend
    PowerConsumptionWatts = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "fluxibri_backend_power_watts",
            Help: "Estimated power consumption per backend",
        },
        []string{"backend", "hardware"},
    )

    // Energy mode distribution
    EnergyModeRequests = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "fluxibri_energy_mode_requests_total",
            Help: "Total requests per energy mode",
        },
        []string{"mode"}, // eco, balanced, performance
    )

    // Backend selection reasons
    BackendSelectionReasons = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "fluxibri_backend_selection_total",
            Help: "Backend selection count by reason",
        },
        []string{"backend", "reason"}, // complexity, energy, power_budget, user_override
    )

    // Solar/Battery status
    SolarGenerationWatts = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "fluxibri_solar_generation_watts",
            Help: "Current solar generation in Watts",
        },
    )

    BatteryPercent = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "fluxibri_battery_percent",
            Help: "Current battery charge percentage",
        },
    )

    ElectricityPriceEurKwh = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "fluxibri_electricity_price_eur_kwh",
            Help: "Current electricity price in EUR/kWh",
        },
    )
)
```

### Grafana Dashboard

**Dashboard ID**: `fluxibri-energy-orchestration.json`

**Panels**:
1. **Energy Status**: Solar generation, battery %, price
2. **Backend Selection**: Pie chart (ollama/llmd/axera breakdown)
3. **Power Consumption**: Watts per backend over time
4. **Energy Mode Distribution**: eco/balanced/performance ratio
5. **Cost Savings**: Estimated € saved by using solar vs grid

---

## Testing Strategy

### 1. Unit Tests

```bash
# Test power profiling
go test -v ./pkg/energy -run TestPowerProfile

# Test budget calculator
go test -v ./pkg/energy -run TestBudgetCalculator

# Test backend selection with energy signals
go test -v ./pkg/backendselector -run TestEnergyAwareSelection
```

### 2. Integration Tests

```bash
# Start stack with energy telemetry
docker compose --profile llmd up -d

# Simulate eco mode (low battery)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Battery: {\"percent\": 15, \"available_mwh\": 1.5}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.65}" \
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "Explain quantum computing"}]
  }'
# Expected: Routes to ollama-micro (eco mode)

# Simulate performance mode (solar peak)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 2500}" \
  -H "X-Energy-Battery: {\"percent\": 85, \"available_mwh\": 8.5}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.18}" \
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "Write a detailed essay on AI ethics"}]
  }'
# Expected: Routes to llmd-vllm-gpu (performance mode)
```

### 3. End-to-End Scenarios

**Scenario 1: Solar Peak Optimization**
- Time: 12:00 PM, sunny day
- Energy: Solar 2.8kW, Battery 90%, Price 0.15€/kWh
- Query: "Write a comprehensive analysis of climate change mitigation strategies"
- Expected: llmd-vllm-gpu (max 4096 tokens, 150W consumed, powered by solar)

**Scenario 2: Battery Low Efficiency**
- Time: 11:00 PM, no solar
- Energy: Solar 0W, Battery 18%, Price 0.55€/kWh
- Query: "What's 2+2?"
- Expected: ollama-micro (max 128 tokens, 8W consumed, emergency eco)

**Scenario 3: User Override**
- Energy: Battery 50%, Price 0.35€/kWh
- Query: "Explain recursion" + Header: `X-Energy-Mode: performance`
- Expected: llmd-vllm-gpu (user requested performance despite moderate energy)

---

## Deployment Guide

### Step 1: Enable Energy Telemetry

```bash
# .env configuration
ENERGY_TELEMETRY_ENABLED=true
ENERGY_TELEMETRY_INTERVAL=5s

# Solar inverter endpoint (Fronius, SolarEdge, etc.)
ENERGY_ENDPOINT=http://192.168.1.100/solar_api/v1/GetPowerFlowRealtimeData
ENERGY_SOLAR_KEY=Body.Data.Site.P_PV

# Battery status
ENERGY_BATTERY_PERCENT_KEY=Body.Data.Inverters.1.SOC
ENERGY_BATTERY_AVAILABLE_KEY=Body.Data.Inverters.1.E_Day

# Electricity price API (e.g., ENTSO-E, Tibber)
ENG_TARIFF_URL=https://api.tibber.com/v1-beta/gql
ENERGY_PRICE_KEY=data.viewer.homes[0].currentSubscription.priceInfo.current.total
```

### Step 2: Configure Backends

```bash
# Backend registry (deploy/config/backends.yaml)
cat > deploy/config/backends.yaml <<EOF
backends:
  - name: ollama-micro
    type: ollama
    endpoint: http://ollama:11434
    hardware: cpu
    power_profile: ollama-micro
    models:
      - qwen2.5:0.5b
      - tinyllama:1.1b
    enabled: true

  - name: llmd-vllm-gpu
    type: llmd
    endpoint: http://llmd-gateway:8000/v1/completions
    hardware: gpu
    power_profile: llmd-vllm-gpu
    models:
      - meta-llama/Llama-3.1-8B-Instruct
      - mistralai/Mistral-7B-Instruct-v0.2
    enabled: false  # Enable when GPU available

  - name: axera-npu
    type: axera
    endpoint: http://axera-server:8850
    hardware: npu
    power_profile: axera-npu
    models:
      - llama-7b-q4
    enabled: false  # Enable for edge deployment
EOF
```

### Step 3: Start Stack

```bash
# Eco mode (CPU only)
docker compose up -d

# Performance mode (with llm-d + GPU)
docker compose --profile llmd --profile gpu up -d
```

### Step 4: Monitor Energy Metrics

```bash
# Prometheus endpoint
curl http://localhost:9090/metrics | grep fluxibri_energy

# Grafana dashboard
open http://localhost:3000/d/energy-orchestration
```

---

## Future Enhancements

### Phase 2: Advanced Features
- [ ] Real-time nvidia-smi integration for GPU power measurement
- [ ] Predictive energy forecasting (solar generation next 1h)
- [ ] Cost optimization: defer non-urgent queries to cheap price windows
- [ ] Carbon intensity awareness (prefer low-carbon energy sources)
- [ ] Multi-query batching (aggregate queries during solar peak)

### Phase 3: Distributed Energy
- [ ] Multi-site orchestration (route to datacenter with cheapest energy)
- [ ] Peer-to-peer energy trading (blockchain-based incentives)
- [ ] Energy-as-a-Service API (monetize excess solar capacity)

---

## References

- **llm-d Project**: https://github.com/llm-d/llm-d
- **Existing Energy Spec**: `docs/2_how-to/guides/ENERGY_SYSTEM_SPECIFICATION.md`
- **Energy Orchestration**: `docs/4_explanation/architecture/ENERGY_ORCHESTRATION_COMPLETE.md`
- **Backend Selection**: `pkg/backendselector/selector.go`
- **Power Profiling Research**: `docs/7_archive/research/Power_Efficient_Distributed_Inference_Orchestration.md`

---

**Status**: Ready for implementation. Start with Phase 1 (Power Profiling + Budget Calculator).
