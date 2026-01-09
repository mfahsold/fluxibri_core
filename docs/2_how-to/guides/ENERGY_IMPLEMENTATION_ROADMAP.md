---
title: "# Quick Start: 3 Phases (6-8 Weeks)"
updated: 2026-01-09
---

# # Quick Start: 3 Phases (6-8 Weeks)

    Phase 1: Foundation (Week 1-2)
    ├─ Parse Energy Headers
    ├─ Create EnergyOptimizer heuristics
    └─ Store energy budget in gRPC request

    Phase 2: Integration (Week 3-4)
    ├─ Modify tier selection with energy awareness
    ├─ Adjust cascade execution for energy constraints
    └─ Add backend routing for hardware

    Phase 3: Observability (Week 5-8)
    ├─ Prometheus metrics
    ├─ OpenWeb UI integration
    ├─ Monitoring dashboard
    └─ Performance tuning

------------------------------------------------------------------------

# # Phase 1: Foundation (2 Weeks)

# ## Task 1.1: Proto Extension (Day 1)

**File**: `proto/fluxibri/orchestrator/grpc_api.proto`

``` protobuf
// Add to QueryRequest message:
message QueryRequest {
  string session_id = 1;
  string query_text = 2;
  int32 top_k = 3;
  int32 max_tokens = 4;
  string mode = 5;
  bool interactive_web_research = 6;

  // NEW: Energy Fields (days 1-2)
  EnergySignals energy_signals = 7;
  EnergyBudget energy_budget = 8;
}

// NEW: Energy Messages
message EnergySignals {
  SolarSignal solar = 1;
  PriceSignal price = 2;
  HardwareSignal hardware = 3;
  int64 timestamp_unix_ms = 4;
}

message SolarSignal {
  float current_power_generation_w = 1;
  float battery_state_percent = 2;
  float battery_available_mwh = 3;
  float forecasted_power_next_1h_w = 4;
  bool grid_connection_active = 5;
  int64 time_until_darkness_ms = 6;
}

message PriceSignal {
  float current_price_eur_kwh = 1;
  float price_percentile = 2;  // 0.0-1.0
  bool price_spike = 3;
  int64 next_price_drop_ms = 4;
  float carbon_intensity_kg_co2_kwh = 5;
}

message HardwareSignal {
  repeated string available_workers = 1;
  float power_budget_w = 2;
  float thermal_headroom = 3;  // 0.0-1.0
  float gpu_utilization = 4;
  float gpu_temp_celsius = 5;
}

message EnergyBudget {
  float available_mws = 1;       // mW·s available
  string priority = 2;            // efficiency, quality, balanced
  string mode = 3;                // strict, dynamic, advisory
  int32 max_latency_ms = 4;       // SLA
  repeated string preferred_workers = 5;
}
```

**Steps**: 1. Add messages to proto file 2. Run `protoc` to regenerate
Go code 3. Update orchestrator package imports

**Verification**:

``` bash
cd proto
protoc --go_out=. --go-grpc_out=. fluxibri/orchestrator/grpc_api.proto
grep -r "EnergySignals" ../pkg/  # Should find generated code
```

**Time Estimate**: 2 hours

------------------------------------------------------------------------

# ## Task 1.2: HTTP Header Parsing (Day 1-2)

**File**: `cmd/api_server/main.go`

``` go
// Add new function around line 450:
func parseEnergySignals(ctx *fasthttp.RequestCtx) *pb.EnergySignals {
    signals := &pb.EnergySignals{
        TimestampUnixMs: time.Now().UnixMilli(),
    }

    // Parse X-Energy-Solar header
    if solarJSON := string(ctx.Request.Header.Peek("X-Energy-Solar")); solarJSON != "" {
        var solar pb.SolarSignal
        if err := json.Unmarshal([]byte(solarJSON), &solar); err == nil {
            signals.Solar = &solar
            logging.Logger.Debug("Parsed X-Energy-Solar",
                zap.Float32("generation_w", solar.CurrentPowerGenerationW),
                zap.Float32("battery_pct", solar.BatteryStatePercent))
        }
    }

    // Parse X-Energy-Price header
    if priceJSON := string(ctx.Request.Header.Peek("X-Energy-Price")); priceJSON != "" {
        var price pb.PriceSignal
        if err := json.Unmarshal([]byte(priceJSON), &price); err == nil {
            signals.Price = &price
        }
    }

    // Parse X-Energy-Hardware header
    if hwJSON := string(ctx.Request.Header.Peek("X-Energy-Hardware")); hwJSON != "" {
        var hw pb.HardwareSignal
        if err := json.Unmarshal([]byte(hwJSON), &hw); err == nil {
            signals.Hardware = &hw
        }
    }

    // Fallback: Environment variables if headers not provided
    if signals.Solar == nil {
        signals.Solar = getDefaultSolarSignal()
    }
    if signals.Price == nil {
        signals.Price = getDefaultPriceSignal()
    }
    if signals.Hardware == nil {
        signals.Hardware = getDefaultHardwareSignal()
    }

    return signals
}

// Fallback from environment
func getDefaultSolarSignal() *pb.SolarSignal {
    return &pb.SolarSignal{
        BatteryStatePercent: float32(viper.GetFloat64("SOLAR_BATTERY_DEFAULT_PCT")),
        CurrentPowerGenerationW: 0,  // Unknown
        GridConnectionActive: viper.GetBool("SOLAR_GRID_DEFAULT_ACTIVE"),
    }
}

// In HTTP handler around line 480:
energySignals := parseEnergySignals(ctx)

askReq := &pb.QueryRequest{
    QueryText:    prompt,
    TopK:         10,
    EnergySignals: energySignals,  // NEW
}
```

**Steps**: 1. Add parseEnergySignals() function 2. Add default signal
functions 3. Call in HTTP handler before creating QueryRequest 4. Add
logging for debugging

**Verification**:

``` bash
# Test with curl
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "X-Energy-Solar: {\"battery_state_percent\": 85}" \
  -H "Content-Type: application/json" \
  -d '{"messages": [{"role": "user", "content": "test"}]}'

# Should see in logs: "Parsed X-Energy-Solar battery_pct=85"
```

**Time Estimate**: 3 hours

------------------------------------------------------------------------

# ## Task 1.3: EnergyOptimizer Heuristics (Day 3-4)

**File**: `pkg/orchestrator/energy_optimizer.go` (NEW)

``` go
// Create new file with EnergyOptimizer struct and methods
package orchestrator

import (
    "context"
    pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

type EnergyOptimizer struct {
    config EnergyOptimizerConfig
}

type EnergyOptimizerConfig struct {
    BatteryMinSafety    float32 // e.g. 0.20 = 20% minimum
    GridFallbackEnabled bool
    StrictThreshold     float32 // e.g. 0.30 = trigger strict mode < 30%
}

// Main method
func (opt *EnergyOptimizer) CalculateEnergyBudget(
    signals *pb.EnergySignals,
) *pb.EnergyBudget {
    // 1. Calculate available energy
    available := opt.calculateAvailableEnergy(signals)

    // 2. Determine priority
    priority := opt.determinePriority(signals)

    // 3. Determine mode
    mode := opt.determineBudgetMode(signals, available)

    // 4. Calculate latency SLA
    latencySLA := opt.calculateLatencySLA(signals, mode)

    // 5. Select preferred workers
    preferred := opt.selectPreferredWorkers(signals)

    return &pb.EnergyBudget{
        AvailableMws: available,
        Priority:     priority,
        Mode:         mode,
        MaxLatencyMs: latencySLA,
        PreferredWorkers: preferred,
    }
}

// Heuristic: Available Energy
func (opt *EnergyOptimizer) calculateAvailableEnergy(signals *pb.EnergySignals) float32 {
    if signals.Solar == nil {
        return 0
    }

    // Battery available (mW·s)
    batteryMWs := signals.Solar.BatteryAvailableMwh * 1_000 * 3_600

    // Solar forecast (mW·s)
    solarMWs := signals.Solar.ForecastedPowerNext1hW * 1_000 * 3_600

    // Total available
    total := batteryMWs + solarMWs

    // Reserve 10% for system
    reserve := total * 0.1

    return total - reserve
}

// Heuristic: Priority determination
func (opt *EnergyOptimizer) determinePriority(signals *pb.EnergySignals) string {
    if signals.Solar == nil || signals.Price == nil {
        return "balanced"
    }

    battery := signals.Solar.BatteryStatePercent
    pricePercentile := signals.Price.PricePercentile

    // High battery + cheap price → go for quality
    if battery > 0.8 || pricePercentile < 0.2 {
        return "quality"
    }

    // Low battery + expensive price → efficiency
    if battery < 0.3 || pricePercentile > 0.8 {
        return "efficiency"
    }

    return "balanced"
}

// Heuristic: Budget mode
func (opt *EnergyOptimizer) determineBudgetMode(signals *pb.EnergySignals, available float32) string {
    if signals.Solar == nil {
        return "advisory"
    }

    battery := signals.Solar.BatteryStatePercent
    gridActive := signals.Solar.GridConnectionActive

    // Strict: Battery very low + no grid
    if battery < opt.config.StrictThreshold && !gridActive {
        return "strict"
    }

    // Dynamic: Normal ops
    if battery > 0.2 {
        return "dynamic"
    }

    // Advisory: Plenty available
    return "advisory"
}

// Heuristic: Latency SLA
func (opt *EnergyOptimizer) calculateLatencySLA(signals *pb.EnergySignals, mode string) int32 {
    switch mode {
    case "strict":
        return 5000  // 5s max (save energy)
    case "dynamic":
        return 30000  // 30s normal
    case "advisory":
        return 60000  // 60s ok to take time
    default:
        return 30000
    }
}

// Heuristic: Preferred workers
func (opt *EnergyOptimizer) selectPreferredWorkers(signals *pb.EnergySignals) []string {
    if signals.Hardware == nil || len(signals.Hardware.AvailableWorkers) == 0 {
        return []string{"ollama", "ollama"}  // defaults
    }

    priority := opt.determinePriority(signals)

    // In efficiency mode: prefer CPU
    if priority == "efficiency" {
        return []string{"ollama-micro", "ollama-cpu"}
    }

    // In quality mode: prefer GPU if available
    if priority == "quality" && signals.Hardware.GpuUtilization < 0.8 {
        return []string{"ollama-gpu", "ollama-cpu"}
    }

    return signals.Hardware.AvailableWorkers
}
```

**Steps**: 1. Create new file `pkg/orchestrator/energy_optimizer.go` 2.
Implement EnergyOptimizer struct 3. Implement all heuristic methods 4.
Add unit tests in `energy_optimizer_test.go`

**Unit Tests**:

``` go
func TestCalculateEnergyBudget_HighBattery(t *testing.T) {
    opt := &EnergyOptimizer{config: EnergyOptimizerConfig{StrictThreshold: 0.3}}
    signals := &pb.EnergySignals{
        Solar: &pb.SolarSignal{
            BatteryStatePercent: 0.85,
            BatteryAvailableMwh: 8.5,
            ForecastedPowerNext1hW: 3000,
            GridConnectionActive: true,
        },
        Price: &pb.PriceSignal{PricePercentile: 0.1},
    }

    budget := opt.CalculateEnergyBudget(signals)

    assert.Equal(t, "quality", budget.Priority)
    assert.Equal(t, "advisory", budget.Mode)
    assert.Greater(t, budget.AvailableMws, float32(10_000_000))
}

func TestCalculateEnergyBudget_LowBattery(t *testing.T) {
    opt := &EnergyOptimizer{config: EnergyOptimizerConfig{StrictThreshold: 0.3}}
    signals := &pb.EnergySignals{
        Solar: &pb.SolarSignal{
            BatteryStatePercent: 0.22,
            BatteryAvailableMwh: 2.2,
            ForecastedPowerNext1hW: 300,
            GridConnectionActive: false,
        },
        Price: &pb.PriceSignal{PricePercentile: 0.9},
    }

    budget := opt.CalculateEnergyBudget(signals)

    assert.Equal(t, "efficiency", budget.Priority)
    assert.Equal(t, "strict", budget.Mode)
    assert.Equal(t, int32(5000), budget.MaxLatencyMs)
}
```

**Time Estimate**: 4 hours

------------------------------------------------------------------------

# # Phase 2: Integration (2 Weeks)

# ## Task 2.1: Orchestrator Energy Awareness (Day 1-3)

**File**: `pkg/orchestrator/server.go` - ERWEITERN

``` go
// In Ask() method, after existing code (around line 750):

// NEW: Extract energy signals from request
energyBudget := s.energyOptimizer.CalculateEnergyBudget(req.EnergySignals)
req.EnergyBudget = energyBudget

logging.Logger.Info("Energy budget calculated",
    zap.String("priority", energyBudget.Priority),
    zap.String("mode", energyBudget.Mode),
    zap.Float32("available_mws", energyBudget.AvailableMws),
)

// MODIFIED: Use energy-aware tier selection
var workerTier string
if energyBudget != nil && energyBudget.AvailableMws > 0 {
    workerTier = s.selectWorkerTierWithEnergy(req.QueryText, queryComplexity, energyBudget)
} else {
    workerTier = selectWorkerTier(req.QueryText, queryComplexity.IsComplex)
}

logging.Logger.Info("Worker tier selected",
    zap.String("tier", workerTier),
    zap.String("energy_priority", energyBudget.Priority),
)
```

**New function**:

``` go
func (s *Server) selectWorkerTierWithEnergy(
    query string,
    complexity *QueryComplexity,
    budget *pb.EnergyBudget,
) string {
    // Step 1: Base tier from complexity
    baseTier := s.mapComplexityToTier(complexity)

    // Step 2: Adjust by energy budget
    adjusted := s.adjustTierByEnergyBudget(baseTier, budget)

    // Step 3: Select available worker
    final := s.selectAvailableWorker(adjusted, budget.PreferredWorkers)

    return final
}
```

**Steps**: 1. Create selectWorkerTierWithEnergy() 2. Modify existing
selectWorkerTier() call 3. Update cascade hints with energy info 4. Add
logging

**Time Estimate**: 3 hours

------------------------------------------------------------------------

# ## Task 2.2: Cascade Energy Control (Day 4-5)

**File**: `pkg/orchestrator/worker_cascade.go` - ERWEITERN

``` go
// In executeWorkerCascade(), modify escalation logic:

// After measuring confidence:
shouldEscalate := s.shouldEscalateWithEnergy(
    confidence,
    workerTier,
    budget,  // NEW parameter
    isComplex,
)

if shouldEscalate {
    if budget.Mode == "strict" {
        // Don't escalate in strict mode
        logging.Logger.Info("Escalation blocked by strict energy mode",
            zap.String("tier", workerTier),
            zap.Float32("confidence", confidence),
        )
        return result  // Return best attempt
    }

    if workerTier != "big" {
        // Escalate to next tier
        return s.escalateToHigherTier(ctx, query, workerTier, budget, isComplex)
    }
}
```

**New function**:

``` go
func (s *Server) shouldEscalateWithEnergy(
    confidence float32,
    tier string,
    budget *pb.EnergyBudget,
    isComplex *QueryComplexity,
) bool {
    // Get threshold
    threshold := s.getConfidenceThreshold(tier, isComplex)

    // Check if confidence below threshold
    if confidence >= threshold {
        return false  // Good enough
    }

    // Don't escalate if at max tier
    if tier == "big" {
        return false
    }

    // Check energy availability for escalation
    nextTierCost := s.estimateEnergyForTier(s.getNextTier(tier))
    if budget.Mode == "strict" && nextTierCost > budget.AvailableMws/2 {
        return false  // Not enough energy for escalation
    }

    return true  // Escalate
}
```

**Time Estimate**: 3 hours

------------------------------------------------------------------------

# ## Task 2.3: Backend Selection with Hardware (Day 6-7)

**File**: `pkg/orchestrator/backend_selector.go` - ERWEITERN

``` go
// Modify SelectBackend() to use energy budget + hardware:

func SelectBackend(
    tier string,
    hardwareSignal *pb.HardwareSignal,
    energyBudget *pb.EnergyBudget,
) *Backend {
    candidates := s.getCandidatesForTier(tier)

    // Filter by energy
    candidates = s.filterByEnergyBudget(candidates, energyBudget)

    // Filter by hardware availability
    candidates = s.filterByHardwareAvailable(candidates, hardwareSignal)

    // Score by efficiency
    best := s.scoreByEfficiency(candidates, energyBudget.Priority)

    return best
}
```

**Time Estimate**: 3 hours

------------------------------------------------------------------------

# # Phase 3: Observability (4 Weeks)

# ## Task 3.1: Prometheus Metrics (Week 5)

**File**: `pkg/metrics/metrics.go` - ADD

``` go
var (
    energySolarGenerationW = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{Name: "energy_solar_generation_w"},
        []string{"node"},
    )

    energyBatteryPercent = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{Name: "energy_battery_percent"},
        []string{"node"},
    )

    orchestratorPriority = prometheus.NewCounterVec(
        prometheus.CounterOpts{Name: "orchestrator_priority_total"},
        []string{"priority"},  // efficiency, quality, balanced
    )

    orchestratorBudgetMode = prometheus.NewCounterVec(
        prometheus.CounterOpts{Name: "orchestrator_budget_mode_total"},
        []string{"mode"},  // strict, dynamic, advisory
    )

    cascadeEscalationsBlocked = prometheus.NewCounter(
        prometheus.CounterOpts{Name: "cascade_escalations_blocked_by_energy_total"},
    )
)

// In Ask() method:
energySolarGenerationW.WithLabelValues("local").Set(float64(energyBudget.AvailableMws))
orchestratorPriority.WithLabelValues(energyBudget.Priority).Inc()
orchestratorBudgetMode.WithLabelValues(energyBudget.Mode).Inc()
```

**Time Estimate**: 2 hours

------------------------------------------------------------------------

# ## Task 3.2: OpenWeb UI Integration (Week 6)

**File**: New UI component

``` typescript
// openwebui/src/lib/components/EnergyIndicator.svelte
<script>
    import { energyStore } from '../stores/energyStore';
</script>

<div class="energy-indicator">
    <div class="battery">
        <span>🔋 {$energyStore.batteryPercent}%</span>
    </div>
    <div class="solar">
        <span>☀️ {$energyStore.solarGeneration}W</span>
    </div>
    <div class="price">
        <span>💶 €{$energyStore.gridPrice}/kWh</span>
    </div>
    <div class="tier">
        <span>🟢 {$energyStore.tier} ({$energyStore.tierLatency}ms)</span>
    </div>
</div>

<style>
    .energy-indicator {
        display: flex;
        gap: 1rem;
        padding: 0.5rem;
        background: #f0f0f0;
        border-radius: 4px;
        font-size: 0.9rem;
    }
</style>
```

**Time Estimate**: 4 hours

------------------------------------------------------------------------

# ## Task 3.3: Monitoring Dashboard (Week 7-8)

**File**: Grafana dashboard JSON

``` json
{
    "dashboard": {
        "title": "Fluxibri Energy-Aware Orchestration",
        "panels": [
            {
                "title": "Energy Signal Status",
                "targets": [
                    {"expr": "energy_battery_percent"},
                    {"expr": "energy_solar_generation_w"},
                    {"expr": "energy_price_eur_kwh"}
                ]
            },
            {
                "title": "Tier Distribution",
                "targets": [
                    {"expr": "rate(orchestrator_requests_total[5m])"}
                ]
            },
            {
                "title": "Energy Efficiency",
                "targets": [
                    {"expr": "backend_tokens_per_second / backend_energy_per_token_mw"}
                ]
            }
        ]
    }
}
```

**Time Estimate**: 4 hours

------------------------------------------------------------------------

# # Implementation Checklist

# ## Phase 1: Foundation

-   [ ] Proto messages added
-   [ ] `protoc` regeneration successful
-   [ ] parseEnergySignals() implemented
-   [ ] Energy headers parsed in HTTP handler
-   [ ] EnergyOptimizer created with heuristics
-   [ ] Unit tests for EnergyOptimizer passing
-   [ ] Deployment tested with energy headers

# ## Phase 2: Integration

-   [ ] selectWorkerTierWithEnergy() implemented
-   [ ] selectWorkerTierWithEnergy() integrated in Ask()
-   [ ] Energy-aware tier selection tests passing
-   [ ] Cascade modified for energy-aware escalation
-   [ ] Escalation tests passing
-   [ ] Backend selection respects energy budget
-   [ ] Integration tests passing

# ## Phase 3: Observability

-   [ ] Prometheus metrics added
-   [ ] Metrics tested and recording data
-   [ ] OpenWeb UI energy indicator added
-   [ ] Grafana dashboard created
-   [ ] End-to-end test with energy signals
-   [ ] Performance benchmarks collected
-   [ ] Documentation updated

------------------------------------------------------------------------

# # Quick Testing Guide

# ## Manual Test 1: Energy-Aware Tier Selection

``` bash
# Test with energy headers
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "X-Energy-Solar: {\"battery_state_percent\": 85, \"battery_available_mwh\": 8.5}" \
  -H "X-Energy-Price: {\"price_eur_kwh\": 0.18, \"price_percentile\": 0.15}" \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Erkläre Quantencomputer ausführlich"}]
  }' | jq .

# Should see in response headers: x-tier: big (because energy abundant)
```

# ## Automated Test: Energy Budgets

``` bash
# Run integration tests
cd pkg/orchestrator
go test -v -run TestEnergyAwareOrchestration ./...

# Expected: All energy awareness tests passing
```

------------------------------------------------------------------------

# # Risk Mitigation

  -----------------------------------------------------------------------
  Risk                      Mitigation
  ------------------------- ---------------------------------------------
  Energy signals            Graceful fallback to environment defaults
  unavailable               

  Parsing errors in headers Log warnings, continue with defaults

  Strict mode too           User can override via env var
  restrictive               

  Cascade blocking          Return best attempt, log reason
  escalation                

  Backend unavailable       Fallback to next preferred worker
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # Success Metrics

✅ **After Phase 1**: - Energy signals can be parsed from HTTP headers -
EnergyOptimizer correctly calculates budget - Unit tests achieve 80%
coverage

✅ **After Phase 2**: - Tier selection respects energy budget (strict
mode tested) - Cascade respects energy constraints - Integration tests
passing - Single endpoint works with energy-aware queries

✅ **After Phase 3**: - Prometheus metrics show energy distribution -
OpenWeb UI displays energy status - Grafana dashboard shows real-time
monitoring - Performance benchmarks collected - End-to-end energy
optimization working
