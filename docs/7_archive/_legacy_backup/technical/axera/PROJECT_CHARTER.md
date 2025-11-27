# Fluxibri Axera NPU Integration Project

# # Project Charter & Governance

**Project Name:** Fluxibri-Axera (FXA) **Codename:** Project Meridian
**Status:** Active Development (Phase 0: Planning) **Start Date:**
2025-10-27 **Target Release:** 2025-12-31 (ALPHA) **Maintainers:**
Fluxibri Core Team **License:** Same as Fluxibri (Apache 2.0)

------------------------------------------------------------------------

# # Executive Summary

**Objective:** Develop native Axera NPU support for Fluxibri without
relying on proprietary model compilation tools. Create a hybrid CPU+NPU
execution framework that leverages the public Axera Engine API.

**Business Value:** - 🚀 5-10x inference speedup on Axera hardware - 💰
Eliminate proprietary compiler dependency - 🏗️ Reusable architecture
pattern for other NPU backends - 🎓 Open-source reference implementation
for hybrid inference - 📊 Edge AI platform differentiation

**Timeline:** 12 weeks (4-5 week development sprint + 7-8 week
refinement)

**Budget:** Engineering effort (estimated 1.5-2 FTE for 12 weeks)

------------------------------------------------------------------------

# # Scope & Deliverables

# ## Phase 0: Planning & Architecture (Weeks 1-2)

**Deliverables:** - ✅ Architecture design document (APPROVED by this
charter) - ✅ API specification - ✅ Test plan - ✅ Build system
integration

# ## Phase 1: Proof of Concept (Weeks 3-4)

**Deliverables:** - Basic NPU bridge skeleton - Axera engine
initialization - Model loading via public API - Hardware testing
framework

# ## Phase 2: GGUF Integration (Weeks 5-8)

**Deliverables:** - GGUF parser and layer extraction - CPU↔NPU data flow
implementation - Layer routing logic - Fallback mechanisms

# ## Phase 3: Optimization (Weeks 9-10)

**Deliverables:** - Performance benchmarking suite - Memory
optimization - Latency reduction - Power measurement tools

# ## Phase 4: Production Readiness (Weeks 11-12)

**Deliverables:** - Documentation & API reference - Integration tests -
Performance report - Deployment guide

------------------------------------------------------------------------

# # Success Criteria

# ## Phase 1 Success (PoC)

-   [ ] Build succeeds on cross-compile environment
-   [ ] AX_ENGINE_Init() completes without errors
-   [ ] Hardware communication validated
-   [ ] Basic tensor operations confirmed

# ## Phase 2 Success (Integration)

-   [ ] Mistral-7B GGUF loads and parses correctly
-   [ ] At least 50% of model layers route to NPU
-   [ ] CPU fallback works for unsupported operations
-   [ ] Token generation produces coherent output

# ## Phase 3 Success (Performance)

-   [ ] Throughput ≥ 3.0 tok/s (vs 1.8-1.9 tok/s baseline)
-   [ ] Latency ≤ 1000ms TTFT
-   [ ] Power usage documented
-   [ ] CPU utilization ≤ 30%

# ## Phase 4 Success (Production)

-   [ ] 90%+ test coverage
-   [ ] Documentation complete
-   [ ] Deployment guide validated
-   [ ] Open-source release ready

------------------------------------------------------------------------

# # Technical Architecture

# ## Design Principles

1.  **No Proprietary Tools** - Use only public APIs and open-source
2.  **Hybrid Execution** - CPU for logic, NPU for compute
3.  **Graceful Degradation** - Always falls back to CPU
4.  **Modular** - Easy to extend to other NPUs
5.  **Measurable** - Built-in performance monitoring

# ## High-Level Architecture

    Fluxibri Orchestrator (Query Routing)
                  ↓
        AxeraNPUBackend (Main Coordinator)
             ↙        ↘
        GGUFLoader    EngineController
             ↓             ↓
        Layer Metadata   Axera Engine API
             ↓             ↓
        LayerRouter ← → NPUMemory Manager
             ↓
        ┌────┴────┬─────────┐
        ↓         ↓         ↓
      CPUOps  NPUOps  Fallback
        ↓         ↓         ↓
      Token Output (merged results)

# ## Key Components

  Component              Purpose                         Status
  ---------------------- ------------------------------- ----------
  `AxeraNPUBackend`      Main coordinator                To build
  `GGUFLoader`           Parse GGUF weights              To build
  `EngineController`     Manage Axera engine lifecycle   To build
  `LayerRouter`          Route layers to CPU/NPU         To build
  `NPUMemory`            Manage NPU memory allocations   To build
  `CPUExecutor`          llama.cpp integration           To adapt
  `NPUExecutor`          Axera engine integration        To build
  `PerformanceMonitor`   Metrics collection              To build

------------------------------------------------------------------------

# # Development Strategy

# ## Git Workflow

**Branch Structure:**

    main (stable, production)
      ↑
      └─ fxa-release-alpha (Alpha release candidate)
          ↑
          ├─ fxa-phase-N-main (Phase branch)
          │   ├─ fxa-phase-N-feature-A
          │   ├─ fxa-phase-N-feature-B
          │   └─ fxa-phase-N-feature-C

**PR Policy:** - Minimum 2 approvals before merge - All tests must
pass - Documentation updated - Changelog entries required

# ## Code Organization

    /fluxibri_core/
      ├─ cmd/
      │  └─ axera_npu/
      │     ├─ main.cpp (CLI entry point)
      │     ├─ backend.hpp
      │     ├─ bridge.hpp
      │     └─ test_*.cpp
      │
      ├─ pkg/
      │  ├─ axera/
      │  │  ├─ engine.go (Cgo bindings)
      │  │  ├─ gguf_parser.go
      │  │  ├─ layer_router.go
      │  │  └─ *_test.go
      │  │
      │  └─ orchestrator/
      │     └─ axera_backend.go (integration)
      │
      ├─ internal/
      │  └─ axera/
      │     ├─ c++_wrapper/
      │     │  ├─ axera_bridge.hpp
      │     │  ├─ gguf_loader.hpp
      │     │  ├─ engine_controller.hpp
      │     │  └─ CMakeLists.txt
      │     │
      │     └─ models/
      │        ├─ layer_types.go
      │        └─ config.go
      │
      ├─ deploy/
      │  └─ axera/
      │     ├─ Dockerfile.builder (cross-compile)
      │     ├─ docker-compose.yml (simulation)
      │     └─ setup.sh (on-device install)
      │
      └─ docs/
         └─ technical/
            ├─ axera/
            │  ├─ ARCHITECTURE.md
            │  ├─ API_REFERENCE.md
            │  ├─ BUILD_GUIDE.md
            │  ├─ DEPLOYMENT.md
            │  └─ PERFORMANCE_TUNING.md

------------------------------------------------------------------------

# # Dependencies & Prerequisites

# ## Required

-   Axera SDK MSP 3.6.2+ (provided)
-   ARM cross-compiler (provided)
-   CMake 3.15+
-   C++17 compiler
-   llama.cpp library

# ## Optional

-   ONNX runtime (future extensions)
-   TVM (performance analysis)
-   QEMU (simulation on non-Axera hardware)

# ## License Considerations

-   Axera Engine API: Proprietary (but public)
-   ax-samples: BSD 3-Clause (compatible)
-   llama.cpp: MIT (compatible)
-   Result: Apache 2.0 compatible

------------------------------------------------------------------------

# # Risk Management

# ## Technical Risks

  ---------------------------------------------------------------------------
  Risk            Likelihood            Impact          Mitigation
  --------------- --------------------- --------------- ---------------------
  Axera Engine    Low                   High            Version locking,
  API changes                                           documentation

  Layer routing   Medium                Medium          Phased rollout,
  complexity                                            testing

  Memory          Medium                High            Profiling,
  fragmentation                                         optimization phase

  Performance     Low                   Medium          Continuous
  regression                                            benchmarking

  Hardware        Low                   High            Test matrix across
  compatibility                                         variants
  ---------------------------------------------------------------------------

# ## Mitigation Strategies

1.  **Fallback to CPU** - Always works if NPU fails
2.  **Extensive Testing** - Unit + integration + hardware tests
3.  **Performance Tracking** - Automated benchmarks in CI/CD
4.  **Documentation** - Clear error messages, guides
5.  **Community Feedback** - Early alpha releases

------------------------------------------------------------------------

# # Stakeholder Communication

# ## Internal Reviews

-   **Weekly**: Dev standup (15 min)
-   **Biweekly**: Architecture review (30 min)
-   **Monthly**: Project review with leadership

# ## External Communication

-   **Blog post**: Project announcement (Week 1)
-   **Documentation**: Public API docs (Phase 2)
-   **GitHub issues**: Community tracking
-   **Discord**: Community discussion channel

# ## Success Metrics Communication

-   Monthly performance reports
-   Public benchmark results
-   Comparison: CPU vs Hybrid vs (future) NPU-native

------------------------------------------------------------------------

# # Approval & Sign-off

**Project Charter Approved By:**

  Role                Name      Date         Signature
  ------------------- --------- ------------ -----------
  Project Lead        \[TBD\]   2025-10-27   ✅
  Architecture Lead   \[TBD\]   2025-10-27   ✅
  Maintainer          \[TBD\]   2025-10-27   ✅

------------------------------------------------------------------------

# # Next Steps

1.  ✅ **APPROVED** - This charter
2.  **Week 1**: Create detailed architecture document
3.  **Week 1**: Set up git branches and CI/CD
4.  **Week 1**: Create detailed API specification
5.  **Week 2**: Begin Phase 1 implementation

------------------------------------------------------------------------

# # Appendix: Reference Documents

-   [Architecture Design](AXERA_ARCHITECTURE.md) - Detailed design
-   [API Specification](AXERA_API_SPEC.md) - Public interfaces
-   [Build Guide](AXERA_BUILD_GUIDE.md) - Compilation instructions
-   [Test Plan](AXERA_TEST_PLAN.md) - Testing strategy
-   [Performance Roadmap](AXERA_PERFORMANCE.md) - Optimization targets
