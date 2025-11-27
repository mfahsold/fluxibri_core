# Multi-Backend Inference: Production Test Plan

# # Executive Summary

This document defines the comprehensive testing strategy for the
Multi-Backend Inference system before production deployment. Tests
validate backend selection logic, fallback resilience, energy-aware
routing, and integration with existing orchestrator/worker architecture.

**Test Environment**: Local development (Snapdragon X Elite, 12 cores,
32GB RAM) **Test Duration**: \~4-6 hours for full suite
**Prerequisites**:
`./scripts/quickstart.sh --force-build --prebuild-all` completed
**Rollback Plan**: Revert to commit before multi-backend implementation
if critical failures occur

------------------------------------------------------------------------

# # Phase 1: Unit Testing (Backend Selector Logic)

# ## Test 1.1: Backend Registry Loading

**Objective**: Validate YAML parsing and schema validation

**Steps**:

``` bash
# 1. Copy example config to active location
cp deploy/config/backends.yaml.example deploy/config/backends.yaml

# 2. Create unit test file
cat > pkg/orchestrator/backend_selector_test.go << 'EOF'
package orchestrator

import (
    "context"
    "os"
    "path/filepath"
    "testing"
)

func TestBackendRegistryLoading(t *testing.T) {
    // Create temp config
    tempDir := t.TempDir()
    configPath := filepath.Join(tempDir, "backends.yaml")

    // Copy example config
    exampleConfig := "../../deploy/config/backends.yaml.example"
    data, err := os.ReadFile(exampleConfig)
    if err != nil {
        t.Fatalf("Failed to read example config: %v", err)
    }

    if err := os.WriteFile(configPath, data, 0644); err != nil {
        t.Fatalf("Failed to write temp config: %v", err)
    }

    // Load registry
    selector, err := NewBackendSelector(configPath)
    if err != nil {
        t.Fatalf("Failed to load backend registry: %v", err)
    }

    // Validate backends loaded
    if len(selector.registry.Backends) < 6 {
        t.Errorf("Expected at least 6 backends, got %d", len(selector.registry.Backends))
    }

    // Validate specific backends exist
    expectedBackends := []string{
        "llama_cpp_small",
        "llama_cpp_gpu",
        "vllm_gpu",
        "sglang_gpu",
        "powerinfer_local",
        "bitnet_cpu",
    }

    for _, name := range expectedBackends {
        backend := selector.findBackendByName(name)
        if backend == nil {
            t.Errorf("Backend %s not found in registry", name)
        }
    }

    // Validate selection rules loaded
    if len(selector.registry.SelectionRules.ComplexityRouting.Simple) == 0 {
        t.Error("Complexity routing rules not loaded")
    }

    // Validate fallback chains loaded
    if len(selector.registry.FallbackChains) == 0 {
        t.Error("Fallback chains not loaded")
    }
}
EOF

# 3. Run test
go test -v ./pkg/orchestrator -run TestBackendRegistryLoading
```

**Expected Results**: - ✅ YAML parsing succeeds without errors - ✅ All
6+ backends loaded into registry - ✅ Selection rules parsed correctly -
✅ Fallback chains initialized - ✅ Test passes with `PASS` status

**Validation Criteria**: - No parsing errors in test output - Backend
count matches schema (minimum 6) - All backend names from example config
present

**Rollback Trigger**: YAML parsing fails or schema validation errors

------------------------------------------------------------------------

# ## Test 1.2: Complexity-Based Backend Selection

**Objective**: Validate routing logic for simple/medium/complex queries

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestComplexityBasedSelection(t *testing.T) {
    selector := createTestSelector(t)
    ctx := context.Background()

    tests := []struct {
        name           string
        queryInfo      QueryInfo
        expectedBackend string
        reason         string
    }{
        {
            name: "Simple query routes to CPU backend",
            queryInfo: QueryInfo{
                Text:       "What is Redis?",
                TextTokens: 50,
                Complexity: ComplexitySimple,
            },
            expectedBackend: "llama_cpp_small",
            reason: "Simple queries (<0.3 complexity) should use low-power CPU backends",
        },
        {
            name: "Medium query routes to GPU backend",
            queryInfo: QueryInfo{
                Text:       "Explain the architecture of Redis Cluster with replication",
                TextTokens: 300,
                Complexity: ComplexityMedium,
            },
            expectedBackend: "vllm_gpu",
            reason: "Medium queries (0.3-0.7) should use GPU backends for better performance",
        },
        {
            name: "Complex query routes to advanced GPU backend",
            queryInfo: QueryInfo{
                Text:       "Design a distributed system using Redis with Raft consensus and multi-DC replication",
                TextTokens: 1500,
                Complexity: ComplexityComplex,
            },
            expectedBackend: "sglang_gpu",
            reason: "Complex queries (>0.7) should use advanced backends with RadixAttention",
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            options := SelectionOptions{
                HardwareAvailable: []string{"cpu", "gpu", "cuda_8.6"},
            }

            backend, err := selector.SelectBackend(ctx, tt.queryInfo, options)
            if err != nil {
                t.Fatalf("Selection failed: %v", err)
            }

            if backend.Name != tt.expectedBackend {
                t.Errorf("Expected backend %s, got %s. Reason: %s",
                    tt.expectedBackend, backend.Name, tt.reason)
            }

            t.Logf("✅ %s → %s (complexity: %v, tokens: %d)",
                tt.queryInfo.Text[:30], backend.Name, tt.queryInfo.Complexity, tt.queryInfo.TextTokens)
        })
    }
}

func createTestSelector(t *testing.T) *BackendSelector {
    configPath := "../../deploy/config/backends.yaml.example"
    selector, err := NewBackendSelector(configPath)
    if err != nil {
        t.Fatalf("Failed to create selector: %v", err)
    }
    return selector
}
EOF

go test -v ./pkg/orchestrator -run TestComplexityBasedSelection
```

**Expected Results**: - ✅ Simple query (50 tokens) → `llama_cpp_small`
(CPU, low power) - ✅ Medium query (300 tokens) → `vllm_gpu` (GPU,
balanced) - ✅ Complex query (1500 tokens) → `sglang_gpu` (GPU,
RadixAttention) - ✅ Test output shows complexity routing decisions

**Validation Criteria**: - Backend selection matches complexity level -
Logs explain selection reasoning - No panics or nil pointer errors

**Rollback Trigger**: Wrong backend selected for complexity level (e.g.,
complex query → CPU backend)

------------------------------------------------------------------------

# ## Test 1.3: Energy-Aware Backend Selection

**Objective**: Validate energy budget enforcement and low-power routing

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestEnergyAwareSelection(t *testing.T) {
    selector := createTestSelector(t)
    ctx := context.Background()

    tests := []struct {
        name           string
        energyBudget   float64  // mW·s
        expectedBackend string
        maxEnergyPerToken float64
    }{
        {
            name:           "Ultra-low energy budget enforces bitnet",
            energyBudget:   5000,  // 5000 mW·s for ~50 tokens
            expectedBackend: "bitnet_cpu",
            maxEnergyPerToken: 100,  // bitnet: 80 mW/token
        },
        {
            name:           "Low energy budget allows llama.cpp",
            energyBudget:   10000,  // 10,000 mW·s
            expectedBackend: "llama_cpp_small",
            maxEnergyPerToken: 200,  // llama.cpp: 150 mW/token
        },
        {
            name:           "High energy budget allows GPU backends",
            energyBudget:   50000,  // 50,000 mW·s
            expectedBackend: "vllm_gpu",
            maxEnergyPerToken: 1000,  // vllm: 800 mW/token
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            queryInfo := QueryInfo{
                Text:       "Test query",
                TextTokens: 100,
                Complexity: ComplexitySimple,
            }

            options := SelectionOptions{
                HardwareAvailable: []string{"cpu", "gpu", "cuda_8.6", "avx2"},
                EnergyBudget:      tt.energyBudget,
                EdgeDevice:        true,
            }

            backend, err := selector.SelectBackend(ctx, queryInfo, options)
            if err != nil {
                t.Fatalf("Selection failed: %v", err)
            }

            // Validate energy constraint respected
            estimatedEnergy := float64(queryInfo.TextTokens) * backend.Metrics.EnergyPerTokenMW
            if estimatedEnergy > tt.energyBudget {
                t.Errorf("Backend %s exceeds energy budget: %.0f mW·s > %.0f mW·s",
                    backend.Name, estimatedEnergy, tt.energyBudget)
            }

            if backend.Metrics.EnergyPerTokenMW > tt.maxEnergyPerToken {
                t.Errorf("Backend %s energy per token too high: %.0f mW > %.0f mW",
                    backend.Name, backend.Metrics.EnergyPerTokenMW, tt.maxEnergyPerToken)
            }

            t.Logf("✅ Budget %.0f mW·s → %s (%.0f mW/token, total %.0f mW·s)",
                tt.energyBudget, backend.Name, backend.Metrics.EnergyPerTokenMW, estimatedEnergy)
        })
    }
}
EOF

go test -v ./pkg/orchestrator -run TestEnergyAwareSelection
```

**Expected Results**: - ✅ Budget 5000 mW·s → `bitnet_cpu` (80 mW/token
× 100 = 8000 mW·s, graceful degradation) - ✅ Budget 10000 mW·s →
`llama_cpp_small` (150 mW/token × 100 = 15000 mW·s fits) - ✅ Budget
50000 mW·s → `vllm_gpu` (800 mW/token × 100 = 80000 mW·s, high budget
allows GPU) - ✅ Estimated energy never exceeds budget by \>2×

**Validation Criteria**: - Energy calculations correct (tokens ×
mW/token) - Low budgets select low-power backends - Test logs show
energy reasoning

**Rollback Trigger**: High-power backend selected despite low energy
budget

------------------------------------------------------------------------

# ## Test 1.4: Voice Mode Latency Enforcement

**Objective**: Validate latency SLA filtering for real-time voice

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestVoiceModeLatency(t *testing.T) {
    selector := createTestSelector(t)
    ctx := context.Background()

    queryInfo := QueryInfo{
        Text:       "Set a timer for 5 minutes",
        TextTokens: 30,
        Complexity: ComplexitySimple,
        VoiceMode:  true,
    }

    options := SelectionOptions{
        HardwareAvailable: []string{"cpu", "gpu"},
        MaxLatencyMS:      80.0,  // Voice SLA
    }

    backend, err := selector.SelectBackend(ctx, queryInfo, options)
    if err != nil {
        t.Fatalf("Selection failed: %v", err)
    }

    // Validate latency constraint
    if backend.Metrics.AvgLatencyMS > options.MaxLatencyMS {
        t.Errorf("Backend %s exceeds latency SLA: %.0f ms > %.0f ms",
            backend.Name, backend.Metrics.AvgLatencyMS, options.MaxLatencyMS)
    }

    // Voice mode should prefer low-latency CPU backends
    expectedBackends := []string{"llama_cpp_small", "llama_cpp_gpu"}
    found := false
    for _, name := range expectedBackends {
        if backend.Name == name {
            found = true
            break
        }
    }

    if !found {
        t.Errorf("Voice mode selected %s, expected one of %v",
            backend.Name, expectedBackends)
    }

    t.Logf("✅ Voice mode (SLA %.0f ms) → %s (latency %.0f ms)",
        options.MaxLatencyMS, backend.Name, backend.Metrics.AvgLatencyMS)
}
EOF

go test -v ./pkg/orchestrator -run TestVoiceModeLatency
```

**Expected Results**: - ✅ Voice query → `llama_cpp_small` or
`llama_cpp_gpu` (both \<120ms) - ✅ Backend latency ≤ 80ms SLA (or
graceful degradation to fastest available) - ✅ No high-latency backends
(tokasaurus, sglang) selected

**Validation Criteria**: - Selected backend has lowest latency - Latency
≤ SLA threshold - Voice mode flag respected

**Rollback Trigger**: High-latency backend selected for voice mode

------------------------------------------------------------------------

# ## Test 1.5: Structured Output Feature Matching

**Objective**: Validate feature-based routing for JSON schema tasks

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestStructuredOutputRouting(t *testing.T) {
    selector := createTestSelector(t)
    ctx := context.Background()

    queryInfo := QueryInfo{
        Text:             "Generate a valid JSON user profile",
        TextTokens:       200,
        Complexity:       ComplexityMedium,
        StructuredOutput: true,
    }

    options := SelectionOptions{
        HardwareAvailable: []string{"cpu", "gpu", "cuda_8.6"},
    }

    backend, err := selector.SelectBackend(ctx, queryInfo, options)
    if err != nil {
        t.Fatalf("Selection failed: %v", err)
    }

    // Validate backend supports structured output
    hasFeature := false
    for _, feature := range backend.Features {
        if feature == "structured_output" {
            hasFeature = true
            break
        }
    }

    if !hasFeature {
        t.Errorf("Backend %s does not support structured_output feature", backend.Name)
    }

    // Should prefer SGLang for structured output
    if backend.Name != "sglang_gpu" {
        t.Logf("⚠️  Expected sglang_gpu for structured output, got %s (may be graceful degradation)", backend.Name)
    }

    t.Logf("✅ Structured output → %s (features: %v)",
        backend.Name, backend.Features)
}
EOF

go test -v ./pkg/orchestrator -run TestStructuredOutputRouting
```

**Expected Results**: - ✅ Structured output query → `sglang_gpu` (has
`structured_output` feature) - ✅ Selected backend lists
`structured_output` in features array - ✅ If SGLang unavailable,
graceful degradation to backend with feature

**Validation Criteria**: - Backend has `structured_output` capability -
Feature matching logic works correctly - Logs explain feature-based
selection

**Rollback Trigger**: Backend without structured_output feature selected

------------------------------------------------------------------------

# ## Test 1.6: Air-Gap Constraint Filtering

**Objective**: Validate offline-only backend selection for air-gapped
deployments

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestAirGapConstraints(t *testing.T) {
    selector := createTestSelector(t)
    ctx := context.Background()

    queryInfo := QueryInfo{
        Text:       "Explain quantum computing",
        TextTokens: 500,
        Complexity: ComplexityMedium,
    }

    options := SelectionOptions{
        HardwareAvailable: []string{"cpu", "gpu"},
        AirGapRequired:    true,
    }

    backend, err := selector.SelectBackend(ctx, queryInfo, options)
    if err != nil {
        t.Fatalf("Selection failed: %v", err)
    }

    // Validate backend supports air-gap
    if !backend.Constraints.AirGap {
        t.Errorf("Backend %s does not support air-gap deployment (air_gap: %v)",
            backend.Name, backend.Constraints.AirGap)
    }

    // Air-gap backends should be llama.cpp, powerinfer, or bitnet
    allowedBackends := []string{"llama_cpp_small", "llama_cpp_gpu", "powerinfer_local", "bitnet_cpu"}
    found := false
    for _, name := range allowedBackends {
        if backend.Name == name {
            found = true
            break
        }
    }

    if !found {
        t.Errorf("Air-gap selected %s, expected one of %v",
            backend.Name, allowedBackends)
    }

    t.Logf("✅ Air-gap mode → %s (offline: %v, air_gap: %v)",
        backend.Name, backend.Constraints.Offline, backend.Constraints.AirGap)
}
EOF

go test -v ./pkg/orchestrator -run TestAirGapConstraints
```

**Expected Results**: - ✅ Air-gap query → offline-capable backend
(llama.cpp, powerinfer, bitnet) - ✅ Backend has `air_gap: true` in
constraints - ✅ No network-dependent backends (vLLM, SGLang with HF
Hub) selected

**Validation Criteria**: - Selected backend supports air-gap
deployment - `Constraints.AirGap == true` - No backends requiring
internet access

**Rollback Trigger**: Network-dependent backend selected in air-gap mode

------------------------------------------------------------------------

# ## Test 1.7: Fallback Chain Resolution

**Objective**: Validate fallback chain lookup and ordering

**Steps**:

``` bash
cat >> pkg/orchestrator/backend_selector_test.go << 'EOF'

func TestFallbackChains(t *testing.T) {
    selector := createTestSelector(t)

    tests := []struct {
        primaryBackend  string
        expectedFallbacks []string
    }{
        {
            primaryBackend: "llama_cpp_small",
            expectedFallbacks: []string{"llama_cpp_gpu", "vllm_gpu"},
        },
        {
            primaryBackend: "vllm_gpu",
            expectedFallbacks: []string{"sglang_gpu", "tokasaurus_gpu"},
        },
        {
            primaryBackend: "sglang_gpu",
            expectedFallbacks: []string{"vllm_gpu", "llama_cpp_gpu"},
        },
    }

    for _, tt := range tests {
        t.Run("Fallback from "+tt.primaryBackend, func(t *testing.T) {
            chain := selector.GetFallbackChain(tt.primaryBackend)

            if len(chain) == 0 {
                t.Errorf("No fallback chain defined for %s", tt.primaryBackend)
                return
            }

            // Validate expected fallbacks present
            for i, expectedBackend := range tt.expectedFallbacks {
                if i >= len(chain) {
                    t.Errorf("Fallback chain too short: expected %s at position %d",
                        expectedBackend, i)
                    continue
                }

                if chain[i] != expectedBackend {
                    t.Errorf("Fallback[%d]: expected %s, got %s",
                        i, expectedBackend, chain[i])
                }
            }

            t.Logf("✅ %s fallback chain: %v", tt.primaryBackend, chain)
        })
    }
}
EOF

go test -v ./pkg/orchestrator -run TestFallbackChains
```

**Expected Results**: - ✅ `llama_cpp_small` →
`[llama_cpp_gpu, vllm_gpu]` - ✅ `vllm_gpu` →
`[sglang_gpu, tokasaurus_gpu]` - ✅ `sglang_gpu` →
`[vllm_gpu, llama_cpp_gpu]` - ✅ All chains have ≥1 fallback backend

**Validation Criteria**: - Fallback chains match YAML configuration -
Chain ordering preserved - No circular references

**Rollback Trigger**: Missing or incorrect fallback chains

------------------------------------------------------------------------

# # Phase 2: Integration Testing (Orchestrator Integration)

# ## Test 2.1: Backend Selector Initialization in Orchestrator

**Objective**: Validate orchestrator can load backend registry at
startup

**Steps**:

``` bash
# 1. Check if orchestrator has backend selector integration point
grep -n "BackendSelector" pkg/orchestrator/*.go

# 2. If not integrated yet, add initialization code
cat >> pkg/orchestrator/orchestrator.go << 'EOF'

// NOTE: Add to Orchestrator struct
type Orchestrator struct {
    // ... existing fields ...
    backendSelector *BackendSelector
}

// NOTE: Add to NewOrchestrator or Init function
func (o *Orchestrator) initBackendSelector() error {
    configPath := viper.GetString("BACKEND_CONFIG_PATH")
    if configPath == "" {
        configPath = "deploy/config/backends.yaml"
    }

    selector, err := NewBackendSelector(configPath)
    if err != nil {
        log.Warn("Backend selector initialization failed, using default llama.cpp backend",
            "error", err)
        return nil  // Graceful degradation
    }

    o.backendSelector = selector
    log.Info("Backend selector initialized", "backends_count", len(selector.registry.Backends))
    return nil
}
EOF

# 3. Test orchestrator startup
./fluxibri up --non-interactive --quick &
sleep 10
./fluxibri logs orchestrator | grep -i "backend selector"
./fluxibri down
```

**Expected Results**: - ✅ Orchestrator logs:
`Backend selector initialized` with backend count - ✅ No errors during
YAML loading - ✅ Graceful degradation if config missing (falls back to
llama.cpp)

**Validation Criteria**: - Backend selector initialization logged -
Orchestrator starts successfully - No panics or fatal errors

**Rollback Trigger**: Orchestrator fails to start due to backend
selector errors

------------------------------------------------------------------------

# ## Test 2.2: End-to-End Query with Backend Selection

**Objective**: Validate full query flow with backend selection

**Steps**:

``` bash
# 1. Start stack
./fluxibri up --non-interactive --quick

# 2. Test simple query (should use llama_cpp_small)
./fluxibri ask "What is 2+2?" --timeout 60 > /tmp/simple_query.txt 2>&1

# 3. Test medium query (should use vllm_gpu if available, else llama_cpp_gpu)
./fluxibri ask "Explain how Redis Cluster handles failover and replication" --timeout 120 > /tmp/medium_query.txt 2>&1

# 4. Test complex query (should use sglang_gpu if available)
./fluxibri ask "Design a distributed system architecture using Redis, PostgreSQL, and Kafka with high availability across 3 datacenters" --timeout 180 > /tmp/complex_query.txt 2>&1

# 5. Check orchestrator logs for backend selection decisions
./fluxibri logs orchestrator | grep -i "backend\|selected\|complexity" > /tmp/backend_decisions.log

# 6. Analyze results
echo "=== Simple Query Backend ==="
cat /tmp/simple_query.txt

echo "=== Medium Query Backend ==="
cat /tmp/medium_query.txt

echo "=== Complex Query Backend ==="
cat /tmp/complex_query.txt

echo "=== Backend Selection Logs ==="
cat /tmp/backend_decisions.log
```

**Expected Results**: - ✅ Simple query: Response within 30s, logs show
`backend=llama_cpp_small` - ✅ Medium query: Response within 60s, logs
show `backend=vllm_gpu` or `llama_cpp_gpu` - ✅ Complex query: Response
within 120s, logs show `backend=sglang_gpu` or fallback - ✅ All queries
return valid answers (not errors) - ✅ Logs show complexity estimation
and backend selection reasoning

**Validation Criteria**: - All queries succeed with answers - Backend
selection logged for each query - Latency within expected ranges - No
worker cascade failures

**Rollback Trigger**: Queries fail or timeout due to backend selection
errors

------------------------------------------------------------------------

# ## Test 2.3: Fallback Chain Execution

**Objective**: Simulate primary backend failure and validate fallback

**Steps**:

``` bash
# 1. Modify backends.yaml to mark primary backend as unavailable
cat > deploy/config/backends.yaml << 'EOF'
backends:
  - name: llama_cpp_small
    type: llama.cpp
# ... config ...

# Simulate vllm_gpu failure by setting impossible hardware requirements
  - name: vllm_gpu
    type: vllm
    hardware:
      gpu: required
      vram_gb: 999999  # Impossible requirement
# ... rest of config ...

  - name: sglang_gpu
    type: sglang
# ... config ...

fallback_chains:
  vllm_gpu:
    - sglang_gpu
    - llama_cpp_gpu
EOF

# 2. Restart orchestrator
./fluxibri down
./fluxibri up --non-interactive --quick

# 3. Test medium query (should fallback from vllm_gpu to sglang_gpu)
./fluxibri ask "Explain Docker networking" --timeout 120 > /tmp/fallback_test.txt 2>&1

# 4. Check fallback logs
./fluxibri logs orchestrator | grep -i "fallback\|cascade\|backend.*failed" > /tmp/fallback_logs.txt

# 5. Verify fallback occurred
cat /tmp/fallback_logs.txt
```

**Expected Results**: - ✅ Query succeeds despite vllm_gpu being
unavailable - ✅ Logs show:
`Primary backend vllm_gpu failed, trying fallback: sglang_gpu` - ✅
Answer delivered via fallback backend - ✅ No timeout or permanent
failure

**Validation Criteria**: - Fallback chain executed correctly - Answer
quality maintained - Fallback logged with reasoning - Latency acceptable
(\<2× normal)

**Rollback Trigger**: Fallback chain fails to execute, query fails
permanently

------------------------------------------------------------------------

# # Phase 3: Performance & Load Testing

# ## Test 3.1: Concurrent Query Handling

**Objective**: Validate backend selection under concurrent load

**Steps**:

``` bash
# 1. Create concurrent query script
cat > scripts/tests/concurrent_queries.sh << 'EOF'
# !/bin/bash
set -e

echo "Starting concurrent query test..."

# Launch 10 concurrent queries with varying complexity
for i in {1..10}; do
    if [ $((i % 3)) -eq 0 ]; then
# Complex query
        ./fluxibri ask "Design a microservices architecture for e-commerce platform $i" --timeout 180 > /tmp/concurrent_$i.txt 2>&1 &
    elif [ $((i % 3)) -eq 1 ]; then
# Medium query
        ./fluxibri ask "Explain Redis persistence mechanisms for application $i" --timeout 120 > /tmp/concurrent_$i.txt 2>&1 &
    else
# Simple query
        ./fluxibri ask "What is HTTP status code $((200 + i))?" --timeout 60 > /tmp/concurrent_$i.txt 2>&1 &
    fi
done

# Wait for all to complete
wait

echo "All queries completed. Checking results..."
success_count=0
for i in {1..10}; do
    if grep -q "Answer:" /tmp/concurrent_$i.txt 2>/dev/null; then
        success_count=$((success_count + 1))
    fi
done

echo "Success rate: $success_count/10"
EOF

chmod +x scripts/tests/concurrent_queries.sh

# 2. Run concurrent test
./scripts/tests/concurrent_queries.sh

# 3. Analyze backend distribution
./fluxibri logs orchestrator | grep "Selected backend" | awk '{print $NF}' | sort | uniq -c
```

**Expected Results**: - ✅ Success rate: 8-10/10 queries (80-100%) - ✅
Backend distribution: mix of llama_cpp_small (simple), vllm_gpu
(medium), sglang_gpu (complex) - ✅ No orchestrator crashes or panics -
✅ Total test duration \<5 minutes

**Validation Criteria**: - ≥80% queries succeed - Different backends
used based on complexity - No resource exhaustion errors - Orchestrator
remains responsive

**Rollback Trigger**: Success rate \<50% or orchestrator crashes

------------------------------------------------------------------------

# ## Test 3.2: Energy Budget Simulation

**Objective**: Validate energy-constrained backend selection (edge
device scenario)

**Steps**:

``` bash
# 1. Create energy test script
cat > scripts/tests/energy_budget_test.sh << 'EOF'
# !/bin/bash
set -e

echo "Simulating solar kiosk with limited energy budget..."

# Add energy budget config
export BACKEND_ENERGY_BUDGET=10000  # 10,000 mW·s
export BACKEND_EDGE_DEVICE=1

# Test queries with energy constraints
queries=(
    "What is the weather?"
    "Translate 'hello' to Spanish"
    "Calculate 15% tip on $47.50"
)

for query in "${queries[@]}"; do
    echo "Testing: $query"
    ./fluxibri ask "$query" --timeout 60 | tee -a /tmp/energy_test.log
    sleep 2
done

# Check which backends were selected
./fluxibri logs orchestrator | grep -i "energy\|backend.*selected" > /tmp/energy_decisions.log
cat /tmp/energy_decisions.log
EOF

chmod +x scripts/tests/energy_budget_test.sh

# 2. Run energy test
./scripts/tests/energy_budget_test.sh

# 3. Verify low-power backends used
grep -o "backend=[a-z_]*" /tmp/energy_decisions.log | sort | uniq -c
```

**Expected Results**: - ✅ All queries use low-power backends:
`bitnet_cpu` or `llama_cpp_small` - ✅ No high-power backends (vllm_gpu,
sglang_gpu) selected - ✅ Logs show energy budget calculations - ✅ All
queries succeed with acceptable latency (\<10s)

**Validation Criteria**: - Only low-power backends used (≤200
mW/token) - Energy budget respected - Answer quality acceptable -
Latency \<10s per query

**Rollback Trigger**: High-power backend selected despite energy
constraints

------------------------------------------------------------------------

# # Phase 4: Negative Testing & Edge Cases

# ## Test 4.1: Missing Backend Configuration

**Objective**: Validate graceful degradation when backends.yaml missing

**Steps**:

``` bash
# 1. Backup current config
cp deploy/config/backends.yaml deploy/config/backends.yaml.backup

# 2. Remove config
rm deploy/config/backends.yaml

# 3. Restart orchestrator
./fluxibri down
./fluxibri up --non-interactive --quick

# 4. Test query (should fallback to default llama.cpp)
./fluxibri ask "Hello world" --timeout 60 > /tmp/missing_config_test.txt 2>&1

# 5. Check logs
./fluxibri logs orchestrator | grep -i "backend.*failed\|fallback\|llama.cpp" > /tmp/missing_config_logs.txt

# 6. Restore config
mv deploy/config/backends.yaml.backup deploy/config/backends.yaml
```

**Expected Results**: - ✅ Orchestrator starts successfully (no fatal
error) - ✅ Logs show:
`Backend selector initialization failed, using default llama.cpp backend` -
✅ Query succeeds using llama.cpp - ✅ No crashes or panics

**Validation Criteria**: - Graceful degradation to llama.cpp - No fatal
errors - Query succeeds - Warning logged about missing config

**Rollback Trigger**: Orchestrator fails to start or queries fail
permanently

------------------------------------------------------------------------

# ## Test 4.2: Invalid Backend Configuration

**Objective**: Validate error handling for malformed YAML

**Steps**:

``` bash
# 1. Create invalid config
cat > deploy/config/backends.yaml << 'EOF'
backends:
  - name: broken_backend
    type: invalid_type
# Missing required fields
EOF

# 2. Restart orchestrator
./fluxibri down
./fluxibri up --non-interactive --quick

# 3. Check startup logs
./fluxibri logs orchestrator | grep -i "error\|warning\|backend" | head -20

# 4. Test query still works (should fallback)
./fluxibri ask "Test query" --timeout 60
```

**Expected Results**: - ✅ Orchestrator logs validation error for
invalid config - ✅ Graceful fallback to default backend - ✅ Query
succeeds despite config error - ✅ No crashes

**Validation Criteria**: - Config validation error logged - Fallback
mechanism works - Orchestrator remains operational - Clear error message
to user

**Rollback Trigger**: Orchestrator crashes on invalid config

------------------------------------------------------------------------

# ## Test 4.3: Hardware Constraint Mismatch

**Objective**: Validate behavior when no backend matches hardware

**Steps**:

``` bash
# 1. Modify config to require non-existent hardware
cat > deploy/config/backends.yaml << 'EOF'
backends:
  - name: impossible_backend
    type: vllm
    hardware:
      gpu: required
      vram_gb: 999999
      cuda_compute: "99.0"
EOF

# 2. Test query
./fluxibri ask "Test hardware mismatch" --timeout 60 > /tmp/hardware_mismatch.txt 2>&1

# 3. Check error handling
cat /tmp/hardware_mismatch.txt
./fluxibri logs orchestrator | grep -i "hardware\|constraint\|no.*backend"
```

**Expected Results**: - ✅ Query fails with clear error:
`No backends match constraints` - ✅ Error message lists required
hardware vs available - ✅ Suggests config changes or hardware
upgrades - ✅ No crashes or stack traces

**Validation Criteria**: - Clear error message - Helpful debugging
info - No crashes - Logs explain constraint mismatch

**Rollback Trigger**: Unclear error or orchestrator crash

------------------------------------------------------------------------

# # Phase 5: Documentation & Operational Validation

# ## Test 5.1: Configuration Documentation Accuracy

**Objective**: Validate backends.yaml.example matches implementation

**Steps**:

``` bash
# 1. Verify all backends in example are tested
backends=(llama_cpp_small llama_cpp_gpu vllm_gpu sglang_gpu powerinfer_local tokasaurus_gpu bitnet_cpu)

for backend in "${backends[@]}"; do
    echo "Checking backend: $backend"
    grep -q "name: $backend" deploy/config/backends.yaml.example || echo "❌ Missing: $backend"
done

# 2. Validate schema fields documented
required_fields=(name type models hardware exec metrics constraints)

for field in "${required_fields[@]}"; do
    echo "Checking field: $field"
    grep -q "$field:" deploy/config/backends.yaml.example || echo "❌ Missing field: $field"
done

# 3. Cross-reference with Multi_Backend_Strategy.md
docs_backends=$(grep -o 'name: [a-z_]*' docs/4_explanation/architecture/Multi_Backend_Strategy.md | wc -l)
config_backends=$(grep -o 'name: [a-z_]*' deploy/config/backends.yaml.example | wc -l)

echo "Backends in docs: $docs_backends"
echo "Backends in config: $config_backends"

if [ "$docs_backends" -ne "$config_backends" ]; then
    echo "⚠️  Backend count mismatch between docs and config"
fi
```

**Expected Results**: - ✅ All 7 backends present in example config - ✅
All required fields documented - ✅ Docs match config (backend count
consistent) - ✅ No undocumented backends

**Validation Criteria**: - Example config complete - Documentation
accurate - No missing fields or backends

**Rollback Trigger**: Major documentation inconsistencies found

------------------------------------------------------------------------

# ## Test 5.2: Monitoring & Telemetry

**Objective**: Validate backend selection metrics exported

**Steps**:

``` bash
# 1. Check if Prometheus metrics endpoint exists
curl -s http://localhost:9090/metrics | grep -i "backend" > /tmp/backend_metrics.txt

# 2. Expected metrics:
# - backend_selection_total{backend="llama_cpp_small"}
# - backend_selection_duration_seconds
# - backend_fallback_total{from="vllm_gpu",to="sglang_gpu"}
# - backend_errors_total{backend="vllm_gpu",error="timeout"}

# 3. Validate metrics present
expected_metrics=(
    "backend_selection_total"
    "backend_selection_duration_seconds"
    "backend_errors_total"
)

for metric in "${expected_metrics[@]}"; do
    if grep -q "$metric" /tmp/backend_metrics.txt; then
        echo "✅ Metric found: $metric"
    else
        echo "⚠️  Metric missing: $metric (to be implemented)"
    fi
done
```

**Expected Results**: - ✅ Backend selection metrics exported (if
implemented) - ✅ Metrics include backend name labels - ✅ Duration
histograms present - ⚠️ If not implemented: Note in backlog for Phase 2

**Validation Criteria**: - Metrics endpoint accessible - Backend labels
present - Metrics increment with queries

**Rollback Trigger**: N/A (monitoring is optional for Phase 1)

------------------------------------------------------------------------

# # Phase 6: Rollback & Recovery Testing

# ## Test 6.1: Rollback to Single-Backend Mode

**Objective**: Validate system can revert to llama.cpp-only mode

**Steps**:

``` bash
# 1. Disable multi-backend via config
export BACKEND_MULTI_BACKEND_ENABLED=0

# 2. Restart orchestrator
./fluxibri down
./fluxibri up --non-interactive --quick

# 3. Test query (should use only llama.cpp)
./fluxibri ask "Test rollback mode" --timeout 60

# 4. Verify single backend used
./fluxibri logs orchestrator | grep -i "backend" | grep -v "multi-backend disabled"

# 5. Re-enable multi-backend
unset BACKEND_MULTI_BACKEND_ENABLED
./fluxibri down
./fluxibri up --non-interactive --quick
```

**Expected Results**: - ✅ System works in single-backend mode - ✅ No
backend selection logic executed - ✅ Queries use llama.cpp directly -
✅ Re-enabling works smoothly

**Validation Criteria**: - Backward compatibility maintained - No errors
in single-backend mode - Easy to toggle modes

**Rollback Trigger**: N/A (this IS the rollback mechanism)

------------------------------------------------------------------------

# ## Test 6.2: Configuration Hot-Reload

**Objective**: Validate backend config can be updated without restart

**Steps**:

``` bash
# 1. Modify backends.yaml while orchestrator running
cat >> deploy/config/backends.yaml << 'EOF'
  - name: test_new_backend
    type: llama.cpp
# ... config ...
EOF

# 2. Send SIGHUP to orchestrator (if hot-reload implemented)
orchestrator_pid=$(pgrep -f "orchestrator")
kill -HUP $orchestrator_pid

# 3. Wait for reload
sleep 5

# 4. Check logs
./fluxibri logs orchestrator | grep -i "reload\|config.*updated"

# 5. Verify new backend available
./fluxibri ask "Test new backend" --timeout 60
```

**Expected Results**: - ✅ Config reloaded without restart (if
implemented) - ✅ New backend available immediately - ⚠️ If not
implemented: Requires orchestrator restart

**Validation Criteria**: - Hot-reload works (optional Phase 2 feature) -
OR: Restart required but works cleanly

**Rollback Trigger**: N/A (enhancement feature)

------------------------------------------------------------------------

# # Test Summary & Sign-Off Criteria

# ## Minimum Passing Criteria (Phase 1 Launch)

  Test Category       Passing Threshold        Critical Tests
  ------------------- ------------------------ ----------------
  Unit Tests          100% pass                Tests 1.1-1.7
  Integration Tests   ≥80% pass                Tests 2.1-2.2
  Performance Tests   ≥80% success rate        Test 3.1
  Negative Tests      100% graceful handling   Tests 4.1-4.2

# ## Sign-Off Checklist

-   [ ] All unit tests pass (7/7)
-   [ ] Backend registry loads correctly
-   [ ] Complexity-based routing works
-   [ ] Energy-aware selection validated
-   [ ] Fallback chains execute correctly
-   [ ] Orchestrator integration successful
-   [ ] End-to-end queries succeed with backend selection
-   [ ] Concurrent queries handled (≥80% success)
-   [ ] Graceful degradation tested (missing config)
-   [ ] Documentation accurate and complete
-   [ ] Rollback mechanism validated

# ## Known Limitations (Phase 1)

1.  **Worker Pool Separation**: Single llama.cpp worker pool, no
    per-backend workers yet
2.  **Job Format**: Backend field not yet in proto/Job struct (Phase 2)
3.  **Adapter Layer**: No unified backend adapter interface (Phase 2)
4.  **Prometheus Metrics**: Backend selection telemetry not implemented
    (Phase 2)
5.  **Hot Reload**: Config changes require orchestrator restart

# ## Rollback Plan

If critical failures occur:

``` bash
# 1. Disable multi-backend
export BACKEND_MULTI_BACKEND_ENABLED=0

# 2. Revert code changes
git revert <commit-hash-of-multi-backend>

# 3. Rebuild
./scripts/quickstart.sh --force-build

# 4. Restart stack
./fluxibri down
./fluxibri up --quick

# 5. Verify single-backend mode
./fluxibri ask "Test rollback" --timeout 60
```

------------------------------------------------------------------------

# # Test Execution Log Template

``` markdown
# # Test Execution: <Date>
**Tester**: <Name>
**Environment**: <Hardware specs>
**Duration**: <Total time>

# ## Phase 1: Unit Tests
- [ ] Test 1.1: Registry Loading - ✅ PASS / ❌ FAIL
- [ ] Test 1.2: Complexity Routing - ✅ PASS / ❌ FAIL
- [ ] Test 1.3: Energy Selection - ✅ PASS / ❌ FAIL
- [ ] Test 1.4: Voice Latency - ✅ PASS / ❌ FAIL
- [ ] Test 1.5: Structured Output - ✅ PASS / ❌ FAIL
- [ ] Test 1.6: Air-Gap Constraints - ✅ PASS / ❌ FAIL
- [ ] Test 1.7: Fallback Chains - ✅ PASS / ❌ FAIL

# ## Phase 2: Integration Tests
- [ ] Test 2.1: Orchestrator Init - ✅ PASS / ❌ FAIL
- [ ] Test 2.2: E2E Queries - ✅ PASS / ❌ FAIL
- [ ] Test 2.3: Fallback Execution - ✅ PASS / ❌ FAIL

# ## Phase 3: Performance Tests
- [ ] Test 3.1: Concurrent Queries - Success Rate: ___%
- [ ] Test 3.2: Energy Budget - ✅ PASS / ❌ FAIL

# ## Phase 4: Negative Tests
- [ ] Test 4.1: Missing Config - ✅ PASS / ❌ FAIL
- [ ] Test 4.2: Invalid Config - ✅ PASS / ❌ FAIL
- [ ] Test 4.3: Hardware Mismatch - ✅ PASS / ❌ FAIL

# ## Phase 5: Documentation
- [ ] Test 5.1: Config Accuracy - ✅ PASS / ❌ FAIL
- [ ] Test 5.2: Monitoring - ✅ PASS / ⚠️ NOT IMPL / ❌ FAIL

# ## Phase 6: Rollback
- [ ] Test 6.1: Single-Backend Mode - ✅ PASS / ❌ FAIL
- [ ] Test 6.2: Hot-Reload - ✅ PASS / ⚠️ NOT IMPL / ❌ FAIL

# ## Overall Result
- **Status**: ✅ APPROVED FOR PRODUCTION / ⚠️ APPROVED WITH LIMITATIONS / ❌ BLOCKED
- **Critical Issues**: <List any blockers>
- **Recommendations**: <Improvements for Phase 2>
```

------------------------------------------------------------------------

# # Next Steps After Testing

1.  **If All Tests Pass**:
    - Tag release: `git tag v1.x.x-multi-backend-alpha`
    - Update production deployment docs
    - Monitor backend selection metrics in production
2.  **If Tests Fail**:
    - Document failures in GitHub issues
    - Prioritize fixes by severity
    - Re-run affected test suites
3.  **Phase 2 Planning**:
    - Implement per-backend worker pools
    - Add Prometheus telemetry
    - Extend Job proto with backend fields
    - Build unified backend adapter layer

------------------------------------------------------------------------

**Document Maintained By**: Orchestrator Team **Last Updated**:
2025-10-07 **Next Review**: After Phase 1 deployment
