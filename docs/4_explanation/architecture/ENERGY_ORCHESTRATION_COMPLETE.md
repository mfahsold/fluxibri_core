---
title: "# Executive Summary: Single Energy-Aware Endpoint"
updated: 2026-01-09
---

# # Executive Summary: Single Energy-Aware Endpoint

**Ziel**: Ein einzelner OpenAI-kompatible Endpunkt, der:

1.  **Energiesignale empfängt** (Photovoltaik-Batterie, Strompreis,
    Hardware-Status)
2.  **Diese verarbeitet** (Heuristiken, Optimierungsmodelle,
    Verfügbarkeit)
3.  **Orchestriert optimal** (Komplexität + Energie + Hardware →
    Tier-Auswahl)
4.  **Steuert llm-d Stack** (Ollama, ollama, llama.cpp Workers)
5.  **Mit OpenWeb UI verbunden** (Chat-Interface für Endnutzer)

```{=html}
<!-- -->
```
    ┌─────────────────────────────────────────────────────────────┐
    │                                                             │
    │  ENERGY SIGNALS                OpenWeb UI                   │
    │  (Solar, Battery, Price)       (Chat Interface)            │
    │         ↓                              ↓                    │
    │    ┌─────────────────────────────────────────┐             │
    │    │   Single OpenAI-Compatible Endpoint     │             │
    │    │   (api_server on Port 8100)              │             │
    │    │                                         │             │
    │    │  ┌──────────────────────────────────┐  │             │
    │    │  │  Energy Signal Receiver          │  │             │
    │    │  │ (HTTP Headers + Environment)     │  │             │
    │    │  └─────────────┬──────────────────┘  │             │
    │    │                │                      │             │
    │    │  ┌─────────────▼──────────────────┐  │             │
    │    │  │  Optimization Engine           │  │             │
    │    │  │ (Heuristics + Forecasting)     │  │             │
    │    │  └─────────────┬──────────────────┘  │             │
    │    │                │                      │             │
    │    │  ┌─────────────▼──────────────────┐  │             │
    │    │  │  Intelligent Orchestrator      │  │             │
    │    │  │ (Query + Energy + Hardware)    │  │             │
    │    │  └─────────────┬──────────────────┘  │             │
    │    │                │                      │             │
    │    └────────────────┼──────────────────────┘             │
    │                     │                                    │
    │         ┌───────────┼───────────┐                        │
    │         │           │           │                        │
    │         ↓           ↓           ↓                        │
    │    ┌─────────┐ ┌─────────┐ ┌─────────┐                 │
    │    │ Ollama  │ │ollama  │ │llama.cpp│                 │
    │    │ (Micro) │ │(Small)  │ │ (Big)   │                 │
    │    └─────────┘ └─────────┘ └─────────┘                 │
    │       (Port 11434)  (Port 8080)  (Port xxxx)           │
    │                                                        │
    │    Hardware Worker Nodes                              │
    │    (CPU + GPU, energy-aware scheduling)              │
    │                                                        │
    └─────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Part 1: Energy Signals → Orchestrator

# ## Layer 1: Energy Signal Sources

**A. Photovoltaik-Anlage mit Batterie**

``` go
// Source: Smart Meter / Energy Management System (EMS)
Energy Signal {
    CurrentPowerGeneration:  float64 // Watt jetzt produziert
    BatteryState:            float64 // 0.0-1.0 (0% - 100%)
    BatteryAvailableMWh:     float64 // Verfügbare Speicher-Energie
    ForecastedPowerNext1h:   float64 // Prognose für nächste Stunde
    GridConnectionActive:    bool    // Einspeisungsmöglichkeit?
    TimeUntilDarknessMs:     int64   // Wie lange noch Sonne?
}

// Transport: HTTP Header oder Environment Variable
X-Energy-Solar: {
    "generation_w": 2500,
    "battery_pct": 75,
    "battery_available_mwh": 4.2,
    "forecast_1h_w": 2300,
    "grid_active": true,
    "darkness_ms": 7200000
}
```

**B. Flexible Strompreise**

``` go
Energy Signal {
    CurrentPrice:            float64 // €/kWh jetzt
    PricePercentile:         float64 // 0.0-1.0 (billig-teuer)
    PriceSpike:              bool    // Momentan sehr teuer?
    NextPriceDrop:           int64   // ms bis Preis sinkt
    DayAheadMarket:          []float64 // Prognose nächste 24h
    CarbonIntensity:         float64 // kg CO2/kWh
}

// Transport: HTTP Header
X-Energy-Price: {
    "price_eur_kwh": 0.38,
    "percentile": 0.65,
    "spike": false,
    "price_drop_ms": 300000,
    "carbon_kg_co2_kwh": 0.42
}
```

**C. Hardware-Verfügbarkeit**

``` go
Energy Signal {
    AvailableWorkers:        []WorkerInfo // Welche Nodes verfügbar?
    GPUStatus:               GPUStatus    // GPU-Auslastung, Temperatur
    CPUFrequency:            []float64    // CPU-Taktung verfügbar
    PowerBudgetW:            float64      // Max Watt verfügbar jetzt
    ThermalHeadroom:         float64      // 0.0-1.0 (wie viel Kühlkapazität)
    NodeEnergyPerformance:   map[string]float64 // tokens/Watt pro Node
}

// Transport: HTTP Header
X-Energy-Hardware: {
    "available_workers": ["ollama-pi4", "ollama-gpu", "llama-tower"],
    "power_budget_w": 3500,
    "thermal_headroom": 0.6,
    "gpu_util": 0.45,
    "gpu_temp_c": 58
}
```

# ## Layer 2: Signal Ingestion (API Server)

**Dateiort**: `cmd/api_server/main.go`

``` go
// Neue Funktion: parseEnergySignals()
func parseEnergySignals(ctx *fasthttp.RequestCtx) (*EnergySignals, error) {
    signals := &EnergySignals{}

    // Parse X-Energy-Solar header
    solarHeader := string(ctx.Request.Header.Peek("X-Energy-Solar"))
    if solarHeader != "" {
        if err := json.Unmarshal([]byte(solarHeader), &signals.Solar); err != nil {
            logging.Logger.Warn("Invalid X-Energy-Solar header", zap.Error(err))
        }
    }

    // Parse X-Energy-Price header
    priceHeader := string(ctx.Request.Header.Peek("X-Energy-Price"))
    if priceHeader != "" {
        if err := json.Unmarshal([]byte(priceHeader), &signals.Price); err != nil {
            logging.Logger.Warn("Invalid X-Energy-Price header", zap.Error(err))
        }
    }

    // Parse X-Energy-Hardware header
    hwHeader := string(ctx.Request.Header.Peek("X-Energy-Hardware"))
    if hwHeader != "" {
        if err := json.Unmarshal([]byte(hwHeader), &signals.Hardware); err != nil {
            logging.Logger.Warn("Invalid X-Energy-Hardware header", zap.Error(err))
        }
    }

    // Fallback: Environment variables (wenn Header nicht gesetzt)
    signals.MergeWithEnvironment()

    return signals, nil
}

// In HTTP handler (POST /v1/chat/completions):
energySignals, _ := parseEnergySignals(ctx)

// Weiterleitung zu Orchestrator (gRPC)
askReq := &pb.QueryRequest{
    QueryText:        userMessage,
    // ... existing fields ...
    EnergySignals:    energySignals,  // NEW
}

client.Ask(ctx, askReq)
```

------------------------------------------------------------------------

# # Part 2: Energie-Optimierung & Orchestrierung

# ## Layer 3: Optimization Engine

**Dateiort**: `pkg/orchestrator/energy_optimizer.go` (NEU)

``` go
type EnergyOptimizer struct {
    // Heuristik-Modelle
    batteryModel    *BatteryDynamicsModel  // Batterie-Entladekurve
    solarForecast   *SolarForecastModel    // PV-Prognose
    priceModel      *ElectricityPriceModel // Strompreis-Heuristik

    // Konfiguration
    config          EnergyOptimizerConfig
}

// Hauptmethode: Berechne optimalen "Energy Headroom" für Query
func (opt *EnergyOptimizer) CalculateEnergyBudget(
    ctx context.Context,
    query *pb.QueryRequest,
    signals *EnergySignals,
) (*EnergyBudget, error) {

    // SCHRITT 1: Bestimme verfügbare Energie
    availableEnergy := opt.calculateAvailableEnergy(signals)
    // Beispiel: Battery 60% + Solar 2500W = ~1.5 kWh verfügbar nächste Stunde

    // SCHRITT 2: Bestimme Priorität basierend auf Strompreis + Batterie
    priority := opt.determinePriority(signals)
    // Wenn Batterie niedrig + Preis hoch: EFFICIENCY
    // Wenn Batterie hoch + Preis niedrig: QUALITY
    // Wenn Batterie OK + Preis mittel: BALANCED

    // SCHRITT 3: Berechne Energiebudget für diese Query
    budget := &EnergyBudget{
        AvailableMWs:     availableEnergy,
        Priority:         priority,
        Mode:             opt.determineBudgetMode(signals),
        MaxLatencyMs:     opt.calculateLatencySLA(signals),
        HardwareNodeList: opt.selectOptimalNodes(signals),
    }

    logging.Logger.Info("Energy budget calculated",
        zap.Float64("available_mws", budget.AvailableMWs),
        zap.String("priority", string(budget.Priority)),
        zap.Int32("latency_sla_ms", budget.MaxLatencyMs),
    )

    return budget, nil
}

// Heuristik 1: Verfügbare Energie berechnen
func (opt *EnergyOptimizer) calculateAvailableEnergy(signals *EnergySignals) float64 {
    // Batterie verfügbar (in mW·s)
    batteryAvailable := signals.Solar.BatteryAvailableMWh * 1_000 * 3_600

    // Solar-Input nächste Stunde (mW·s)
    solarAvailable := signals.Solar.ForecastedPowerNext1h * 1_000 * 3_600

    // Reserve (10%) für System-Overhead
    reservePool := batteryAvailable * 0.1

    // Verfügbar für Inferenz
    available := batteryAvailable + solarAvailable - reservePool

    return available
}

// Heuristik 2: Priorität bestimmen
func (opt *EnergyOptimizer) determinePriority(signals *EnergySignals) EnergyPriority {
    batteryPct := signals.Solar.BatteryState * 100
    pricePercentile := signals.Price.PricePercentile

    // Matrix:
    // Battery < 30% → EFFICIENCY (spare Energie)
    // Battery > 80% → QUALITY (nutze verfügbare Kapazität)
    // Price > 80th percentile → EFFICIENCY (teuer)
    // Price < 20th percentile → QUALITY (billig)

    case batteryPct < 30 || pricePercentile > 0.8:
        return EnergyPriority_EFFICIENCY
    case batteryPct > 80 || pricePercentile < 0.2:
        return EnergyPriority_QUALITY
    default:
        return EnergyPriority_BALANCED
}

// Heuristik 3: Budget-Modus bestimmen
func (opt *EnergyOptimizer) determineBudgetMode(signals *EnergySignals) BudgetMode {
    // STRICT: Energie knapp, kein Overshoot
    if signals.Solar.BatteryState < 0.3 && !signals.Solar.GridConnectionActive {
        return BudgetMode_STRICT
    }

    // DYNAMIC: Normal operations (fallback erlaubt)
    if signals.Solar.BatteryState > 0.2 {
        return BudgetMode_DYNAMIC
    }

    // ADVISORY: Plenty of energy available
    return BudgetMode_ADVISORY
}

// Heuristik 4: Optimal Hardware-Nodes auswählen
func (opt *EnergyOptimizer) selectOptimalNodes(signals *EnergySignals) []string {
    // Filter nach verfügbarem Strombudget
    // Sortiere nach Energie-Effizienz (tokens/Watt)
    // Priorisiere GPU wenn Preis billig + Batterie hoch

    // Beispiel Rückgabe: ["ollama-gpu-1", "ollama-pi4"] wenn effizient
}
```

# ## Layer 4: Intelligent Tier Selection

**Dateiort**: `pkg/orchestrator/server.go` - ERWEITERT

``` go
// Aktuell (Komplexität-basiert):
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
    // ... existing complexity scoring ...
}

// NEU (Energie + Komplexität + Hardware):
func (s *Server) selectWorkerTierWithEnergy(
    ctx context.Context,
    query string,
    complexity float64,
    energyBudget *EnergyBudget,
    signals *EnergySignals,
) string {

    // PHASE 1: Query-Komplexität → Basis-Tier
    baseTier := s.mapComplexityToTier(complexity)
    // Simple → micro, Medium → small, Complex → big

    // PHASE 2: Energy-Budget → Tier-Anpassung
    adjustedTier := s.adjustTierByEnergyBudget(baseTier, energyBudget)
    // Wenn Budget STRICT + baseTier=big: Fallback zu small

    // PHASE 3: Hardware-Verfügbarkeit → Finale Tier
    finalTier := s.selectAvailableWorker(adjustedTier, signals.Hardware.AvailableWorkers)
    // Wenn GPU nicht verfügbar: Use CPU-fallback

    // PHASE 4: Verifikation & Logging
    s.logTierSelection(query, complexity, energyBudget, finalTier)

    return finalTier
}

// Tier-Mapping mit Energie-Awareness
func (s *Server) adjustTierByEnergyBudget(baseTier string, budget *EnergyBudget) string {
    // Energie-Kosten pro Tier (Heuristik)
    tierCosts := map[string]float64{
        "micro": 100,  // 100 mW
        "small": 500,  // 500 mW
        "big":   1000, // 1000 mW
    }

    estimatedLatency := map[string]float64{
        "micro": 4500,   // ms
        "small": 8000,   // ms
        "big":   15000,  // ms
    }

    // In STRICT mode: Kann nicht escalieren
    if budget.Mode == BudgetMode_STRICT {
        allowedCost := budget.AvailableMWs / (float64(budget.MaxLatencyMs) / 1000)
        if tierCosts[baseTier] > allowedCost {
            // Tier zu teuer, downgrade
            return s.downgradeTier(baseTier)
        }
    }

    return baseTier
}
```

------------------------------------------------------------------------

# # Part 3: Worker Control via llm-d Stack

# ## Layer 5: Orchestrator → Backend Router

**Dateiort**: `pkg/orchestrator/worker_cascade.go` - ERWEITERT

``` go
// Cascade mit Energie-Awareness
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    query string,
    initialTier string,
    energyBudget *EnergyBudget,
    signals *EnergySignals,
) (*CascadeResult, error) {

    // Schritt 1: Bestimme Worker-Backend für Tier
    backend := s.selectBackendForTier(initialTier, signals.Hardware)
    // micro → Ollama (port 11434)
    // small → ollama CPU (port 8080)
    // big → ollama GPU (port 8080, GPU-enabled)

    // Schritt 2: System Prompt mit Energiehinweis injizieren
    systemPrompt := s.buildSystemPromptWithEnergyContext(initialTier, energyBudget)
    // Beispiel: "Beantworte prägnant. (Energiesparmodus)" wenn STRICT

    // Schritt 3: Token-Limits basierend auf Energie
    maxTokens := s.calculateMaxTokensForBudget(initialTier, energyBudget)
    // micro + STRICT → 128 tokens
    // big + QUALITY → 512 tokens

    // Schritt 4: Ausführen mit Timeout basierend auf SLA
    result, err := s.executeInference(ctx, backend, systemPrompt, maxTokens, energyBudget.MaxLatencyMs)

    // Schritt 5: Vertrauens-Messung (wie aktuell)
    confidence := s.measureResponseQuality(result.AnswerText)

    // Schritt 6: Energiebasierte Escalation-Logik
    if shouldEscalate := s.shouldEscalateWithEnergy(confidence, initialTier, energyBudget); shouldEscalate {
        // In STRICT mode: Nicht escalieren (Energie-Restriktion)
        if energyBudget.Mode == BudgetMode_STRICT {
            return result, nil // Beste Anstrengung zurückgeben
        }

        // In DYNAMIC/ADVISORY: Escalieren wenn möglich
        return s.escaladeToHigherTier(ctx, query, initialTier, energyBudget, signals)
    }

    // Erfolg: Energieverbrauch messen
    result.EnergyUsedMWs = s.measureActualEnergyUsage(result)
    return result, nil
}

// Backend-Selektion mit Hardware-Awareness
func (s *Server) selectBackendForTier(tier string, hardware *HardwareInfo) *Backend {
    switch tier {
    case "micro":
        // Olllama: leicht, schnell, für Pi geeignet
        return &Backend{
            Name:     "ollama-micro",
            Protocol: "http",
            Address:  "http://localhost:11434",
            Model:    "tinyllm:1.1b",
            MaxConcurrent: 1,
            ResourceLimits: ResourceLimits{
                MaxTokensPerSec: 20,
                MaxMemoryMB:     500,
                MaxPowerW:       100,
            },
        }

    case "small":
        // ollama CPU variant
        if hardware.CPUCores >= 4 {
            return &Backend{
                Name:     "ollama-small-cpu",
                Protocol: "http",
                Address:  "http://localhost:8080",
                Model:    "mistral:7b",
                MaxConcurrent: 2,
                ResourceLimits: ResourceLimits{
                    MaxTokensPerSec: 50,
                    MaxMemoryMB:     4000,
                    MaxPowerW:       500,
                },
            }
        }

    case "big":
        // ollama GPU variant (wenn verfügbar)
        if hardware.GPUAvailable && hardware.ThermalHeadroom > 0.3 {
            return &Backend{
                Name:     "ollama-big-gpu",
                Protocol: "http",
                Address:  "http://localhost:8080",
                Model:    "mistral:13b",
                MaxConcurrent: 1,
                Accelerator: "GPU",
                ResourceLimits: ResourceLimits{
                    MaxTokensPerSec: 100,
                    MaxMemoryMB:     8000,
                    MaxPowerW:       1000,
                },
            }
        }

        // Fallback: CPU variant
        return &Backend{
            Name:     "ollama-big-cpu",
            Protocol: "http",
            Address:  "http://localhost:8080",
            Model:    "mistral:13b",
            MaxConcurrent: 1,
            ResourceLimits: ResourceLimits{
                MaxTokensPerSec: 50,
                MaxMemoryMB:     8000,
                MaxPowerW:       800,
            },
        }
    }

    return nil
}

// System Prompt Injekt mit Energiekontext
func (s *Server) buildSystemPromptWithEnergyContext(tier string, budget *EnergyBudget) string {
    base := "Du bist ein hilfsbereiter KI-Assistent."

    switch budget.Priority {
    case EnergyPriority_EFFICIENCY:
        return base + "\n" +
            "Batterie niedrig: Antworte prägnant und effizient. " +
            "Verwende nur notwendige Details. " +
            "Ziel: Kurze, aussagekräftige Antwort."

    case EnergyPriority_QUALITY:
        return base + "\n" +
            "Energie reichlich verfügbar: Gib detaillierte, umfassende Antworten. " +
            "Nutze Beispiele und Erklärungen. " +
            "Ziel: Höchste Qualität."

    case EnergyPriority_BALANCED:
        return base + "\n" +
            "Balanciert: Antwort sollte informativ aber effizient sein."
    }

    return base
}
```

------------------------------------------------------------------------

# # Part 4: Praktischer Flow mit Beispiel

# ## Szenario: Nutzer fragt während Solar-Peak

**Input**:

``` http
POST /v1/chat/completions HTTP/1.1
Content-Type: application/json
X-Energy-Solar: {
    "generation_w": 3500,
    "battery_pct": 85,
    "battery_available_mwh": 8.5,
    "forecast_1h_w": 3200,
    "grid_active": true,
    "darkness_ms": 28800000
}
X-Energy-Price: {
    "price_eur_kwh": 0.18,
    "percentile": 0.15,
    "spike": false,
    "carbon_kg_co2_kwh": 0.12
}
X-Energy-Hardware: {
    "available_workers": ["ollama-pi4", "ollama-gpu-1", "llama-tower"],
    "power_budget_w": 3500,
    "thermal_headroom": 0.8,
    "gpu_util": 0.2,
    "gpu_temp_c": 42
}

{
    "messages": [{"role": "user", "content": "Erkläre Quantencomputer ausführlich"}],
    "model": "fluxibri"
}
```

**VERARBEITUNG IM DETAIL**:

**1. API Server empfängt Request**

    cmd/api_server/main.go
    ├─ parseRequest() → messages = ["Erkläre Quantencomputer ausführlich"]
    ├─ parseEnergySignals()
    │  ├─ X-Energy-Solar → SolarSignal {generation: 3500W, battery: 85%, ...}
    │  ├─ X-Energy-Price → PriceSignal {price: €0.18/kWh, percentile: 0.15, ...}
    │  └─ X-Energy-Hardware → HardwareSignal {workers: 3, gpu_util: 20%, ...}
    └─ Create gRPC QueryRequest with all signals

**2. Orchestrator.Ask() empfängt die gRPC Request**

    pkg/orchestrator/server.go:Ask()
    ├─ analyzeQueryComplexity("Erkläre Quantencomputer...")
    │  ├─ Pattern: "Erkläre" + technisches Thema
    │  ├─ Complexity Score: 0.75 (COMPLEX)
    │  └─ isComplex = true
    │
    ├─ energyOptimizer.CalculateEnergyBudget()
    │  ├─ Battery: 85% + Solar 3500W → Available: 12+ kWh nächste Stunde
    │  ├─ Price: 0.15 percentile (SEHR billig!)
    │  ├─ Priority: QUALITY (Batterie hoch + billig Strom)
    │  ├─ Mode: ADVISORY (Energie reichlich)
    │  └─ return EnergyBudget {
    │       AvailableMWs: 12_000_000,
    │       Priority: QUALITY,
    │       Mode: ADVISORY,
    │       MaxLatencyMs: 60000,  // Viel Zeit verfügbar
    │       HardwareNodeList: ["ollama-gpu-1", "llama-tower"]
    │     }
    │
    ├─ selectWorkerTierWithEnergy(query, 0.75, energyBudget, signals)
    │  ├─ mapComplexityToTier(0.75) → "big" (Qualität gefordert)
    │  ├─ adjustTierByEnergyBudget("big", budget)
    │  │  └─ Mode = ADVISORY → Kein downgrade nötig
    │  ├─ selectAvailableWorker("big", ["ollama-gpu-1", "llama-tower"])
    │  │  └─ GPU verfügbar + cool (42°C) → Nutze GPU
    │  └─ return "big"  (mit GPU Acceleration)
    │
    └─ executeWorkerCascade("Erkläre Quantencomputer...", "big", energyBudget)
       ├─ selectBackendForTier("big", hardware)
       │  └─ return Backend {
       │       Name: "ollama-big-gpu",
       │       Address: "http://localhost:8080",
       │       Model: "mistral:13b",
       │       GPU: true,
       │       MaxTokens: 512
       │     }
       │
       ├─ buildSystemPromptWithEnergyContext("big", QUALITY)
       │  └─ "Du bist hilfreich. Gib detaillierte Antworten. Nutze Beispiele..."
       │     (kein "Energiesparen" - Energie ist reichlich!)
       │
       ├─ executeInference on ollama GPU
       │  ├─ POST http://localhost:8080/v1/completions
       │  ├─ max_tokens: 512
       │  ├─ temperature: 0.7
       │  ├─ system_prompt: "...Nutze Beispiele..."
       │  └─ prompt: "Erkläre Quantencomputer ausführlich"
       │
       ├─ Response: "Quantencomputer sind revolutionäre Geräte, die...
       │  [500+ tokens, ausführliche Erklärung mit Beispielen]"
       │
       ├─ measureResponseQuality() → confidence: 0.92 (sehr gut!)
       ├─ shouldEscalate(0.92, "big", budget)?
       │  └─ confidence (0.92) ≥ threshold (0.8)? YES → Kein Escalation nötig
       │
       ├─ measureActualEnergyUsage()
       │  └─ Tokens: 512, Duration: 18s, Power: 950W avg
       │  └─ Energy: 512 tokens * 2.0 mW/token = 1024 mW·s = 0.28 kWh
       │
       └─ return CascadeResult {
            AnswerText: "Quantencomputer sind...",
            Confidence: 0.92,
            WorkerTier: "big",
            Escalated: false,
            EnergyUsedMWs: 1024,
            GenerationTimeMs: 18000,
            TokensPerSecond: 28.4,
            TotalTokens: 512,
            BackendUsed: "ollama-big-gpu"
          }

**3. Rückgabe an OpenWeb UI**

``` json
{
    "choices": [{
        "message": {
            "content": "Quantencomputer sind revolutionäre Geräte..."
        }
    }],
    "usage": {
        "prompt_tokens": 15,
        "completion_tokens": 512,
        "total_tokens": 527
    },
    "model": "fluxibri",
    "x-energy-used-mws": 1024,
    "x-energy-budget-remaining-mws": 10976000,
    "x-backend-used": "ollama-big-gpu",
    "x-tier": "big",
    "x-generation-time-ms": 18000
}
```

------------------------------------------------------------------------

# # Part 5: Alternative Szenarios

# ## Szenario 2: Batterie niedrig, Strom teuer

**Input**:

``` http
X-Energy-Solar: {
    "generation_w": 500,      // Wolken
    "battery_pct": 22,         // NIEDRIG!
    "battery_available_mwh": 2.2,
    "forecast_1h_w": 300,
    "grid_active": false,      // Netzwerk aus!
    "darkness_ms": 3600000
}
X-Energy-Price: {
    "price_eur_kwh": 0.82,     // TEUER!
    "percentile": 0.95,
    "spike": true
}
```

**VERARBEITUNG**:

        1. energyOptimizer.CalculateEnergyBudget()
       ├─ Available: ~2.5 kWh (sehr knapp!)
       ├─ Priority: EFFICIENCY (batterie < 30% + preis > 0.8)
       ├─ Mode: STRICT (batterie < 30% + kein Netz)
       └─ EnergyBudget: {
            AvailableMWs: 2_500_000,
            Priority: EFFICIENCY,
            Mode: STRICT,
            MaxLatencyMs: 5000  // Kurz, um Energie zu sparen
          }

        2. selectWorkerTierWithEnergy(query, 0.75, strict_budget)
       ├─ Basis-Tier würde "big" sein (komplexe Query)
       ├─ adjustTierByEnergyBudget() prüft:
       │  └─ big kostet 1000mW, aber nur 2.5kWh = 2.5s max
       │  └─ Zu kurz für gutes Ergebnis!
       ├─ Downgrade zu "small" (500mW → 5s möglich)
       └─ return "small"

        3. executeWorkerCascade("Erkläre Quantencomputer", "small", STRICT)
       ├─ selectBackendForTier("small")
       │  └─ CPU variant (GPU spart Energie)
       ├─ buildSystemPromptWithEnergyContext("small", EFFICIENCY)
       │  └─ "Batterie knapp. Antworte prägnant und effizient. Nur wesentliche Details."
       ├─ maxTokens: 128 (statt 512)
       ├─ executeInference() → kürzere Antwort
       ├─ confidence: 0.62 < threshold (0.6)? JA, escalate?
       │  └─ Mode = STRICT → NO ESCALATE! (Energie nicht verfügbar)
       └─ return result mit Energy-Warning

**OUTPUT**:

``` json
{
    "choices": [{
        "message": {
            "content": "Quantencomputer nutzen Quantenmechanik für Berechnungen..."
        }
    }],
    "usage": {
        "completion_tokens": 128
    },
    "x-energy-used-mws": 256,
    "x-energy-budget-remaining-mws": 2244000,
    "x-energy-warning": "strict_mode_enabled",
    "x-backend-used": "ollama-small-cpu",
    "x-tier": "small",
    "x-note": "Response shortened due to energy constraints. Battery at 22%."
}
```

------------------------------------------------------------------------

# # Part 6: Konfiguration für Single Endpoint

# ## .env Konfiguration

``` bash
# ============================================
# ENERGY-AWARE ORCHESTRATION CONFIG
# ============================================

# API Server (Single Endpoint für OpenWeb UI + Energy-Aware Clients)
API_ADDR=0.0.0.0:8100
API_CORS_ENABLED=true
API_CORS_ORIGINS=*

# Orchestrator (Backend)
ORCHESTRATOR_ADDR=0.0.0.0:9000
ORCHESTRATOR_ENABLE_METRICS=true

# Energy Signal Sources
ENERGY_SOLAR_ENABLED=true
ENERGY_SOLAR_SOURCE=http://energymeter:8080/api/solar  # Externe EMS
ENERGY_SOLAR_POLL_INTERVAL_MS=5000

ENERGY_PRICE_ENABLED=true
ENERGY_PRICE_SOURCE=http://awattar-api:8080/marketprice  # Externe Preis-API
ENERGY_PRICE_POLL_INTERVAL_MS=60000

ENERGY_HARDWARE_ENABLED=true
ENERGY_HARDWARE_POLL_INTERVAL_MS=2000

# Optimizer Heuristiken
ENERGY_OPTIMIZER_MODE=full  # full, simple, disabled
ENERGY_BATTERY_MIN_SAFETY=20  # % Mindestladung für Notfälle
ENERGY_GRID_FALLBACK=true     # Zu Netz wechseln bei Batterie kritisch?

# Backend Konfiguration
FLUXIBRI_BACKEND=ollama  # ollama als Haupt-Backend

# ollama (Small & Big Modelle)
ollama_ADDR=http://localhost:8080
ollama_MODEL_SMALL=mistral:7b
ollama_MODEL_BIG=mistral:13b

# Ollama (Micro Modell)
OLLAMA_ADDR=http://localhost:11434
OLLAMA_MODEL_MICRO=tinyllm:1.1b

# Hardware-Awareness
HARDWARE_MONITOR_ENABLED=true
GPU_AVAILABLE=true
GPU_MODEL=nvidia  # oder: amd, intel
GPU_MEMORY_MB=8000
CPU_CORES=8
THERMAL_MONITOR=true

# Redis (Service Discovery + State)
REDIS_ADDR=localhost:6379
REDIS_DB=0

# OpenWeb UI Integration
OPENWEBUI_COMPATIBLE_API=true
```

# ## docker-compose.yml für Single Endpoint

``` yaml
version: '3.8'

services:
# ============ Single Entry Point ============
  api-server:
    image: fluxibri/api-server:latest
    container_name: fluxibri-api-server
    ports:
      - "8100:8100"  # ← SINGLE ENDPOINT (OpenWeb UI connects here)
    environment:
      - API_ADDR=0.0.0.0:8100
      - ORCHESTRATOR_ADDR=orchestrator:9000
      - REDIS_ADDR=redis:6379
      - ENERGY_SOLAR_ENABLED=true
      - ENERGY_PRICE_ENABLED=true
      - ENERGY_HARDWARE_ENABLED=true
    depends_on:
      - orchestrator
      - redis
    networks:
      - fluxibri-net

# ============ Orchestrator ============
  orchestrator:
    image: fluxibri/orchestrator:latest
    container_name: fluxibri-orchestrator
    ports:
      - "9000:9000"
    environment:
      - ORCHESTRATOR_ADDR=0.0.0.0:9000
      - REDIS_ADDR=redis:6379
      - ENERGY_OPTIMIZER_ENABLED=true
    depends_on:
      - redis
    networks:
      - fluxibri-net

# ============ Backend Worker Nodes ============

# Micro: Ollama TinyLLM (schnell, energieeffizient)
  ollama-micro:
    image: ollama/ollama:latest
    container_name: fluxibri-ollama-micro
    ports:
      - "11434:11434"
    environment:
      - OLLAMA_NUM_PARALLEL=1
      - OLLAMA_NUM_THREADS=2
    volumes:
      - ollama-models:/root/.ollama
    networks:
      - fluxibri-net

# Small: ollama (CPU)
  ollama-small:
    image: ollama/ollama:latest
    container_name: fluxibri-ollama-small
    ports:
      - "8080:8080"
    environment:
      - MODELS=mistral:7b
      - ollama_BACKEND=llama.cpp
      - THREADS=4
      - MODELS_PATH=/models
    volumes:
      - ollama-models:/models
    networks:
      - fluxibri-net

# Big: ollama mit GPU (wenn verfügbar)
# (Falls GPU vorhanden: Kommentar entfernen)
# ollama-big-gpu:
# image: ollama/ollama:latest-gpu
# runtime: nvidia
# ...

# ============ Supporting Services ============

  redis:
    image: redis:7-alpine
    container_name: fluxibri-redis
    ports:
      - "6379:6379"
    networks:
      - fluxibri-net

# Energy Signal Receiver (optional externe EMS)
  energy-meter-bridge:
    image: fluxibri/energy-bridge:latest
    container_name: fluxibri-energy-bridge
    environment:
      - SOLAR_API_URL=http://inverter:80/api/  # Z.B. Fronius, SMA
      - PRICE_API_KEY=${AWATTAR_API_KEY}
      - HARDWARE_MONITOR_ENABLED=true
    networks:
      - fluxibri-net

networks:
  fluxibri-net:
    driver: bridge

volumes:
  ollama-models:
  ollama-models:
```

------------------------------------------------------------------------

# # Part 7: Integration mit OpenWeb UI

# ## OpenWeb UI Konfiguration

``` javascript
// openwebui/.env.local
VITE_API_BASE_URL=http://localhost:8100/api
VITE_API_VERSION=v1

// Neue UI-Elemente für Energy-Awareness:
// - Energy Indicator (oben rechts): Batterie % + Strompreis
// - Tier Indicator: "🟢 Big GPU (18s)" zeigt aktuellen Worker
// - Energy Budget: "📊 Energy: 10.5 kWh available"
```

# ## Custom OpenWeb UI Extension

``` typescript
// openwebui/src/lib/stores/energyStore.ts
import { writable } from 'svelte/store';

export const energyStore = writable({
    batteryPercent: 85,
    solarGeneration: 2500,
    gridPrice: 0.18,
    pricePercentile: 0.15,
    tier: 'big',
    tierLatency: 18000,
    energyUsed: 1024,
    energyBudgetRemaining: 10976000,
    backendUsed: 'ollama-big-gpu'
});

// In API Response parsen:
response.json().then(data => {
    energyStore.update(s => ({
        ...s,
        tier: data['x-tier'],
        energyUsed: data['x-energy-used-mws'],
        backendUsed: data['x-backend-used']
    }));
});
```

# ## UI Display

    ┌─────────────────────────────────────────────┐
    │  OpenWeb UI Chat Interface                   │
    ├─────────────────────────────────────────────┤
    │                                             │
    │  [Energy Indicator]                         │
    │  🔋 85% Battery  ☀️ 2500W Solar            │
    │  💶 €0.18/kWh (15th percentile - cheap!)   │
    │  🟢 Using: Big GPU (18s, ollama-big-gpu)  │
    │  📊 Energy Budget: 10.5 kWh available       │
    │                                             │
    │  [Chat History]                             │
    │  You: Erkläre Quantencomputer...           │
    │  Bot: Quantencomputer sind revolutionäre    │
    │        Geräte die...                        │
    │        [500+ token response]                │
    │                                             │
    │  [Metrics Below Message]                    │
    │  ⏱️ 18s  📊 512 tokens  ⚡ 256 mW·s used   │
    │                                             │
    └─────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Part 8: Monitoring & Observability

# ## Prometheus Metrics

# Energy Signals
    energy_solar_generation_w{node="local"} 2500
    energy_battery_percentage{node="local"} 85
    energy_price_eur_kwh 0.18
    energy_price_percentile 0.15

# Orchestration
    orchestrator_requests_total{tier="micro"} 1250
    orchestrator_requests_total{tier="small"} 890
    orchestrator_requests_total{tier="big"} 120

    orchestrator_tier_distribution{tier="micro"} 0.55
    orchestrator_tier_distribution{tier="small"} 0.39
    orchestrator_tier_distribution{tier="big"} 0.06

# Energy-Aware Decisions
    orchestrator_priority_efficiency_total 45
    orchestrator_priority_quality_total 12
    orchestrator_priority_balanced_total 38

    orchestrator_budget_mode_strict_total 8
    orchestrator_budget_mode_dynamic_total 55
    orchestrator_budget_mode_advisory_total 32

# Cascade Performance
    cascade_escalations_total{reason="low_confidence"} 15
    cascade_escalations_blocked_by_energy 3
    cascade_avg_confidence{tier="micro"} 0.68
    cascade_avg_confidence{tier="small"} 0.82
    cascade_avg_confidence{tier="big"} 0.91

# Backend Performance
    backend_inference_duration_ms{backend="ollama"} 4500
    backend_inference_duration_ms{backend="ollama-cpu"} 8200
    backend_inference_duration_ms{backend="ollama-gpu"} 18000

    backend_tokens_per_second{backend="ollama"} 11.2
    backend_tokens_per_second{backend="ollama-cpu"} 22.4
    backend_tokens_per_second{backend="ollama-gpu"} 84.3

# Energy Efficiency
    backend_energy_per_token_mw{backend="ollama"} 0.8
    backend_energy_per_token_mw{backend="ollama-cpu"} 2.2
    backend_energy_per_token_mw{backend="ollama-gpu"} 1.8

------------------------------------------------------------------------

# # Summary: Architecture Components

  ------------------------------------------------------------------------------------
  Component             Funktion            Input                  Output
  --------------------- ------------------- ---------------------- -------------------
  **API Server**        Single Endpoint     HTTP Requests + Energy gRPC to
                                            Headers                Orchestrator

  **Energy Signals**    Sammelt             Solar/Preis/Hardware   EnergyBudget
                        Energiedaten        APIs                   

  **Optimizer**         Berechnet           Signals + Heuristiken  Priority + Mode
                        Energiebudget                              

  **Tier Selection**    Wählt Worker-Größe  Komplexität + Budget + Tier
                                            Hardware               (micro/small/big)

  **Cascade Executor**  Führt Inferenz aus  Tier + Backend +       Ergebnis + Energie
                                            Energy                 

  **Backend Router**    Wählt Hardware      Tier + Verfügbarkeit   HTTP/gRPC Backend

  **OpenWeb UI**        Chat Interface      Orchestrator Response  Chat Display
  ------------------------------------------------------------------------------------

**Gesamtziel**: Ein Endpunkt, der alle Energiesignale nutzt, um optimale
Inferenz-Entscheidungen zu treffen und verfügbare Hardware
effizienzbasiert zu nutzen. ✅
