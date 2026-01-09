---
title: "# 🎯 Das Gesamtziel"
updated: 2026-01-09
---

# # 🎯 Das Gesamtziel

Ein **einzelner OpenAI-kompatibler Endpunkt** (Port 8100) der:

    ┌─────────────────────────────────────┐
    │  SINGLE ENDPOINT                    │
    │  api_server:8100                    │
    │  ├─ OpenWeb UI → Chat Interface    │
    │ ├─ Energy Signals ← (Solar/Preis)  │
    │ └─ gRPC → Orchestrator             │
    └──────────────┬──────────────────────┘
                  │
            Energieoptimiert
             Orchestriert
                  │
        ┌─────────┼─────────┐
        │         │         │
        ↓         ↓         ↓
    Ollama    ollama   llama.cpp
    Micro     Small/CPU Big/GPU

# # 📚 Documentation Structure

Ich habe 5 umfassende Dokumente erstellt, die das System vollständig
erklären:

# ## 1. **ENERGY_ORCHESTRATION_COMPLETE.md** (Hauptdokument)

**Länge**: 1,200 Zeilen \| **Lesen**: 45 Minuten

**Inhalte**: - **Part 1**: Energy Signals → Orchestrator -
Solar/Battery/Price/Hardware Signale - Signal-Quellen und Transport
(HTTP Headers) - Ingestion im API Server

-   **Part 2**: Energie-Optimierung & Orchestrierung
    - EnergyOptimizer mit 4 Heuristiken
    - Verfügbare Energie berechnen
    - Priorität bestimmen (Quality/Efficiency/Balanced)
    - Budget-Modus (Strict/Dynamic/Advisory)
    - Energie-bewusste Tier-Auswahl
-   **Part 3**: Worker Control via llm-d Stack
    - Cascade Execution mit Energie-Awareness
    - Backend-Selektion nach Hardware
    - System Prompt Injection mit Energiekontext
    - Token-Limits basierend auf Budget
-   **Part 4**: Praktischer Flow mit Beispiel
    - Szenario 1: Solar-Peak (Batterie 85%, billig)
        - → Nutzt Big GPU, detaillierte Antwort
    - Szenario 2: Batterie niedrig, teuer
        - → Downgrade zu Small CPU, kurze Antwort
-   **Part 5-8**: Docker-Compose, OpenWeb UI, Monitoring

**👉 START HERE**: Lesen Sie Part 1-4 für das konzeptuelle Verständnis

------------------------------------------------------------------------

# ## 2. **ENERGY_IMPLEMENTATION_ROADMAP.md** (Umsetzungsplan)

**Länge**: 700 Zeilen \| **Lesen**: 30 Minuten

**Gliederung**: - **Phase 1 (2 Wochen)**: Foundation - Task 1.1: Proto
Extension (EnergySignals, EnergyBudget) - Task 1.2: HTTP Header Parsing
(parseEnergySignals()) - Task 1.3: EnergyOptimizer Heuristics (4
methods)

-   **Phase 2 (2 Wochen)**: Integration
    - Task 2.1: Orchestrator Energy Awareness
    - Task 2.2: Cascade Energy Control
    - Task 2.3: Backend Selection
-   **Phase 3 (4 Wochen)**: Observability
    - Task 3.1: Prometheus Metrics
    - Task 3.2: OpenWeb UI Integration
    - Task 3.3: Grafana Dashboard

**Pro Task**: Konkrete Code-Snippets, Time Estimates, Tests

**👉 USE THIS TO**: Implementieren Sie die Lösung schrittweise

------------------------------------------------------------------------

# ## 3. Frühere Dokumente (bereits erstellt)

# ### ORCHESTRATION_CONTROL_DETAILED.md

**Länge**: 600 Zeilen \| **Fokus**: Wie Orchestration aktuell
funktioniert

-   3-Schicht-Architektur (Query Analysis → Tier Selection → Cascade)
-   Aktuelle Control Flow
-   Injection Points identifiziert
-   Energie-Integration Gaps

# ### ORCHESTRATOR_CONTROL_FLOW.md

**Länge**: 800 Zeilen \| **Fokus**: Detaillierte technische Tiefe

-   Parallel Orchestration (für komplexe Queries)
-   HTTP backend communication
-   gRPC worker communication
-   Full Request Lifecycle

# ### ENERGY_ORCHESTRATION_SUMMARY.md

**Länge**: 400 Zeilen \| **Fokus**: Übersicht und Roadmap

------------------------------------------------------------------------

# # 🏗️ Architektur Layers

    ┌───────────────────────────────────────────────────────┐
    │ LAYER 1: Energy Signal Sources                        │
    │ ├─ Photovoltaik-Anlage (Solar)                       │
    │ ├─ Batterie-Management-System                        │
    │ ├─ Strompreis-API (z.B. awattar, EPEX)              │
    │ └─ Hardware-Monitor (CPU/GPU Status)                 │
    └────────────────┬────────────────────────────────────┘
                     │ HTTP Headers: X-Energy-*
                     ↓
    ┌───────────────────────────────────────────────────────┐
    │ LAYER 2: API Server (Port 8100)                       │
    │ └─ parseEnergySignals() → QueryRequest               │
    └────────────────┬────────────────────────────────────┘
                     │ gRPC Orchestrator.Ask()
                     ↓
    ┌───────────────────────────────────────────────────────┐
    │ LAYER 3: Orchestrator (Port 9000)                     │
    │ ├─ EnergyOptimizer.CalculateEnergyBudget()           │
    │ ├─ selectWorkerTierWithEnergy()                       │
    │ └─ executeWorkerCascade(with energy awareness)        │
    └────────────────┬────────────────────────────────────┘
                     │ HTTP/gRPC Backend
                     ↓
    ┌───────────────────────────────────────────────────────┐
    │ LAYER 4: Worker Backends                              │
    │ ├─ Ollama Micro (TinyLLM 1.1B, 11434)                │
    │ ├─ ollama Small (Mistral 7B, 8080)                  │
    │ └─ ollama Big (Mistral 13B+, 8080, GPU)            │
    └────────────────┬────────────────────────────────────┘
                     │
                     ↓
    ┌───────────────────────────────────────────────────────┐
    │ LAYER 5: Response + Energy Metadata                   │
    │ ├─ answer_text                                        │
    │ ├─ x-tier: "big"                                      │
    │ ├─ x-energy-used-mws: 1024                           │
    │ ├─ x-backend-used: "ollama-big-gpu"                │
    │ └─ x-generation-time-ms: 18000                        │
    └───────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # 🔄 Decision Flow

    Input: User Query + Energy Signals
        │
        ├─→ [Query Complexity Analysis]
        │   └─ Score: 0.0-1.0
        │       (length + word_count + patterns)
        │
        ├─→ [Energy Optimizer]
        │   ├─ Available Energy
        │   │  └─ Battery + Solar Forecast - Reserve
        │   ├─ Priority
        │   │  └─ Quality / Efficiency / Balanced
        │   ├─ Mode
        │   │  └─ Strict / Dynamic / Advisory
        │   └─ → EnergyBudget
        │
        ├─→ [Intelligent Tier Selection]
        │   ├─ Base Tier (from complexity)
        │   ├─ Adjust by Energy (if STRICT: downgrade)
        │   ├─ Select Available Worker
        │   └─ → "micro" / "small" / "big"
        │
        ├─→ [Cascade Execution]
        │   ├─ Backend Selection (Ollama/ollama/GPU)
        │   ├─ System Prompt Injection (Quality/Efficiency)
        │   ├─ Token Limit Scaling
        │   ├─ Inference Execution
        │   ├─ Confidence Measurement
        │   ├─ Escalation Logic (respects Energy Budget)
        │   └─ → CascadeResult
        │
        └─→ [Response + Metadata]
            └─ Answer + Energy Info

------------------------------------------------------------------------

# # 💾 Configuration Example

# ## .env für Energy-Aware Orchestration

``` bash
# Single Endpoint
API_ADDR=0.0.0.0:8100
ORCHESTRATOR_ADDR=orchestrator:9000

# Energy Signals
ENERGY_OPTIMIZER_MODE=full
ENERGY_SOLAR_ENABLED=true
ENERGY_PRICE_ENABLED=true
ENERGY_HARDWARE_ENABLED=true

# Energy Safety
ENERGY_BATTERY_MIN_SAFETY=20        # 20% Notfalltarif
ENERGY_GRID_FALLBACK=true           # Zu Netz switchen wenn kritisch

# Backends
FLUXIBRI_BACKEND=ollama
ollama_ADDR=http://ollama:8080
ollama_MODEL_SMALL=mistral:7b
ollama_MODEL_BIG=mistral:13b
OLLAMA_ADDR=http://ollama:11434
OLLAMA_MODEL_MICRO=tinyllm:1.1b

# Hardware
GPU_AVAILABLE=true
GPU_MODEL=nvidia
GPU_MEMORY_MB=8000
CPU_CORES=8
```

------------------------------------------------------------------------

# # 📊 Energie-Heuristiken (Heart of the System)

# ## Heuristik 1: Verfügbare Energie

    Available Energy = Battery Stored + Solar Forecast - System Reserve
                     = (8.5 GWh * 3600) + (3500W * 3600) - (10%)
                     = 12+ kWh für die nächste Stunde

# ## Heuristik 2: Priorität

    IF battery > 80% OR price < 20th percentile → QUALITY
       (Batterie voll, Strom billig → nutze große Modelle)

    ELSE IF battery < 30% OR price > 80th percentile → EFFICIENCY
       (Batterie niedrig, Strom teuer → spare Energie)

    ELSE → BALANCED
       (Normal operations)

# ## Heuristik 3: Budget-Modus

    IF battery < 30% AND grid_inactive → STRICT
       (Batterie niedrig, kein Netz: kein Escalation!)

    ELSE IF battery > 20% → DYNAMIC
       (Normal: fallback if needed)

    ELSE → ADVISORY
       (Energie reichlich, no worries)

# ## Heuristik 4: Tier Downgrade (STRICT Mode)

    Basis-Tier (from complexity) = "big"
    Available Energy = 2.5 kWh
    Estimated Cost of "big" = 1000mW * 5s = 5kWh (zu viel!)
    → Downgrade zu "small" (500mW * 5s = 2.5kWh, passt!)

------------------------------------------------------------------------

# # 🚀 Quick Start: Was Sie tun müssen

# ## Option A: Nur verstehen (30 Min)

1.  Lesen Sie **ENERGY_ORCHESTRATION_COMPLETE.md** Part 1-4
2.  Verstehen Sie die 4 Energie-Heuristiken oben
3.  Sie wissen jetzt, wie das System funktioniert ✅

# ## Option B: Implementieren (6-8 Wochen)

Folgen Sie **ENERGY_IMPLEMENTATION_ROADMAP.md**:

**Phase 1 (2 Wochen)**: - \[ \] Proto Extension (EnergySignals,
EnergyBudget) - \[ \] HTTP Header Parsing (parseEnergySignals) - \[ \]
EnergyOptimizer implementation

**Phase 2 (2 Wochen)**: - \[ \] selectWorkerTierWithEnergy() - \[ \]
Cascade energy constraints - \[ \] Backend selection

**Phase 3 (4 Wochen)**: - \[ \] Prometheus metrics - \[ \] OpenWeb UI
integration - \[ \] Monitoring dashboard

# ## Option C: Prototypieren (1-2 Wochen)

``` bash
# Starten Sie mit Task 1.1-1.3 (Proto + Header Parsing + EnergyOptimizer)
# Das ist die Foundation - ohne dies funktioniert nichts

# Dann Task 2.1 (Orchestrator Energy Awareness)
# Jetzt können Sie mit Energy Headers testen

# Machen Sie dann ein ganzes E2E-Szenario
# Sollte funktionieren!
```

------------------------------------------------------------------------

# # 🔗 Dokumente Verknüpfung

    START
      │
      ├─→ Wollen Sie das System VERSTEHEN?
      │   └─ ENERGY_ORCHESTRATION_COMPLETE.md
      │      (Part 1-4: Architecture + Examples)
      │
      ├─→ Wollen Sie es IMPLEMENTIEREN?
      │   └─ ENERGY_IMPLEMENTATION_ROADMAP.md
      │      (Phase 1-3: Konkrete Tasks + Code)
      │
      ├─→ Wollen Sie es TECHNISCH VERTIEFEN?
      │   ├─ ORCHESTRATOR_CONTROL_DETAILED.md
      │   │  (Wie funktioniert aktuelle Orchestration)
      │   ├─ ORCHESTRATOR_CONTROL_FLOW.md
      │   │  (Detaillierte technische Tiefe)
      │   └─ Frühere Energy-Docs
      │      (RFC 7231, Headers, Backend Selection)
      │
      └─→ Wollen Sie ein SZENARIO DURCHSPIELEN?
          └─ ENERGY_ORCHESTRATION_COMPLETE.md Part 4
             (2 konkrete Szenarien mit Daten)

------------------------------------------------------------------------

# # ✅ Implementation Checklist

# ## Vor Phase 1 Start

-   [ ] Haben Sie alle Dokumente überflogen?
-   [ ] Verstehen Sie die 4 Energie-Heuristiken?
-   [ ] Haben Sie die aktuellen Dateien identifiziert (server.go, etc.)?

# ## Nach Phase 1

-   [ ] Proto generiert und kompiliert
-   [ ] parseEnergySignals() arbeitet mit Test-Headers
-   [ ] EnergyOptimizer gibt konsistente Budgets zurück
-   [ ] Unit Tests für EnergyOptimizer passing

# ## Nach Phase 2

-   [ ] selectWorkerTierWithEnergy() respektiert Energy Budget
-   [ ] Cascade escaliert nicht in STRICT mode
-   [ ] Backend-Auswahl arbeitet
-   [ ] Integration Tests passing

# ## Nach Phase 3

-   [ ] Prometheus metrics zeigen Energy Distribution
-   [ ] OpenWeb UI zeigt Energy Status
-   [ ] Grafana Dashboard live
-   [ ] End-to-End mit echten Energy Signals getestet

------------------------------------------------------------------------

# # 🎓 Key Learnings

# ## Problem (VOR Energy Integration)

    User fragt um 14:00 (Solar-Peak, Batterie 85%)
    → System nutzt "micro" Tier (einfach zu stark spart)
    → Antwortet in 4 Sekunden mit schlechter Qualität
    → Nutzer unzufrieden, obwohl Energie reichlich!

# ## Lösung (NACH Energy Integration)

    User fragt um 14:00 (Solar-Peak, Batterie 85%)
    → energyOptimizer: "Quality" priority (Batterie voll!)
    → selectWorkerTierWithEnergy: "big" Tier (kann es uns leisten)
    → Antwortet in 18 Sekunden mit hoher Qualität
    → Nutzer zufrieden, Energie effizient genutzt!

------------------------------------------------------------------------

# # 📞 Support & Questions

Wenn Sie Fragen haben:

1.  **Verständnis-Fragen**: Lesen Sie ENERGY_ORCHESTRATION_COMPLETE.md
    noch mal
2.  **Implementations-Fragen**: Schauen Sie
    ENERGY_IMPLEMENTATION_ROADMAP.md
3.  **Technische Tiefe**: ORCHESTRATOR_CONTROL_FLOW.md
4.  **Beispiele**: ENERGY_ORCHESTRATION_COMPLETE.md Part 4

------------------------------------------------------------------------

# # 🎯 End Result

Nach Implementierung haben Sie:

    ┌─────────────────────────────────────────┐
    │                                         │
    │  SINGLE ENDPOINT                        │
    │  :8100/v1/chat/completions              │
    │                                         │
    │  ✅ Energy-Aware                        │
    │  ✅ Tier-Optimized                      │
    │  ✅ Hardware-Aware                      │
    │  ✅ Multi-Worker (Micro/Small/Big)     │
    │  ✅ Cascade with Constraints            │
    │  ✅ Observable (Prometheus + Grafana)   │
    │  ✅ OpenWeb UI Compatible               │
    │                                         │
    │  Nutzt optimal:                         │
    │  - Photovoltaik + Batterie             │
    │  - Flexible Strompreise                │
    │  - Vorhandene Hardware-Nodes           │
    │                                         │
    └─────────────────────────────────────────┘

------------------------------------------------------------------------

**Nächster Schritt**: Wählen Sie Ihre Option (Verstehen / Implementieren
/ Prototypieren) und starten Sie mit dem entsprechenden Dokument! 🚀
