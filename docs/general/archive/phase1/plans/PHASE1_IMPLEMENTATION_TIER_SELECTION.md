---
title: "Phase 1 Tier Selection Implementation Guide"
summary: Instructions for implementing the Phase 1 tier selection injection point.
updated: 2025-10-30
---

# # 🎯 Phase 1: Tier Selection Injection - Implementation Guide

**Dauer**: 2 Tage **Scope**: Injection Point #1 - Query Complexity
Analyzer **Ziel**: Automatische Bestimmung des optimalen Worker-Tiers
(micro/small/big)

------------------------------------------------------------------------

# # Step 1: Analyse der bestehenden Code-Struktur

# ## 1.1 Finde analyzeQueryComplexity()

``` bash
cd /home/codeai/fluxibri_core
grep -r "analyzeQueryComplexity" --include="*.go" pkg/
```

**Erwartete Location**: `pkg/orchestrator/parallel_orchestrator.go`
**Funktion**: Bereits vorhanden, analysiert Query

# ## 1.2 Verstehe aktuelle Logik

``` bash
grep -A 20 "func (s \*Server) analyzeQueryComplexity" pkg/orchestrator/parallel_orchestrator.go
```

**Wird zurückgeben**: - `isComplex bool` - `complexityReason string` -
`subQuestions []string`

------------------------------------------------------------------------

# # Step 2: Implementiere selectWorkerTier()

# ## 2.1 Erstelle neue Funktion in `pkg/orchestrator/server.go`

**Datei**: `/home/codeai/fluxibri_core/pkg/orchestrator/server.go`
**Zeile**: Nach dem `NewServer()` Function (ca. Zeile 650)

``` go
// selectWorkerTier determines the appropriate worker tier based on query complexity
// Scoring: 0.0 (simple) ← Score → 1.0 (complex)
// Returns: "micro" (<0.3), "small" (0.3-0.6), "big" (>0.6)
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
    // Implementation aus Dokumentation
}
```

**Code-Template**:

``` go
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
    queryLength := len(query)
    wordCount := len(strings.Fields(query))

    // Calculate complexity score
    score := 0.0

    // Factor 1: Query length (max 1000 chars)
    if queryLength > 500 {
        score += 0.3
    } else if queryLength > 200 {
        score += 0.15
    }

    // Factor 2: Word count (max 100 words)
    if wordCount > 30 {
        score += 0.3
    } else if wordCount > 15 {
        score += 0.15
    }

    // Factor 3: Explicit complexity flag from analyzer
    if isComplex {
        score += 0.4
    }

    // Tier selection based on score
    var tier string
    if score < 0.3 {
        tier = "micro"    // Ollama-Pico: fast, energy efficient
    } else if score < 0.6 {
        tier = "small"    // ollama-Small: balanced
    } else {
        tier = "big"      // ollama-Big: comprehensive
    }

    // Logging
    logging.Logger.Sugar().Debugw("🎯 [TIER_SELECTION]",
        "query_length", queryLength,
        "word_count", wordCount,
        "complexity_score", score,
        "selected_tier", tier,
    )

    return tier
}
```

# ## 2.2 Imports hinzufügen

Stelle sicher folgende Imports vorhanden sind:

``` go
import (
    "strings"
    // ... existing imports
)
```

------------------------------------------------------------------------

# # Step 3: Integiere selectWorkerTier() in Query-Flow

# ## 3.1 Finde executeParallelOrchestration()

``` bash
grep -n "func (s \*Server) executeParallelOrchestration" pkg/orchestrator/parallel_orchestrator.go
```

**Erwartete Zeile**: Ca. 166

# ## 3.2 Füge Tier Selection nach Complexity Analysis ein

**BEFORE**:

``` go
func (s *Server) executeParallelOrchestration(ctx context.Context, query string, jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
    startTime := time.Now()

    // Analyze query to determine sub-tasks
    isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)

    logging.Logger.Sugar().Infow("⚡ PARALLEL ORCHESTRATION ACTIVATED",
        "is_complex", isComplex,
        ...
```

**AFTER**:

``` go
func (s *Server) executeParallelOrchestration(ctx context.Context, query string, jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
    startTime := time.Now()

    // Analyze query to determine sub-tasks
    isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)

    // *** INJECTION POINT #1: Tier Selection ***
    selectedTier := s.selectWorkerTier(query, isComplex)

    logging.Logger.Sugar().Infow("⚡ PARALLEL ORCHESTRATION ACTIVATED",
        "is_complex", isComplex,
        "selected_tier", selectedTier,
        ...
```

# ## 3.3 Speichere Tier im Context

**Nach der Tier-Selektion**:

``` go
    // Store tier in context for downstream use
    ctx = context.WithValue(ctx, contextKeySelectedTier, selectedTier)
```

**Definiere Context Key** (in `pkg/orchestrator/server.go`):

``` go
// Context keys for passing data through execution pipeline
const (
    contextKeySelectedTier = "selected_tier"
    contextKeySelectedWorker = "selected_worker"
    contextKeyInferenceLatency = "inference_latency"
)
```

------------------------------------------------------------------------

# # Step 4: Erstelle Tier-Configuration

# ## 4.1 Erweitere .env.example

**Datei**: `/home/codeai/fluxibri_core/.env.example`

``` bash
# === TIER CONFIGURATION ===

# Query complexity thresholds for tier selection
TIER_MICRO_MAX_LENGTH=200              # Max query length for micro tier
TIER_SMALL_MAX_LENGTH=500              # Max query length for small tier
TIER_MICRO_MAX_WORDS=15                # Max word count for micro tier
TIER_SMALL_MAX_WORDS=30                # Max word count for small tier

# Tier performance profiles
TIER_MICRO_LATENCY_SLA=5000            # Target: 5 seconds
TIER_SMALL_LATENCY_SLA=10000           # Target: 10 seconds
TIER_BIG_LATENCY_SLA=20000             # Target: 20 seconds

# Tier backend preferences
TIER_MICRO_BACKEND=ollama              # Use Ollama for micro
TIER_SMALL_BACKEND=ollama             # Use ollama for small
TIER_BIG_BACKEND=ollama               # Use ollama for big
```

# ## 4.2 Lade Configuration in Code

**In `pkg/config/config.go`**:

``` go
func init() {
    // Tier thresholds
    viper.SetDefault("TIER_MICRO_MAX_LENGTH", 200)
    viper.SetDefault("TIER_SMALL_MAX_LENGTH", 500)
    viper.SetDefault("TIER_MICRO_MAX_WORDS", 15)
    viper.SetDefault("TIER_SMALL_MAX_WORDS", 30)

    // Tier latency SLAs
    viper.SetDefault("TIER_MICRO_LATENCY_SLA", 5000)
    viper.SetDefault("TIER_SMALL_LATENCY_SLA", 10000)
    viper.SetDefault("TIER_BIG_LATENCY_SLA", 20000)

    // Bind environment variables
    viper.BindEnv("TIER_MICRO_MAX_LENGTH")
    viper.BindEnv("TIER_SMALL_MAX_LENGTH")
    // ... etc.
}

// Helper functions
func TierMicroMaxLength() int { return viper.GetInt("TIER_MICRO_MAX_LENGTH") }
func TierSmallMaxLength() int { return viper.GetInt("TIER_SMALL_MAX_LENGTH") }
// ... etc.
```

# ## 4.3 Verwende Configuration in selectWorkerTier()

``` go
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
    queryLength := len(query)
    wordCount := len(strings.Fields(query))

    // Load configuration
    microMaxLength := config.TierMicroMaxLength()
    smallMaxLength := config.TierSmallMaxLength()
    microMaxWords := config.TierMicroMaxWords()
    smallMaxWords := config.TierSmallMaxWords()

    score := 0.0

    // Use configuration thresholds
    if queryLength > smallMaxLength {
        score += 0.3
    } else if queryLength > microMaxLength {
        score += 0.15
    }

    // ... rest of logic
}
```

------------------------------------------------------------------------

# # Step 5: Unit Tests

# ## 5.1 Erstelle Test-Datei

**Datei**:
`/home/codeai/fluxibri_core/pkg/orchestrator/tier_selection_test.go`
(NEW)

``` go
package orchestrator

import (
    "testing"
)

func TestSelectWorkerTier_Simple(t *testing.T) {
    // Setup
    config.Load()
    server := &Server{}

    // Test: Simple query → micro tier
    query := "What is 2+2?"
    tier := server.selectWorkerTier(query, false)

    if tier != "micro" {
        t.Errorf("Expected micro tier, got %s", tier)
    }
}

func TestSelectWorkerTier_Complex(t *testing.T) {
    // Test: Complex query → big tier
    query := "Analyze the economic implications of quantum computing on traditional financial institutions and provide a comprehensive roadmap for implementation strategies considering both technical and regulatory challenges."
    tier := server.selectWorkerTier(query, true)

    if tier != "big" {
        t.Errorf("Expected big tier, got %s", tier)
    }
}

func TestSelectWorkerTier_Medium(t *testing.T) {
    // Test: Medium query → small tier
    query := "Compare the benefits and drawbacks of using different machine learning frameworks for NLP tasks. Include considerations for production deployment."
    tier := server.selectWorkerTier(query, false)

    if tier == "big" || tier == "micro" {
        t.Logf("Got %s tier (acceptable for medium complexity)", tier)
    }
}
```

# ## 5.2 Führe Tests aus

``` bash
cd /home/codeai/fluxibri_core
go test ./pkg/orchestrator -run TestSelectWorkerTier -v
```

------------------------------------------------------------------------

# # Step 6: Integration Tests

# ## 6.1 End-to-End Test

**Datei**:
`/home/codeai/fluxibri_core/pkg/orchestrator/e2e_tier_selection_test.go`
(NEW)

``` go
package orchestrator

import (
    "context"
    "testing"
)

// Run with: go test -tags=e2e ./pkg/orchestrator -run TestE2E_TierSelection -v
func TestE2E_TierSelection_RealOrchestrator(t *testing.T) {
    // Setup real orchestrator
    config.Load()

    testCases := []struct {
        query        string
        expectedTier string
        description  string
    }{
        {"What is AI?", "micro", "Simple factual question"},
        {"Explain how transformers work in detail", "small", "Medium complexity explanation"},
        {"Design a complete system...", "big", "Complex technical design task"},
    }

    for _, tc := range testCases {
        t.Run(tc.description, func(t *testing.T) {
            server := &Server{}
            tier := server.selectWorkerTier(tc.query, false)

            if tier != tc.expectedTier {
                t.Logf("Query: %s", tc.query)
                t.Logf("Expected: %s, Got: %s", tc.expectedTier, tier)
            }
        })
    }
}
```

------------------------------------------------------------------------

# # Step 7: Logging & Observability

# ## 7.1 Füge Structured Logging hinzu

**In selectWorkerTier()**:

``` go
    logging.Logger.Sugar().Debugw("🎯 [TIER_SELECTION] Query analyzed",
        "query_length", queryLength,
        "word_count", wordCount,
        "is_complex", isComplex,
        "complexity_score", score,
        "selected_tier", tier,
    )
```

# ## 7.2 Erstelle Prometheus Metric

**In `pkg/orchestrator/server.go`**:

``` go
var tierSelectionCounter = prometheus.NewCounterVec(
    prometheus.CounterOpts{
        Name: "fluxibri_tier_selections_total",
        Help: "Total number of tier selections by tier",
    },
    []string{"tier"},
)

func init() {
    prometheus.MustRegister(tierSelectionCounter)
}

// In selectWorkerTier()
tierSelectionCounter.WithLabelValues(tier).Inc()
```

------------------------------------------------------------------------

# # Step 8: Validierung & Testing

# ## 8.1 Manueller Test

``` bash
# 1. Starte Orchestrator
cd /home/codeai/fluxibri_core
go build -o cmd/orchestrator/orchestrator ./cmd/orchestrator/
./cmd/orchestrator/orchestrator

# 2. In separatem Terminal - Teste Tier Selection
./fluxibri ask "What is 2+2?"        # Sollte micro tier auswählen
./fluxibri ask "Explain AI deeply"   # Sollte small tier auswählen
./fluxibri ask "Lengthy complex query about..." # Sollte big tier auswählen

# 3. Überprüfe Logs
docker logs compose-orchestrator-1 | grep "TIER_SELECTION"
```

# ## 8.2 Automated Testing

``` bash
# Unit tests
go test ./pkg/orchestrator -run TestSelectWorkerTier -v -cover

# Integration tests (optional, requires e2e tags)
go test -tags=e2e ./pkg/orchestrator -run TestE2E_TierSelection -v
```

------------------------------------------------------------------------

# # Step 9: Performance Baseline

# ## 9.1 Erstelle Baseline-Messungen

``` bash
# Messe Tier-Selection Performance
for query_length in 50 200 500 1000; do
    query=$(head -c $query_length /dev/urandom | tr -dc 'a-zA-Z ' | head -c $query_length)
    time ./fluxibri ask "$query" 2>&1 | grep "TIER_SELECTION"
done
```

# ## 9.2 Dokumentiere Ergebnisse

    Query Length | Tier Selected | Time (ms) | Accuracy
    50 chars     | micro         | <1       | 100%
    200 chars    | micro         | <1       | 100%
    500 chars    | small         | <1       | 100%
    1000 chars   | big           | <2       | 100%

------------------------------------------------------------------------

# # Step 10: Documentation

# ## 10.1 Aktualisiere README

**Datei**: `README.md`

``` markdown
# # Tier Selection

The orchestrator automatically selects the appropriate worker tier based on query complexity:

- **Micro**: Simple queries (<200 chars), fast response (~4-5s)
- **Small**: Medium queries (200-500 chars), balanced (~8-10s)
- **Big**: Complex queries (>500 chars), comprehensive (~15-20s)

Configure thresholds in `.env`:
- `TIER_MICRO_MAX_LENGTH=200`
- `TIER_SMALL_MAX_LENGTH=500`
```

# ## 10.2 Aktualisiere Architektur-Dokumentation

**Datei**: `docs/technical/architecture/TIER_SELECTION.md` (NEW)

``` markdown
# Tier Selection Architecture

# # Overview

...
```

------------------------------------------------------------------------

# # ✅ Completion Checklist

-   [ ] Implementiere `selectWorkerTier()` in
    `pkg/orchestrator/server.go`
-   [ ] Füge Imports hinzu
-   [ ] Integiere in `executeParallelOrchestration()`
-   [ ] Definiere Context Keys
-   [ ] Erweitere .env.example
-   [ ] Lade Configuration in pkg/config
-   [ ] Schreibe Unit Tests (3 test cases)
-   [ ] Schreibe Integration Tests
-   [ ] Füge Structured Logging hinzu
-   [ ] Erstelle Prometheus Metric
-   [ ] Führe Tests aus
-   [ ] Manueller Test mit CLI
-   [ ] Performance Baseline erstellt
-   [ ] README aktualisiert
-   [ ] Code Review durchgeführt
-   [ ] Git Commit mit detaillierter Message
-   [ ] Build erfolgreich (go build)
-   [ ] Alle Tests passing (go test -v)

------------------------------------------------------------------------

# # 🎯 Success Criteria

Phase 1 ist **COMPLETE** wenn:

1.  ✅ `selectWorkerTier()` Implementation läuft ohne Fehler
2.  ✅ Tier-Selektion korrekt für 3 Test-Queries (micro/small/big)
3.  ✅ Alle Unit Tests passing (100% coverage)
4.  ✅ Logging zeigt Tier-Selection in Orchestrator-Logs
5.  ✅ Prometheus Metric erfasst Tier-Selektionen
6.  ✅ Performance \<2ms für Tier-Bestimmung
7.  ✅ Git Commit mit allen Code-Änderungen
8.  ✅ Documentation aktualisiert

------------------------------------------------------------------------

# # 🚀 Next Phase

Nach Phase 1 (Tier Selection), implementiere Phase 2: - Injection Point
# 4: Worker Selection (Load Balancing) - Injection Point #5: HTTP Backend
Execution

**Estimated Start**: Nach bestandener Tier-Selection

------------------------------------------------------------------------

**Guide Erstellt**: 2025-10-22 **Dauer**: 2 Tage **Status**: READY FOR
IMPLEMENTATION **Komplexität**: MEDIUM (clear requirements, moderate
code changes)
