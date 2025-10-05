---
title: "Warp-Core Phase 5 Usage Examples"
summary: Practical examples for three-stage refinement configuration and usage
updated: 2025-10-03
---

# Warp-Core Phase 5 Usage Examples

This document provides practical code examples for using the three-stage PQ → AVQ → YCbCr refinement system.

## Table of Contents

- [Basic Initialization](#basic-initialization)
- [Energy Mode Configuration](#energy-mode-configuration)
- [Custom Multipliers](#custom-multipliers)
- [Dynamic Energy Switching](#dynamic-energy-switching)
- [Error Handling](#error-handling)
- [Monitoring & Metrics](#monitoring--metrics)
- [Production Integration](#production-integration)

## Basic Initialization

### With Default Balanced Mode

```go
package main

import (
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
)

func main() {
    // Assume hybridRefiner and avqRefiner are already initialized
    
    opts := &query.ThreeStageRefinerOptions{
        HybridRefiner: hybridRefiner,  // Phase 4 PQ+YCbCr
        AVQRefiner:    avqRefiner,     // Phase 5.1 AVQ filtering
        // EnergyMode defaults to "balanced"
    }
    
    refiner, err := query.NewThreeStageRefiner(opts)
    if err != nil {
        panic(fmt.Sprintf("failed to create refiner: %v", err))
    }
    
    fmt.Printf("Refiner initialized in %s mode\n", refiner.GetEnergyMode())
    // Output: Refiner initialized in balanced mode
}
```

### With Explicit Energy Mode

```go
opts := &query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "performance",  // or "eco" or "balanced"
}

refiner, err := query.NewThreeStageRefiner(opts)
if err != nil {
    panic(err)
}

m1, m2 := refiner.GetMultipliers()
fmt.Printf("Performance mode: M1=%0.1f, M2=%0.1f\n", m1, m2)
// Output: Performance mode: M1=5.0, M2=1.5
```

## Energy Mode Configuration

### Performance Mode (Low Latency Priority)

```go
// Best for: AC power, server workloads, low latency requirements
opts := &query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "performance",
}

refiner, err := query.NewThreeStageRefiner(opts)
// M1=5.0: PQ filters to 5× k candidates
// M2=1.5: AVQ filters to 1.5× k candidates
// Result: More GPU decodes (~150), lower CPU filtering overhead
```

### Eco Mode (Energy Efficiency Priority)

```go
// Best for: Battery power, mobile devices, energy-constrained environments
opts := &query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "eco",
}

refiner, err := query.NewThreeStageRefiner(opts)
// M1=2.5: PQ filters to 2.5× k candidates
// M2=3.0: AVQ filters to 3× k candidates
// Result: Fewer GPU decodes (~300), more CPU filtering
```

### Balanced Mode (Default)

```go
// Best for: General purpose, good latency/energy tradeoff
opts := &query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "balanced",  // or omit (defaults to balanced)
}

refiner, err := query.NewThreeStageRefiner(opts)
// M1=3.5: PQ filters to 3.5× k candidates
// M2=2.0: AVQ filters to 2× k candidates
// Result: Moderate GPU decodes (~200), balanced CPU/GPU work
```

## Custom Multipliers

### Override Energy Mode Defaults (Phase 5.7.4)

**Via Configuration (Recommended for Production)**:
```bash
# Set in .env or environment
export WARP_THREESTAGE_M1=4.0
export WARP_THREESTAGE_M2=2.5
export ENERGY_MODE=balanced
```

Config automatically validates ranges (1.0-10.0) and applies defaults on invalid values.
Store initialization reads from centralized `Config` struct via `s.cfg.ThreeStageM1` and `s.cfg.ThreeStageM2`.

**Via Environment Override (Testing/Debugging)**:
```bash
# Runtime override (takes precedence over Config defaults)
WARP_THREESTAGE_M1=4.0 WARP_THREESTAGE_M2=2.5 ./your_app
```

**Programmatic Override (Unit Tests)**:
```go
opts := &query.ThreeStageOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "balanced",
    M1Multiplier:  4.0,  // Override config default 3.5
    M2Multiplier:  2.5,  // Override config default 2.0
}

refiner, err := query.NewThreeStageRefiner(opts)
if err != nil {
    panic(err)
}

m1, m2 := refiner.GetMultipliers()
fmt.Printf("Custom multipliers: M1=%.1f, M2=%.1f\n", m1, m2)
// Output: Custom multipliers: M1=4.0, M2=2.5
```

### Validation Ranges

```go
// M1 must be in range [1.0, 10.0]
// M2 must be in range [1.0, 5.0]

// This will fail
opts := &query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    M1:            0.5,  // TOO LOW
    M2:            6.0,  // TOO HIGH
}

refiner, err := query.NewThreeStageRefiner(opts)
if err != nil {
    fmt.Printf("Validation error: %v\n", err)
    // Output: Validation error: M1 must be in range [1.0, 10.0], got 0.5
}
```

## Dynamic Energy Switching

### Runtime Energy Mode Changes

```go
// Start in performance mode
refiner, _ := query.NewThreeStageRefiner(&query.ThreeStageRefinerOptions{
    HybridRefiner: hybridRefiner,
    AVQRefiner:    avqRefiner,
    EnergyMode:    "performance",
})

// Later, switch to eco mode (e.g., on battery power)
if onBatteryPower() {
    refiner.SetEnergyMode("eco")
    fmt.Println("Switched to eco mode")
}

// Check current mode
currentMode := refiner.GetEnergyMode()
fmt.Printf("Current mode: %s\n", currentMode)
```

### Adaptive Energy Policy

```go
type EnergyManager struct {
    refiner *query.ThreeStageRefiner
}

func (em *EnergyManager) AdaptToSystemState() {
    battery := em.getBatteryLevel()
    cpuLoad := em.getCPULoad()
    
    var targetMode string
    switch {
    case battery < 20:
        targetMode = "eco"
    case battery > 80 && cpuLoad < 0.5:
        targetMode = "performance"
    default:
        targetMode = "balanced"
    }
    
    if em.refiner.GetEnergyMode() != targetMode {
        em.refiner.SetEnergyMode(targetMode)
        fmt.Printf("Energy mode adapted to: %s\n", targetMode)
    }
}
```

## Error Handling

### Comprehensive Validation

```go
func createRefiner(
    hybrid *query.HybridRefiner,
    avq *query.AVQRefiner,
    mode string,
) (*query.ThreeStageRefiner, error) {
    // Validate inputs
    if hybrid == nil {
        return nil, fmt.Errorf("HybridRefiner cannot be nil")
    }
    if avq == nil {
        return nil, fmt.Errorf("AVQRefiner cannot be nil")
    }
    
    // Create with error handling
    opts := &query.ThreeStageRefinerOptions{
        HybridRefiner: hybrid,
        AVQRefiner:    avq,
        EnergyMode:    mode,
    }
    
    refiner, err := query.NewThreeStageRefiner(opts)
    if err != nil {
        return nil, fmt.Errorf("refiner creation failed: %w", err)
    }
    
    return refiner, nil
}
```

### Query Error Handling

```go
func safeRefine(
    refiner *query.ThreeStageRefiner,
    query []float32,
    candidateIDs []int,
    k int,
) ([]int, error) {
    // Validate inputs
    if len(query) == 0 {
        return nil, fmt.Errorf("query vector is empty")
    }
    if len(candidateIDs) == 0 {
        return nil, fmt.Errorf("no candidates provided")
    }
    if k <= 0 {
        return nil, fmt.Errorf("k must be positive, got %d", k)
    }
    
    // Perform refinement
    results, err := refiner.RefineThreeStage(query, candidateIDs, k)
    if err != nil {
        return nil, fmt.Errorf("refinement failed: %w", err)
    }
    
    // Validate output
    if len(results) > k {
        return nil, fmt.Errorf("invalid result: got %d results, expected ≤%d", len(results), k)
    }
    
    return results, nil
}
```

## Monitoring & Metrics

### Prometheus Metrics Access

```go
import (
    "github.com/mfahsold/fluxibri_core/pkg/metrics"
    "github.com/prometheus/client_golang/prometheus"
)

func monitorRefinement(refiner *query.ThreeStageRefiner) {
    // Metrics are automatically recorded during RefineThreeStage() calls
    
    // Access metric collectors
    _ = metrics.WarpThreeStageRefineTotalDuration
    _ = metrics.WarpThreeStageRefineGPUDecodesSaved
    _ = metrics.WarpThreeStageRefineStrategySelected
    
    // Example: Expose metrics endpoint
    http.Handle("/metrics", promhttp.Handler())
    http.ListenAndServe(":9090", nil)
}
```

### Custom Metric Collection

```go
import "time"

type RefinementStats struct {
    TotalQueries    int
    AvgLatency      time.Duration
    GPUDecodesSaved int64
}

func (rs *RefinementStats) TrackRefinement(
    refiner *query.ThreeStageRefiner,
    query []float32,
    candidates []int,
    k int,
) ([]int, error) {
    start := time.Now()
    
    results, err := refiner.RefineThreeStage(query, candidates, k)
    if err != nil {
        return nil, err
    }
    
    // Update local stats (metrics already recorded to Prometheus)
    rs.TotalQueries++
    rs.AvgLatency = (rs.AvgLatency*time.Duration(rs.TotalQueries-1) + 
                     time.Since(start)) / time.Duration(rs.TotalQueries)
    
    return results, nil
}
```

## Production Integration

### Store Integration Pattern (Future)

```go
// When Phase 5 is integrated into store.go

type Store struct {
    // ... existing fields ...
    hybridRefiner     *query.HybridRefiner
    threeStageRefiner *query.ThreeStageRefiner
    config            *Config
}

func (s *Store) initRefiners() error {
    // Initialize hybrid refiner (Phase 4)
    s.hybridRefiner = query.NewHybridRefiner(/* ... */)
    
    // Initialize three-stage refiner (Phase 5)
    if s.pq != nil && s.avq != nil {
        opts := &query.ThreeStageRefinerOptions{
            HybridRefiner: s.hybridRefiner,
            AVQRefiner:    s.avqRefiner,
            EnergyMode:    s.config.EnergyMode,
        }
        
        var err error
        s.threeStageRefiner, err = query.NewThreeStageRefiner(opts)
        if err != nil {
            return fmt.Errorf("three-stage refiner init: %w", err)
        }
    }
    
    return nil
}

func (s *Store) Query(query []float32, k int) ([]int, error) {
    // Get IVF candidates
    candidateIDs, err := s.ivf.Search(query, k)
    if err != nil {
        return nil, err
    }
    
    // Select strategy
    strategy := s.SelectStrategy(len(candidateIDs), k)
    
    // Route to appropriate refiner
    switch strategy {
    case StrategyThreeStage:
        return s.threeStageRefiner.RefineThreeStage(query, candidateIDs, k)
    case StrategyHybrid:
        return s.hybridRefiner.RefineHybridPQ(query, candidateIDs, k)
    case StrategyYCbCr:
        return s.refineYCbCr(query, candidateIDs, k)
    default:
        return nil, fmt.Errorf("unknown strategy: %v", strategy)
    }
}
```

### Feature Flag Pattern

```go
import "os"

func shouldUseThreeStage() bool {
    // Check feature flag
    enabled := os.Getenv("WARP_THREESTAGE_ENABLED")
    return enabled == "true" || enabled == "1"
}

func (s *Store) selectRefiner(candidateCount, k int) RefinerFunc {
    // Feature flag for gradual rollout
    if !shouldUseThreeStage() {
        return s.hybridRefiner.RefineHybridPQ
    }
    
    // Use three-stage if available and candidate count is large
    if s.threeStageRefiner != nil && candidateCount >= 200 {
        return s.threeStageRefiner.RefineThreeStage
    }
    
    // Fall back to hybrid
    return s.hybridRefiner.RefineHybridPQ
}
```

### A/B Testing Pattern

```go
import "math/rand"

type ABTest struct {
    hybridRefiner     *query.HybridRefiner
    threeStageRefiner *query.ThreeStageRefiner
    threeStagePct     float64  // Percentage of traffic to three-stage
}

func (ab *ABTest) Refine(query []float32, candidates []int, k int) ([]int, error) {
    // Route based on A/B split
    if rand.Float64() < ab.threeStagePct {
        // Variant B: Three-stage
        return ab.threeStageRefiner.RefineThreeStage(query, candidates, k)
    }
    
    // Variant A: Hybrid (control)
    return ab.hybridRefiner.RefineHybridPQ(query, candidates, k)
}

// Gradually increase three-stage traffic
func (ab *ABTest) RampUp() {
    ab.threeStagePct = min(ab.threeStagePct + 0.1, 1.0)
    fmt.Printf("Three-stage traffic: %.0f%%\n", ab.threeStagePct*100)
}
```

## Configuration via Environment

### Environment Variable Loading

```go
import (
    "strconv"

    "github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

func loadConfigFromEnv() *query.ThreeStageRefinerOptions {
    opts := &query.ThreeStageRefinerOptions{
        HybridRefiner: hybridRefiner,
        AVQRefiner:    avqRefiner,
    }
    
    // Energy mode (canonical string from shared profile helper)
    opts.EnergyMode = energy.Current().String()
    
    // Custom multipliers
    if m1Str := os.Getenv("WARP_THREESTAGE_M1"); m1Str != "" {
        if m1, err := strconv.ParseFloat(m1Str, 64); err == nil {
            opts.M1 = m1
        }
    }
    
    if m2Str := os.Getenv("WARP_THREESTAGE_M2"); m2Str != "" {
        if m2, err := strconv.ParseFloat(m2Str, 64); err == nil {
            opts.M2 = m2
        }
    }
    
    return opts
}

// Usage
func main() {
    opts := loadConfigFromEnv()
    refiner, err := query.NewThreeStageRefiner(opts)
    if err != nil {
        panic(err)
    }
    
    fmt.Printf("Loaded config: mode=%s, M1=%0.1f, M2=%0.1f\n",
        refiner.GetEnergyMode(), refiner.GetMultipliers())
}
```

### Docker Compose Configuration

```yaml
services:
  fluxibri:
    environment:
      # Three-stage refinement configuration
      WARP_REFINER_MODE: threestage
      ENERGY_MODE: balanced
      WARP_THREESTAGE_M1: "3.5"
      WARP_THREESTAGE_M2: "2.0"
      WARP_MIN_CANDIDATES: "200"
      
      # Feature flag
      WARP_THREESTAGE_ENABLED: "true"
```

## Related Documentation

- **Implementation Summary**: [Phase_5_Implementation_Summary.md](./Phase_5_Implementation_Summary.md)
- **Environment Variables**: [Environment_Variables.md](../technical/reference/Environment_Variables.md)
- **Phase 4 Examples**: [Phase_4_Complete_Summary.md](./Phase_4_Complete_Summary.md)

## Additional Examples

For more examples, see:
- Test suite: `pkg/warpstore/query/threestage_test.go`
- AVQ tests: `pkg/warpstore/query/avq_refiner_test.go`
- Hybrid refiner: `pkg/warpstore/query/hybrid_test.go`
