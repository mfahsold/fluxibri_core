# Phase 1: Backend Interface & Detection - Implementation Checklist

**Timeline:** \~1-2 days (starting 2025-10-28) **Owner:** Fluxibri Core
Team **Target:** Functional backend abstraction with device detection

------------------------------------------------------------------------

# # ✓ Completed (Today 2025-10-27)

-   [x] Research AXERA-TECH SDK, ax-llm codebase, ONNX format
-   [x] Design hybrid architecture with circuit breaker pattern
-   [x] Create comprehensive deployment guide
    (`Fluxibri_Axera_Hybrid_Worker.md`)
-   [x] Implement `pkg/worker/backends/interface.go` - Core backend
    interface definition
    - `InferenceBackend` interface with 8 methods
    - `GenerateParams`, `TokenResult`, `GenerateResult` structs
    - `HealthStatus`, `BackendCapabilities`, `BackendMetrics` types
    - `CircuitBreakerState` enum
-   [x] Implement `pkg/worker/backends/detector.go` - Device detection
    logic
    - `DeviceDetector` for CPU/NPU/GPU discovery
    - `DetectionResult` with hardware inventory
    - `AxeraDeviceInfo` for NPU device tracking
    - Integration with lspci, device files, AXCL library
-   [x] Implement `pkg/worker/backends/selector.go` - Backend
    orchestration
    - `CircuitBreaker` pattern for fault tolerance
    - `BackendSelector` with priority routing
    - Fallback chain management
    - Health check orchestration
-   [x] Implement `pkg/worker/backends/axera_npu.go` - AX8850 backend
    (skeleton with mocks)
    - `AxeraNPUBackend` struct
    - Complete interface implementation
    - Placeholder for C++ cgo integration
    - Mock inference for testing
-   [x] Implement `pkg/worker/backends/llamacpp_fallback.go` - llama.cpp
    backend (complete HTTP wrapper)
    - `LlamaCppFallbackBackend` struct
    - Full HTTP client implementation
    - Subprocess lifecycle management
    - Streaming support
-   [x] Create deployment script
    (`scripts/deploy/setup_hybrid_worker.sh`)
    - Environment detection
    - NPU availability check
    - Configuration file generation

------------------------------------------------------------------------

# # 📝 TODO: Code Quality & Testing (Today/Tomorrow)

# ## Unit Tests

-   [ ] `tests/worker_backends_interface_test.go`
    - Test `InferenceBackend` interface compliance
    - Verify all backends implement required methods
    - Test parameter marshaling/unmarshaling
-   [ ] `tests/detector_test.go`
    - Test CPU core detection
    - Test system memory parsing
    - Test Axera NPU detection (mock lspci output)
    - Test llama.cpp binary detection
    - Test Vulkan/OpenCL availability checks
-   [ ] `tests/selector_test.go`
    - Test circuit breaker state transitions (Closed → Open →
        HalfOpen)
    - Test backend priority ordering
    - Test fallback chain execution
    - Test health check scheduling
    - Test metrics accumulation
-   [ ] `tests/axera_npu_test.go`
    - Test AX8850 backend initialization
    - Test completion request/response mocking
    - Test streaming token generation
    - Test health check with mock device memory
-   [ ] `tests/llamacpp_fallback_test.go`
    - Test HTTP server startup/shutdown
    - Test health check polling
    - Test completion request formatting
    - Test streaming response parsing
    - Test error handling (connection refused, timeouts)

# ## Integration Tests

-   [ ] `tests/worker_hybrid_integration_test.go`
    - Test simultaneous initialization of both backends
    - Test fallback when primary fails
    - Test circuit breaker preventing flapping
    - Test health check recovery
    - Test metrics aggregation across backends

# ## Benchmarks

-   [ ] `tests/backend_detection_bench_test.go`
    - Benchmark device detection (should be \<100ms)
    - Benchmark health check overhead
-   [ ] `tests/selector_bench_test.go`
    - Benchmark backend selection logic (\<1ms)
    - Benchmark circuit breaker decision making

------------------------------------------------------------------------

# # 🔧 Fix Required: Code Issues

# ## Import Issues (in detector.go)

-   [ ] Add missing import: `"runtime"` for `runtime.NumCPU()`
-   [ ] Test compilation with: `go build ./pkg/worker/backends`

# ## String Helper Functions (in selector.go)

-   [ ] Replace placeholder `trim()` and `split()` with
    `strings.TrimSpace()` and `strings.Split()`
-   [ ] Add import: `"strings"`

# ## HTTP Configuration (in llamacpp_fallback.go)

-   [ ] Fix `serverAddr` initialization (currently reads port as full
    URL)
-   [ ] Should be:
    `fmt.Sprintf("http://localhost:%s", config.GetStringWithDefault("LLAMACPP_HTTP_PORT", "8126"))`

------------------------------------------------------------------------

# # 📦 Build & Compilation

# ## Check Go Module Dependencies

``` bash
cd /home/codeai/fluxibri_core
go mod tidy
go mod verify
```

# ## Build Backend Package

``` bash
go build -v ./pkg/worker/backends
```

# ## Run All Tests

``` bash
go test -v ./pkg/worker/backends ./tests
```

# ## Check Coverage

``` bash
go test -cover ./pkg/worker/backends
# Target: >80% coverage
```

------------------------------------------------------------------------

# # 🚀 Integration Readiness

# ## Configuration Files

-   [x] `.env.example` has hybrid worker settings (verify in root .env)
-   [ ] `.env.local` generated by `setup_hybrid_worker.sh` script
-   [ ] Document environment variable hierarchy in README

# ## Model Preparation

-   [ ] `/models/axera/` directory ready for ONNX models
-   [ ] `/models/llama/` directory ready for GGUF models
-   [ ] Document model download URLs and quantization recommendations

# ## Hardware Setup (Raspberry Pi 5)

-   [ ] Axera AX8850 PCIe card detected (`lspci | grep 1ab0`)
-   [ ] AXCL SDK installed (`ls /opt/axcl/lib/libaxcl.so`)
-   [ ] llama.cpp binary available or can be built

------------------------------------------------------------------------

# # 📋 Verification Checklist

# ## Code Compilation

``` bash
# Should compile without errors
go build ./pkg/worker/backends

# Should pass lint
golangci-lint run ./pkg/worker/backends

# Should pass go vet
go vet ./pkg/worker/backends
```

# ## Unit Test Execution

``` bash
# All tests must pass
go test -v ./pkg/worker/backends ./tests

# No data races
go test -race ./pkg/worker/backends ./tests

# Coverage report
go test -cover ./pkg/worker/backends
```

# ## Detector Output

``` bash
# Run detector test to verify device detection works
go test -v ./pkg/worker/backends -run TestDetector

# Expected output:
# - CPU cores: N
# - System Memory: XXXMB available
# - Axera NPU: Available/Not available
# - llama.cpp: Available/Not available
```

# ## Backend Registration

``` bash
# Backend selector initialization test
go test -v ./pkg/worker/backends -run TestBackendSelector

# Expected output:
# - Backends registered successfully
# - Priority order: axera,llamacpp
# - Circuit breaker initialized
```

------------------------------------------------------------------------

# # 🎯 Success Criteria

# ## Must Have ✓

1.  All backend interfaces compile without errors
2.  Device detector correctly identifies available hardware
3.  Backend selector maintains fallback chain ordering
4.  Circuit breaker prevents cascade failures
5.  Unit tests pass with \>80% coverage
6.  No Go lint errors (golangci-lint)
7.  No race conditions (go test -race)

# ## Nice to Have

1.  Benchmark suite shows \<1ms backend selection
2.  Integration tests verify both backends work together
3.  Documentation includes API examples
4.  Performance metrics show expected TTFT differences (NPU 300-400ms vs
    CPU 1500-2000ms)

------------------------------------------------------------------------

# # 📅 Schedule (Next 2 Days)

# ## Day 1 (2025-10-28): Code Quality & Testing

-   Morning: Fix compilation issues (imports, helpers)
-   Afternoon: Write unit tests (detector, selector, backends)
-   Evening: Run test suite, achieve \>80% coverage

# ## Day 2 (2025-10-29): Integration & Verification

-   Morning: Write integration tests
-   Afternoon: Verify device detection on actual Raspberry Pi 5
-   Evening: Document findings, prepare Phase 2 (AX8850 cgo wrapper)

------------------------------------------------------------------------

# # 📞 Blockers & Dependencies

  -----------------------------------------------------------------------
  Blocker           Status          Impact          Mitigation
  ----------------- --------------- --------------- ---------------------
  AXCL SDK          Pending         Needed for NPU  Can mock until SDK
  Installation                      detection       available

  llama.cpp HTTP    Pending         Needed for      Use existing
  Build                             fallback        llama-server binary
                                                    if available

  ONNX Model Format Pending         Needed for      Use placeholder
                                    AX8850 models   models for testing

  Go Runtime        ⚠️ Missing      Compilation     Add `"runtime"`
  Imports                                           import to detector.go
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # 📚 References

-   **Backend Interface Spec:** `pkg/worker/backends/interface.go:26-45`
    (InferenceBackend interface)
-   **Circuit Breaker Pattern:** `pkg/worker/backends/selector.go:1-60`
    (CircuitBreaker implementation)
-   **Device Detection:** `pkg/worker/backends/detector.go:90-180`
    (detectAxeraNPU function)
-   **Deployment Guide:**
    `docs/how-to/deploy/Fluxibri_Axera_Hybrid_Worker.md` (full
    architecture)

------------------------------------------------------------------------

# # ✅ Sign-Off

-   [ ] All code compiles without errors
-   [ ] Test coverage \>80%
-   [ ] No lint violations
-   [ ] Integration tests pass
-   [ ] Documentation updated
-   [ ] Ready for Phase 2 (C++ cgo wrapper development)

**Last Updated:** 2025-10-27 **Status:** Ready for implementation **Next
Phase:** Phase 2 - AX8850 NPU Backend Implementation (weeks 1-2)
