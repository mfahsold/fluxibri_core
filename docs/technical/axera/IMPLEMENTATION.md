# Fluxibri-Axera: 12-Week Implementation Roadmap

**Project Codename:** Project Meridian **Duration:** 12 weeks (3 phases
after planning) **Target Success:** ≥ 3.0 tok/s (baseline CPU: 1.8-1.9
tok/s, 67% improvement) **Stakeholders:** Architecture Lead, Project
Lead, Hardware Owners

------------------------------------------------------------------------

# # Phase 0: Planning & Preparation (Weeks 1-2)

# ## Deliverables

1.  **Build System Integration** (Week 1)
    - Add CMake targets for Axera bridge compilation
    - Create `CMakeLists.txt` for `internal/axera/cpp_bridge/`
    - Add conditional compilation flag: `-DENABLE_AXERA=ON`
    - Create Docker cross-compile image: `fluxibri-axera-builder`
    - Autodetect Axera SDK location from environment
    - **Definition of Done:** CMake builds libaxera_bridge.a without
        errors
2.  **Skeleton Code & Project Structure** (Week 1-2)
    - Create Go package: `pkg/axera/`
    - Create C++ bridge: `internal/axera/cpp_bridge/`
    - Create test infrastructure: `tests/axera/`
    - Create deployment artifacts: `deploy/axera/`
    - Create documentation: `docs/technical/axera/`
    - **Definition of Done:** All directories exist with README.md
        files
3.  **API Specification & Documentation** (Week 1-2)
    - Finalize Backend interface
    - Document all public Go functions
    - Create examples in `/examples/axera/`
    - Create integration guide for Fluxibri orchestrator
    - **Definition of Done:** API_SPEC.md and ARCHITECTURE.md
        complete, stakeholder review complete
4.  **Test Framework Setup** (Week 2)
    - Create unit test structure
    - Create integration test framework
    - Create hardware test harness template
    - Define benchmark methodology
    - **Definition of Done:** `make test-axera` runs but fails (no
        implementation)
5.  **Stakeholder Sign-Off** (Week 2)
    - Present PROJECT_CHARTER.md to leadership
    - Obtain approvals from:
        - Architecture Lead (on design)
        - Project Lead (on timeline)
        - Hardware Owner (on device access)
    - Create risk register and mitigation plan
    - **Definition of Done:** PROJECT_CHARTER.md signed with
        stakeholder initials

# ## Success Criteria

-   [ ] CMake builds skeleton bridge without errors
-   [ ] All documentation reviewed and approved
-   [ ] Test framework structure in place
-   [ ] Stakeholder sign-offs obtained
-   [ ] Risk register created and shared

------------------------------------------------------------------------

# # Phase 1: Foundation (Weeks 3-4)

# ## Component 1: GGUFLoader (Week 3)

**Purpose:** Parse GGUF files and extract tensor metadata

**Tasks:** 1. Implement GGUF header parser 2. Implement tensor metadata
extraction 3. Create tensor buffer management 4. Add unit tests
(table-driven, 100% coverage) 5. Benchmark: measure parse time for
Mistral-7B (target: \<100ms)

**Code Location:** `pkg/axera/gguf_loader.go`

**Definition of Done:**

    ✓ Parse GGUF v3 format
    ✓ Extract all tensor metadata without loading weights
    ✓ Support INT8, FP16, FP32 quantization types
    ✓ Unit tests: ≥95% coverage
    ✓ Parse Mistral-7B in <100ms

**Testing:**

``` bash
go test ./pkg/axera -v -run TestGGUFLoader -cover
```

------------------------------------------------------------------------

# ## Component 2: EngineController (C++ Bridge) (Week 3-4)

**Purpose:** Wrap Axera Engine API for Go

**Tasks:** 1. Create C++ wrapper around AX_ENGINE\_\* API 2. Implement
Cgo bindings 3. Create error handling with proper context 4. Add
connection pooling/session management 5. Create unit tests via Cgo
integration tests

**Code Location:** - C++:
`internal/axera/cpp_bridge/engine_controller.hpp` - Cgo:
`pkg/axera/engine_cgo.go`

**Definition of Done:**

    ✓ Init → CreateHandle → RunSync → Destroy cycle works
    ✓ Error messages wrapped with context
    ✓ Memory allocation/deallocation balanced
    ✓ No resource leaks (valgrind clean)
    ✓ Integration tests pass on hardware

**Critical API Wraps:** - `AX_ENGINE_Init()` -
`AX_ENGINE_CreateHandle()` - `AX_ENGINE_SetIO()` -
`AX_ENGINE_RunSync()` - `AX_ENGINE_DestroyHandle()`

------------------------------------------------------------------------

# ## Component 3: NPUMemoryManager (Week 4)

**Purpose:** Manage Axera NPU memory allocations

**Tasks:** 1. Create memory allocation tracker 2. Implement buffer
allocation strategy (pre-allocate, reuse) 3. Add memory transfer
functions (CPU↔NPU) 4. Implement memory cleanup on errors 5. Add leak
detection tests

**Code Location:** `internal/axera/cpp_bridge/memory_manager.hpp` +
`pkg/axera/memory.go`

**Definition of Done:**

    ✓ Allocate/deallocate without leaks
    ✓ Reuse buffers across layers
    ✓ Track memory usage accurately
    ✓ Fail gracefully on OOM
    ✓ <5ms overhead per allocation

------------------------------------------------------------------------

# ## Component 4: AxeraNPUBackend Skeleton (Week 4)

**Purpose:** Main backend struct and lifecycle management

**Tasks:** 1. Create Backend struct 2. Implement Init() method 3.
Implement Shutdown() method 4. Implement GetStatus() method (basic) 5.
Wire all Phase 1 components together

**Code Location:** `pkg/axera/backend.go`

**Definition of Done:**

    ✓ backend.Init() succeeds on hardware
    ✓ Loads GGUF file
    ✓ Initializes Axera Engine
    ✓ GetStatus() returns valid state
    ✓ Shutdown() cleans up resources

# ## Phase 1 Testing

``` bash
# All tests pass:
make test-axera-phase1

# Integration test:
./cmd/axera_benchmark/main.go --model /models/mistral.gguf --test init
# Expected: "Init successful, NPU ready"
```

# ## Phase 1 Success Criteria

-   [ ] GGUFLoader parses Mistral-7B in \<100ms
-   [ ] EngineController Init→Run→Destroy cycle works
-   [ ] NPUMemoryManager allocates without leaks
-   [ ] Backend skeleton loads model and initializes NPU
-   [ ] All Phase 1 code reviewed and approved
-   [ ] Integration tests pass on real hardware

------------------------------------------------------------------------

# # Phase 2: Execution & Routing (Weeks 5-7)

# ## Component 1: LayerRouter (Week 5)

**Purpose:** Decide CPU vs NPU execution per layer

**Tasks:** 1. Analyze layer types (MatMul, Attention, Activation, Norm)
2. Create routing decision tree 3. Implement heuristic:
memory-heavy→NPU, control-heavy→CPU 4. Add profiling capability for
per-layer optimization 5. Create table-driven routing tests

**Code Location:** `pkg/axera/layer_router.go`

**Routing Rules:**

    • Embedding layers (input_ids→embeddings) → CPU (sequential, small)
    • Attention QKV projections → NPU (large matrix ops)
    • Attention softmax/weights → CPU (control flow)
    • Attention output projection → NPU
    • FFN first linear (hidden_size→inner) → NPU (large)
    • FFN GELU activation → CPU (simple, low latency)
    • FFN second linear (inner→hidden_size) → NPU (large)
    • Layer norm → CPU (lightweight)
    • Logits head → CPU (final decision)

**Definition of Done:**

    ✓ Route all 32 Mistral layers correctly
    ✓ Explain routing decision per layer
    ✓ Support custom routing hints
    ✓ ≥95% test coverage

------------------------------------------------------------------------

# ## Component 2: CPUExecutor (Week 5-6)

**Purpose:** Execute layers on CPU via llama.cpp

**Tasks:** 1. Integrate llama.cpp context 2. Create layer execution
wrapper 3. Implement data marshaling (tensor↔llama format) 4. Add
fallback error handling 5. Create unit tests

**Code Location:** `pkg/axera/cpu_executor.go`

**Definition of Done:**

    ✓ Execute embeddings on CPU
    ✓ Execute attention on CPU
    ✓ Execute FFN on CPU
    ✓ Data marshaling <5ms overhead
    ✓ Fallback works on any error

------------------------------------------------------------------------

# ## Component 3: NPUExecutor (Week 6)

**Purpose:** Execute layers on Axera NPU

**Tasks:** 1. Create layer execution wrapper for C++ 2. Implement model
loading to NPU 3. Create inference loop 4. Add error handling & fallback
5. Create hardware integration tests

**Code Location:** `internal/axera/cpp_bridge/executor.hpp` +
`pkg/axera/npu_executor.go`

**Definition of Done:**

    ✓ Execute Mistral layer on NPU
    ✓ Handle data layout conversions
    ✓ <50ms per layer (vs <5ms goal, tolerate startup)
    ✓ Fallback to CPU on error
    ✓ No crashes or hangs

------------------------------------------------------------------------

# ## Component 4: Token Generation Loop (Week 7)

**Purpose:** Full end-to-end token generation

**Tasks:** 1. Implement GenerateTokens() method 2. Create token
embedding loop 3. Implement sampling (temperature, top-p) 4. Add
stopping logic (max tokens, stop sequences) 5. Create integration tests

**Code Location:** `pkg/axera/backend.go:GenerateTokens()`

**Definition of Done:**

    ✓ Generate first token (TTFT <1000ms)
    ✓ Generate 100 tokens
    ✓ Apply temperature/top-p correctly
    ✓ Stop on max tokens or stop sequences
    ✓ ≥90% accuracy match vs pure CPU

# ## Phase 2 Testing

``` bash
make test-axera-phase2

# Integration test:
./cmd/axera_benchmark/main.go \
  --model /models/mistral.gguf \
  --prompt "Hello world" \
  --max-tokens 50 \
  --measure

# Expected output:
# Generated: "Hello world is a common greeting..."
# Throughput: 1.5-2.0 tok/sec (CPU fallback)
# Latency breakdown by layer
```

# ## Phase 2 Success Criteria

-   [ ] LayerRouter correctly classifies all layers
-   [ ] CPUExecutor executes layers with \<5ms overhead
-   [ ] NPUExecutor executes layers without crashes
-   [ ] Token generation loop produces sensible output
-   [ ] Performance profiling shows where time spent
-   [ ] Fallback mechanism works reliably
-   [ ] All Phase 2 tests pass

------------------------------------------------------------------------

# # Phase 3: Optimization & Integration (Weeks 8-11)

# ## Week 8: Performance Monitoring & Profiling

**Tasks:** 1. Implement PerformanceMonitor component 2. Add per-layer
timing instrumentation 3. Create performance reporting 4. Identify
bottlenecks via profiling 5. Create performance test suite

**Definition of Done:**

    ✓ Measure execution time per layer
    ✓ Track CPU vs NPU split
    ✓ Report metrics via GetMetrics()
    ✓ Identify 3+ optimization opportunities

# ## Week 9: Hybrid Optimization

**Tasks:** 1. Implement layer pipelining (CPU+NPU parallel) 2. Optimize
data transfer overhead 3. Implement KV cache on NPU (if possible) 4.
Tune batch sizes and threading 5. Profile & measure improvement

**Expected Wins:** - Pipelining: 20-30% latency reduction - KV cache:
10-15% throughput improvement - Batch tuning: 5-10% improvement

**Definition of Done:**

    ✓ Measure improvement from each optimization
    ✓ Cumulative throughput ≥2.5 tok/sec
    ✓ Profile shows balanced CPU/NPU utilization

# ## Week 10: Error Handling & Reliability

**Tasks:** 1. Comprehensive error injection tests 2. Test all fallback
paths 3. Implement recovery strategies 4. Add health checks &
diagnostics 5. Document error codes

**Scenarios to Test:** - NPU disconnected mid-inference - Out of NPU
memory - Corrupted model weights - Timeout during layer execution - CPU
thread exhaustion

**Definition of Done:**

    ✓ 100% of error paths tested
    ✓ No unhandled panics
    ✓ Graceful degradation to CPU
    ✓ Helpful error messages for users

# ## Week 11: Orchestrator Integration

**Tasks:** 1. Wire AxeraNPU backend into Fluxibri orchestrator 2. Add
backend selector logic 3. Create configuration loading from Viper 4. Add
orchestrator-level metrics aggregation 5. Create integration tests with
full stack

**Definition of Done:**

    ✓ Orchestrator can route queries to Axera
    ✓ Configuration from .env and config.toml
    ✓ Metrics available in orchestrator dashboard
    ✓ Full integration tests pass

# ## Phase 3 Testing

``` bash
make test-axera-phase3
make test-integration-axera

# Full benchmark:
./fluxibri ask "Long prompt..." --backend axera --benchmark
# Expected: ≥3.0 tok/sec
```

# ## Phase 3 Success Criteria

-   [ ] Throughput ≥ 3.0 tok/sec (67% improvement over baseline)
-   [ ] Performance monitor working & accurate
-   [ ] Hybrid optimizations implemented & measured
-   [ ] Error handling comprehensive & tested
-   [ ] Orchestrator integration complete
-   [ ] All Phase 3 tests pass
-   [ ] Documentation updated

------------------------------------------------------------------------

# # Phase 4: Production Ready (Weeks 12-14)

# ## Week 12: Documentation & Deployment

**Tasks:** 1. Update API documentation 2. Create deployment guide for
ARM64 3. Write troubleshooting guide 4. Document configuration options
5. Create runbook for common issues

**Deliverables:** - `docs/technical/axera/DEPLOYMENT.md` -
`docs/technical/axera/TROUBLESHOOTING.md` -
`docs/technical/axera/CONFIGURATION.md` - Commented examples in
`/examples/axera/`

**Definition of Done:**

    ✓ New users can deploy without assistance
    ✓ Troubleshooting guide covers 90% of issues
    ✓ Configuration guide complete

# ## Week 13: Testing & Validation

**Tasks:** 1. Full regression test suite 2. Performance validation on
multiple Axera variants 3. Stress testing (long sessions, high load) 4.
Power consumption benchmarking 5. Thermal stability testing

**Validation Checklist:** - \[ \] Throughput stable across 100 runs - \[
\] No memory leaks after 1000 tokens - \[ \] Thermal performance
acceptable - \[ \] Power usage measured - \[ \] Latency P95 \< 500ms per
token

**Definition of Done:**

    ✓ All validation tests pass
    ✓ Performance stable & reproducible
    ✓ Ready for production use

# ## Week 14: Release & GA

**Tasks:** 1. Create release notes 2. Tag git release 3. Build final
Docker images 4. Create distribution package 5. Announce to users

**Deliverables:** - Git tag: `axera-v1.0.0` - Docker image:
`fluxibri:axera-v1.0.0-arm64` - Distribution:
`fluxibri-axera-1.0.0.tar.gz` - Release notes: Changelog entry

------------------------------------------------------------------------

# # Success Metrics Summary

# ## Performance Targets

  Metric              Target                 Validation
  ------------------- ---------------------- -----------------------
  Throughput          ≥ 3.0 tok/s            Benchmark 100 runs
  TTFT                ≤ 1000ms               Profile first token
  Per-token latency   ≤ 500ms                P95 measurement
  Memory (NPU)        \< 2GB                 Real device test
  Memory (CPU)        \< 1GB                 Real device test
  Fallback success    100%                   Error injection tests
  Accuracy            ≥ 99.5% match to CPU   Output verification

# ## Quality Targets

  Metric                   Target              Validation
  ------------------------ ------------------- -------------------------------
  Test coverage            ≥ 90%               Code coverage report
  Unit test pass rate      100%                `make test-axera`
  Integration test pass    100%                `make test-integration-axera`
  Documentation coverage   100%                API documented
  Error handling           100% paths tested   Error injection suite
  Resource leaks           0 detected          Valgrind/ASan

------------------------------------------------------------------------

# # Risk Management

# ## High-Risk Items

1.  **NPU not fully available for inference**
    - Mitigation: Start with CPU-only, add NPU later
    - Fallback: Pure CPU backend (1.8-1.9 tok/s)
2.  **Performance doesn't meet 3.0 tok/s target**
    - Mitigation: Profile early, identify bottlenecks in Week 8
    - Fallback: Accept 2.5 tok/s, document reasons
3.  **Hardware compatibility issues**
    - Mitigation: Test on multiple Axera variants
    - Fallback: Document supported hardware versions
4.  **Integration with Fluxibri orchestrator complex**
    - Mitigation: Start integration in Week 11, not Week 1
    - Fallback: Create standalone backend binary first

# ## Mitigation Timeline

-   **Week 2:** Risk register finalized
-   **Week 4:** Hardware validation confirms functionality
-   **Week 7:** Performance profiling identifies bottlenecks
-   **Week 9:** Optimization results measured (go/no-go)
-   **Week 11:** Integration feasibility proven
-   **Week 13:** Final validation on production hardware

------------------------------------------------------------------------

# # Stakeholder Communication Plan

# ## Weekly Standups (Tuesdays 10am)

-   15 min: status update (completed, in-progress, blocked)
-   5 min: demo (if applicable)
-   5 min: discuss blockers

# ## Bi-Weekly Reviews (Thursdays 2pm)

-   Demo of phase deliverables
-   Architecture review
-   Performance metrics review
-   Risk assessment

# ## Monthly Reports (First Monday)

-   Summary of completed tasks
-   Metrics update
-   Risk register review
-   Forecast for next month

# ## Gate Reviews

-   **Phase 0→1:** Architecture approved
-   **Phase 1→2:** GGUFLoader + EngineController working
-   **Phase 2→3:** End-to-end token generation working
-   **Phase 3→4:** Throughput ≥ 2.8 tok/s
-   **Phase 4→GA:** All validation tests pass

------------------------------------------------------------------------

# # Code Organization Reference

    fluxibri_core/
    ├── pkg/axera/                      # Public Go API
    │   ├── backend.go                  # Main Backend struct
    │   ├── gguf_loader.go              # GGUF parsing
    │   ├── layer_router.go             # CPU vs NPU routing
    │   ├── cpu_executor.go             # CPU-side execution
    │   ├── npu_executor.go             # NPU execution wrapper
    │   ├── engine_cgo.go               # Cgo bindings
    │   ├── memory.go                   # Memory management
    │   ├── performance_monitor.go      # Metrics collection
    │   └── types.go                    # All public types
    │
    ├── internal/axera/                 # Internal components
    │   └── cpp_bridge/                 # C++ bridge
    │       ├── engine_controller.hpp   # Axera API wrapper
    │       ├── memory_manager.hpp      # NPU memory mgmt
    │       ├── executor.hpp            # Layer executor
    │       └── CMakeLists.txt
    │
    ├── tests/axera/                    # Test suite
    │   ├── unit/
    │   ├── integration/
    │   └── hardware/
    │
    ├── docs/technical/axera/           # Documentation
    │   ├── PROJECT_CHARTER.md
    │   ├── ARCHITECTURE.md
    │   ├── API_SPEC.md
    │   ├── IMPLEMENTATION.md           # This file
    │   ├── DEPLOYMENT.md
    │   ├── TROUBLESHOOTING.md
    │   └── CONFIGURATION.md
    │
    ├── examples/axera/                 # Usage examples
    │   ├── basic.go
    │   ├── benchmarking.go
    │   └── integration.go
    │
    └── cmd/axera_benchmark/            # Standalone benchmark tool
        └── main.go

------------------------------------------------------------------------

# # Next Steps (Immediate)

1.  **Circulate PROJECT_CHARTER.md for stakeholder signatures** (This
    week)
2.  **Schedule Phase 0 kickoff meeting** (Next week)
3.  **Set up CI/CD pipeline for Axera tests** (Week 1 of Phase 0)
4.  **Create build infrastructure** (Week 1 of Phase 0)
