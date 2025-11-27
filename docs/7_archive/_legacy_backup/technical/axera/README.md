# Fluxibri-Axera Project: Complete Package

Welcome to the Fluxibri-Axera (FXA) sub-project, codenamed **Project
Meridian**. This directory contains all governance, architecture, API,
and implementation documentation for building a hybrid CPU+NPU backend
that leverages Axera hardware for accelerated LLM inference.

------------------------------------------------------------------------

# # Quick Navigation

# ## For Project Leadership

Start here to understand governance, timeline, and success criteria: -
**[PROJECT_CHARTER.md](PROJECT_CHARTER.md)** --- Official project
charter with phases, stakeholder approval framework, and git workflow

# ## For Architects & Technical Leads

Start here to understand system design and implementation approach: -
**[ARCHITECTURE.md](ARCHITECTURE.md)** --- Technical architecture,
component design, data flow, and optimization strategy

# ## For Developers & Implementation Teams

Start here to understand APIs and build schedule: -
**[API_SPEC.md](API_SPEC.md)** --- Complete Go API specification with
usage examples - **[IMPLEMENTATION.md](IMPLEMENTATION.md)** --- 12-week
detailed implementation roadmap with success metrics

# ## For DevOps & Deployment

Start here for deployment and troubleshooting: -
**[DEPLOYMENT.md](DEPLOYMENT.md)** --- Coming Week 12 (deployment guide
for ARM64) - **[TROUBLESHOOTING.md](TROUBLESHOOTING.md)** --- Coming
Week 12 (common issues and solutions)

------------------------------------------------------------------------

# # Project Overview

# ## What We're Building

**Hybrid CPU+NPU Backend** for Fluxibri that achieves: - **Throughput
Target:** ≥ 3.0 tok/s (baseline CPU: 1.8-1.9 tok/s, \~67% improvement) -
**Hardware:** Axera AX650, AX620 NPU devices - **Model:** Mistral-7B
(quantized to INT8) - **Integration:** Seamless routing from Fluxibri
orchestrator

# ## Why Axera?

-   **Open Public API:** Axera Engine API is publicly documented (no
    proprietary compiler needed)
-   **Performance:** NPU acceleration for matrix operations (2-5×
    speedup over CPU)
-   **Energy Efficiency:** Power-optimized execution for edge/mobile
    scenarios
-   **Availability:** You have working hardware + SDK in your
    environment

# ## Architecture at a Glance

    User Query
        ↓
    Fluxibri Orchestrator (Port 9000)
        ├─ Route to Axera backend
        ↓
    AxeraNPU Backend (This Project)
        ├─ Parse GGUF weights
        ├─ Route layers → CPU or NPU
        ├─ CPU Executor: Embeddings, Activations, Control
        ├─ NPU Executor: Matrix ops, Attention, FFN
        ├─ Monitor performance & metrics
        └─ Fallback to CPU on error
        ↓
    Response to User

------------------------------------------------------------------------

# # Key Components

# ## Phase 1: Foundation (Weeks 3-4)

-   **GGUFLoader** --- Parse Mistral-7B weights, \<100ms
-   **EngineController** --- Wrap Axera Engine API via Cgo
-   **NPUMemoryManager** --- Allocate/manage NPU buffers
-   **Backend Skeleton** --- Wire components together

# ## Phase 2: Execution (Weeks 5-7)

-   **LayerRouter** --- CPU vs NPU routing decisions
-   **CPUExecutor** --- Execute via llama.cpp
-   **NPUExecutor** --- Execute on Axera NPU
-   **Token Generation Loop** --- Full end-to-end inference

# ## Phase 3: Optimization (Weeks 8-11)

-   **Performance Monitor** --- Measure per-layer execution
-   **Hybrid Optimizations** --- Pipelining, KV cache
-   **Error Handling** --- Comprehensive fallback mechanisms
-   **Orchestrator Integration** --- Wire into Fluxibri

# ## Phase 4: Production (Weeks 12-14)

-   **Documentation** --- Deployment, troubleshooting, configuration
-   **Validation** --- Stress testing, power measurement, thermal
-   **Release** --- GA ready, production deployment

------------------------------------------------------------------------

# # Success Criteria

# ## Performance (Hard Targets)

  Metric          Target          Method
  --------------- --------------- ---------------------
  Throughput      ≥ 3.0 tok/s     Benchmark 100 runs
  TTFT            ≤ 1000ms        Profile first token
  Latency (P95)   ≤ 500ms/token   Statistical measure
  Memory (NPU)    \< 2GB          Real device test
  Memory (CPU)    \< 1GB          Real device test

# ## Quality (Hard Targets)

  Metric                  Target              Method
  ----------------------- ------------------- -------------------------------
  Test Coverage           ≥ 90%               Coverage report
  Unit Test Pass          100%                `make test-axera`
  Integration Test Pass   100%                `make test-integration-axera`
  Error Handling          100% paths tested   Error injection
  Resource Leaks          0 detected          Valgrind/ASan

# ## Accuracy

-   Output match vs pure CPU: ≥ 99.5%
-   Fallback success rate: 100%

------------------------------------------------------------------------

# # Timeline at a Glance

  -----------------------------------------------------------------------------
  Phase              Weeks          Focus          Success Gate
  ------------------ -------------- -------------- ----------------------------
  **Planning**       1-2            Build system,  Architecture approved
                                    API spec,      
                                    stakeholder    
                                    approval       

  **Foundation**     3-4            Core           Phase 1 tests pass
                                    components:    
                                    GGUF, Engine,  
                                    Memory         

  **Execution**      5-7            Routing,       End-to-end working
                                    CPU/NPU exec,  
                                    token loop     

  **Optimization**   8-11           Performance,   ≥ 2.8 tok/s measured
                                    error          
                                    handling,      
                                    integration    

  **Production**     12-14          Docs,          All validation pass
                                    validation, GA 
                                    release        
  -----------------------------------------------------------------------------

**Total Duration:** 14 weeks (3.5 months) from phase 0 kickoff to GA
release

------------------------------------------------------------------------

# # File Structure

    docs/technical/axera/
    ├── README.md (this file)           # Project overview
    ├── PROJECT_CHARTER.md              # Governance & approvals
    ├── ARCHITECTURE.md                 # System design
    ├── API_SPEC.md                     # Go API documentation
    ├── IMPLEMENTATION.md               # 12-week roadmap
    ├── DEPLOYMENT.md                   # Coming Week 12
    └── TROUBLESHOOTING.md              # Coming Week 12

    pkg/axera/                           # Public Go API
    ├── backend.go                       # Main Backend struct
    ├── gguf_loader.go                  # GGUF parser
    ├── layer_router.go                 # CPU vs NPU routing
    ├── cpu_executor.go                 # CPU execution
    ├── npu_executor.go                 # NPU execution
    ├── engine_cgo.go                   # Cgo bindings
    ├── memory.go                       # Memory management
    ├── performance_monitor.go          # Metrics
    └── types.go                        # Public types

    internal/axera/cpp_bridge/          # C++ bridge
    ├── engine_controller.hpp           # Axera API wrapper
    ├── memory_manager.hpp              # NPU memory
    ├── executor.hpp                    # Layer executor
    └── CMakeLists.txt                  # Build config

    tests/axera/                        # Test suite
    ├── unit/                           # Unit tests
    ├── integration/                    # Integration tests
    └── hardware/                       # Hardware tests

    examples/axera/                     # Usage examples
    ├── basic.go                        # Simple inference
    ├── benchmarking.go                 # Performance measurement
    └── integration.go                  # Orchestrator integration

    cmd/axera_benchmark/                # Standalone benchmark tool
    └── main.go

------------------------------------------------------------------------

# # Getting Started (For Developers)

# ## Prerequisites

-   Go 1.21+ installed
-   CMake 3.20+ installed
-   Axera SDK available at `/home/codeai/ax-llm/build/msp_3.6.2/out/`
-   ARM64 cross-compiler (for x86 development)
-   Access to real Axera hardware (AX650 or AX620)

# ## Quick Start

``` bash
# 1. Review the architecture
cat docs/technical/axera/ARCHITECTURE.md

# 2. Review the API
cat docs/technical/axera/API_SPEC.md

# 3. Check the implementation roadmap
cat docs/technical/axera/IMPLEMENTATION.md

# 4. (Phase 1) Build the components
make axera-build-phase1

# 5. (Phase 1) Run tests
make test-axera-phase1

# 6. (Phase 1) Benchmark on hardware
./cmd/axera_benchmark/main.go --hardware-device
```

------------------------------------------------------------------------

# # Key Decision: Why DIY vs Proprietary Compiler?

# ## Proprietary Compiler Path ❌

-   ✗ Axera compiler is not publicly available
-   ✗ No community support or documentation
-   ✗ Requires proprietary .axmodel format (non-standard)
-   ✗ Limits deployment flexibility

# ## DIY Open Software Path ✅

-   [x] Axera Engine API is public and documented
-   [x] Runtime libraries (.so files) are available
-   [x] 40+ open-source examples in environment
-   [x] Hybrid CPU+NPU keeps standard GGUF format
-   [x] Community-friendly, sustainable approach
-   [x] Fallback to pure CPU always works

**Conclusion:** Use public APIs + existing open-source patterns. Build
our own bridge.

------------------------------------------------------------------------

# # Risk Management

# ## High-Risk Items & Mitigations

  ------------------------------------------------------------------------
  Risk              Impact                 Mitigation
  ----------------- ---------------------- -------------------------------
  NPU doesn't meet  Project fails          Profile early (Week 8),
  perf targets                             identify bottlenecks, adjust
                                           targets

  Hardware          Deployment blocked     Test on multiple Axera variants
  compatibility                            (Week 13)
  issues                                   

  Integration       Delays                 Start integration late (Week
  complexity                               11), prove CPU-only first

  Resource leaks    Production crash       Valgrind early + continuous
                                           testing
  ------------------------------------------------------------------------

# ## Gate Reviews (Go/No-Go Points)

-   **Week 2→3:** Architecture approved by stakeholders
-   **Week 4→5:** Phase 1 components working, tests passing
-   **Week 7→8:** End-to-end token generation working
-   **Week 11→12:** Throughput ≥ 2.8 tok/s achieved
-   **Week 14:** All validation tests pass → GA release

------------------------------------------------------------------------

# # Stakeholder Communication

# ## Weekly Standups (Tuesdays 10am)

15-min sync on: completed tasks, in-progress work, blockers

# ## Bi-Weekly Reviews (Thursdays 2pm)

Demo, architecture review, performance metrics, risk assessment

# ## Monthly Reports (First Monday)

Summary, metrics update, forecast, risk register review

------------------------------------------------------------------------

# # Code Quality Standards

All code follows Fluxibri standards from `.clinerules/`: - **Error
Handling:** `fmt.Errorf("context: %w", err)` pattern (Rule EH-001) -
**Interfaces:** Max 5 methods per interface (Rule IF-001) - **Testing:**
≥ 90% coverage, table-driven, parallel (Rule TS-001-003) -
**Configuration:** Viper-only, never `os.Getenv()` (Rule CF-001) -
**Logging:** Structured with context (Rule OB-001)

------------------------------------------------------------------------

# # How to Use This Documentation

# ## If you're a Project Lead:

1.  Read PROJECT_CHARTER.md → Understand governance
2.  Schedule kickoff → Distribute to team
3.  Weekly standups → Keep momentum

# ## If you're an Architect:

1.  Read ARCHITECTURE.md → Understand design
2.  Review IMPLEMENTATION.md → Understand phasing
3.  Week 1 → Approve build system design
4.  Week 2 → Gate review before Phase 1

# ## If you're a Developer:

1.  Read API_SPEC.md → Understand public interface
2.  Read IMPLEMENTATION.md → Understand your phase
3.  Read ARCHITECTURE.md → Understand internals
4.  Follow coding standards from `.clinerules/`
5.  Submit PRs with tests + documentation

# ## If you're DevOps:

1.  Review DEPLOYMENT.md (Week 12) → Understand deployment
2.  Review TROUBLESHOOTING.md (Week 12) → Common issues
3.  Week 3 → Help set up cross-compile environment
4.  Week 8 → Help set up performance monitoring
5.  Week 12 → Prepare production deployment

------------------------------------------------------------------------

# # Questions? Need Help?

# ## For Architecture Questions

→ See [ARCHITECTURE.md](ARCHITECTURE.md)

# ## For API Questions

→ See [API_SPEC.md](API_SPEC.md)

# ## For Implementation Questions

→ See [IMPLEMENTATION.md](IMPLEMENTATION.md)

# ## For Project Governance

→ See [PROJECT_CHARTER.md](PROJECT_CHARTER.md)

# ## For All Other Questions

→ File an issue with `[axera]` prefix

------------------------------------------------------------------------

# # Related Documents

**Outside this directory:** - `.clinerules/go-code-quality-standards.md`
--- Code quality requirements -
`.clinerules/go-code-quality-implementation-rules.md` --- Implementation
patterns - `README.md` (repo root) --- Fluxibri overview - `AGENTS.md`
(repo root) --- AI agent guidelines - `.github/copilot-instructions.md`
--- Editor hints for Copilot

**Within this directory:** - All four strategic documents (CHARTER,
ARCHITECTURE, API_SPEC, IMPLEMENTATION)

------------------------------------------------------------------------

# # Version History

  -----------------------------------------------------------------------
  Date              Version                    Changes
  ----------------- -------------------------- --------------------------
  2025-10-27        1.0                        Initial package: charter,
                                               architecture, API spec,
                                               implementation roadmap

  -----------------------------------------------------------------------

------------------------------------------------------------------------

**Last Updated:** 2025-10-27 **Status:** Phase 0 Planning (awaiting
stakeholder sign-offs) **Next Milestone:** Phase 0 complete → Phase 1
kickoff (Week 3)
