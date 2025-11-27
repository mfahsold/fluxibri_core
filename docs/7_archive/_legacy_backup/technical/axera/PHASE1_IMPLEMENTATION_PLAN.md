# Phase 1: Foundation Implementation (Weeks 3-4)

**Objective:** Build core components with real inference validation at
each step

**Timeline:** Weeks 3-4 (10 working days) **Success Gate:** End-to-end
token generation working on real hardware

------------------------------------------------------------------------

# # Week 3: Component 1 & 2 (GGUFLoader + EngineController)

# ## Day 1-2: GGUFLoader (GGUF Parser)

**What:** Parse Mistral-7B GGUF file and extract tensor metadata
**Location:** `pkg/axera/gguf_loader.go` **Real Inference:** Load actual
model file, verify tensor count

# ### Tasks

1.  **Implement GGUF header parser** (2 hours)

    ``` go
    type GGUFHeader struct {
        MagicNumber   uint32          // "GGUF"
        Version       uint32          // 3
        TensorCount   uint64
        MetadataKVs   uint64
    }

    func (l *GGUFLoader) parseHeader() (*GGUFHeader, error)
    ```

2.  **Implement tensor metadata extraction** (2 hours)

    ``` go
    type Tensor struct {
        Name        string
        Shape       []uint32
        Type        DataType
        QuantType   QuantizationType
        FileOffset  int64
        Size        int64
    }

    func (l *GGUFLoader) extractTensors() (map[string]*Tensor, error)
    ```

3.  **Add validation and error handling** (1 hour)

    - Verify magic number
    - Check version compatibility
    - Validate tensor offsets

4.  **Unit tests (table-driven)** (1 hour)

    - Parse valid GGUF header
    - Extract all tensor metadata
    - Handle corrupt files gracefully

# ### Real Inference Validation

``` bash
# Test with real model
go run ./cmd/gguf_reader/main.go \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --show-tensors

# Expected output:
# ✅ GGUF Header parsed successfully
# ✅ Found 291 tensors
# ✅ Model size: 4.2 GB
# ✅ Token embedding tensors: embed_tokens.weight (32000x4096)
# ✅ Layer tensors: model.layers.0-31.* (32 transformer layers)
```

**Definition of Done:** - ✅ Parse Mistral-7B GGUF in \<100ms - ✅
Extract all 291 tensors correctly - ✅ Unit tests: ≥95% coverage - ✅
Real model loads without errors

------------------------------------------------------------------------

# ## Day 3-4: EngineController (Axera API Wrapper)

**What:** Wrap Axera Engine C++ API for Go via Cgo **Location:**
`internal/axera/cpp_bridge/engine_controller.hpp` +
`pkg/axera/engine_cgo.go` **Real Inference:** Initialize Axera Engine on
hardware

# ### C++ Implementation

1.  **Create wrapper around AX_ENGINE\_\* API** (2 hours)

    ``` cpp
    class EngineController {
    private:
        AX_ENGINE_HANDLE handle;
        AX_ENGINE_NPU_ATTR_T npu_attr;

    public:
        bool Init() {
            AX_ENGINE_Init(&npu_attr);
            return AX_ENGINE_CreateHandle(&handle) == 0;
        }

        bool LoadModel(const void* data, size_t size) {
            return AX_ENGINE_LoadModel(handle, data, size) == 0;
        }

        bool RunSync(AX_ENGINE_IO_T* input, AX_ENGINE_IO_T* output) {
            return AX_ENGINE_RunSync(handle, input, output) == 0;
        }

        bool Deinit() {
            AX_ENGINE_DestroyHandle(handle);
            AX_ENGINE_Deinit();
            return true;
        }
    };
    ```

2.  **Create Cgo Go bindings** (2 hours)

    ``` go
    // pkg/axera/engine_cgo.go

    // #cgo CFLAGS: -I${AXERA_SDK_PATH}/include
    // #cgo LDFLAGS: -L${AXERA_SDK_PATH}/lib -lax_engine -lax_sys
    // #include "engine_controller.hpp"
    import "C"

    type EngineController struct {
        cppObj *C.EngineControllerCpp
    }

    func (e *EngineController) Init() error {
        if C.engine_init(e.cppObj) != 0 {
            return fmt.Errorf("engine init failed: %w", err)
        }
        return nil
    }
    ```

3.  **Error handling with context** (1 hour)

    - Wrap all errors with `fmt.Errorf("context: %w", err)`
    - Add logging for init sequence

4.  **Integration tests** (1 hour)

    - Test on real hardware: Init → CreateHandle → Destroy

# ### Real Inference Validation

``` bash
# Test Axera Engine initialization
go run ./cmd/axera_engine_test/main.go

# Expected output:
# ✅ Axera Engine SDK detected at /home/codeai/ax-llm/build/msp_3.6.2/out
# ✅ EngineController.Init() successful
# ✅ NPU attributes: version=1.0, device_id=0
# ✅ Handle created: 0x12345678
# ✅ EngineController.Deinit() successful
```

**Definition of Done:** - ✅ EngineController compiles without errors -
✅ Init → CreateHandle → Destroy cycle works - ✅ No resource leaks
(checked with valgrind) - ✅ Real hardware test passes

------------------------------------------------------------------------

# ## Day 5: Integration Checkpoint

**Objective:** First real inference attempt with GGUF + Engine

# ### Tasks

1.  Combine GGUFLoader + EngineController
2.  Load model weights into memory
3.  Attempt single-token inference
4.  Log throughput and latency

# ### Real Inference Validation

``` bash
# First inference test
go run ./cmd/axera_single_token/main.go \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --prompt "Hello"

# Expected output (may be slow - just checking it runs):
# ✅ Model loaded: 4.2 GB GGUF
# ✅ Weights transferred to NPU: 2.1 GB
# ✅ Generated 1 token in 5.2s
# ✅ Token ID: 12345
# ✅ Throughput: 0.19 tok/s (just verification pass)
```

------------------------------------------------------------------------

# # Week 3-4: Component 3 (NPUMemoryManager)

**What:** Manage NPU memory allocations and data transfers **Location:**
`internal/axera/cpp_bridge/memory_manager.hpp` + `pkg/axera/memory.go`

# ## Implementation Priority: PARALLEL with EngineController

# ### C++ Memory Manager

1.  **Allocate/deallocate** (2 hours)

    ``` cpp
    class NPUMemoryManager {
    private:
        std::map<std::string, NPUBuffer> buffers;
        size_t total_allocated = 0;
        const size_t MAX_MEMORY = 2GB;

    public:
        NPUBuffer* Allocate(const std::string& name, size_t size) {
            if (total_allocated + size > MAX_MEMORY) {
                return nullptr; // OOM
            }
            // Allocate via AX_ENGINE_* API
            buffers[name] = {...};
            total_allocated += size;
            return &buffers[name];
        }

        void Free(const std::string& name) {
            if (buffers.find(name) != buffers.end()) {
                total_allocated -= buffers[name].size;
                buffers.erase(name);
            }
        }
    };
    ```

2.  **Data transfer** (1 hour)

    ``` cpp
    void CopyToNPU(const std::string& name, const void* data);
    void CopyFromNPU(const std::string& name, void* output);
    ```

3.  **Leak detection** (1 hour)

    - Track all allocations
    - Verify cleanup on error paths

# ### Real Inference Validation

``` bash
# Test memory management
go run ./cmd/axera_memory_test/main.go \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Expected output:
# ✅ Allocated 2.1 GB for model weights
# ✅ Allocated 0.8 GB for KV cache
# ✅ Total: 2.9 GB (within 2GB limit - will optimize layer-by-layer)
# ✅ All buffers freed on cleanup
# ✅ Valgrind: 0 bytes leaked
```

------------------------------------------------------------------------

# # Week 4: Component 4 (AxeraNPUBackend Skeleton)

**What:** Main backend struct wiring Phase 1 components **Location:**
`pkg/axera/backend.go`

# ## Tasks

1.  **Create Backend struct** (2 hours)

    ``` go
    type AxeraNPUBackend struct {
        ggufLoader      *GGUFLoader
        engineCtrl      *EngineController
        memManager      *NPUMemoryManager
        currentModel    *LoadedModel
        sessionActive   bool
        mutex           sync.RWMutex
    }
    ```

2.  **Implement Init() method** (2 hours)

    ``` go
    func (b *AxeraNPUBackend) Init(ctx context.Context, config *Config) error {
        // 1. Initialize Axera Engine
        if err := b.engineCtrl.Init(); err != nil {
            return fmt.Errorf("engine init: %w", err)
        }

        // 2. Load GGUF model
        model, err := b.ggufLoader.Load(config.ModelPath)
        if err != nil {
            return fmt.Errorf("load model: %w", err)
        }

        // 3. Allocate NPU memory
        // 4. Transfer weights to NPU

        b.currentModel = model
        b.sessionActive = true
        return nil
    }
    ```

3.  **Implement Shutdown() method** (1 hour)

    ``` go
    func (b *AxeraNPUBackend) Shutdown(ctx context.Context) error {
        // Cleanup in reverse order
        b.sessionActive = false
        return b.engineCtrl.Deinit()
    }
    ```

4.  **Implement GetStatus() method** (1 hour)

    ``` go
    func (b *AxeraNPUBackend) GetStatus() *BackendStatus {
        return &BackendStatus{
            State: BackendStateReady,
            ModelLoaded: b.currentModel != nil,
            NPUAvailable: true,
            UptimeSince: b.startTime,
        }
    }
    ```

5.  **Integration tests** (2 hours)

    - Full Init → GetStatus → Shutdown cycle
    - Test on real hardware

# ### Real Inference Validation

``` bash
# Full backend lifecycle test
go run ./cmd/axera_backend_test/main.go \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Expected output:
# ✅ Backend.Init() successful
# ✅ Model loaded: mistral-7b-instruct-v0.1.Q4_K_M
# ✅ NPU memory: 2.9 GB allocated
# ✅ GetStatus() returns Ready state
# ✅ Backend.Shutdown() successful
```

------------------------------------------------------------------------

# # Phase 1 Testing Strategy

# ## Unit Tests (Per Component)

``` bash
# GGUFLoader tests
go test ./pkg/axera -v -run TestGGUFLoader -cover
# Expected: ≥95% coverage, <1s total

# EngineController tests (Cgo)
go test ./pkg/axera -v -run TestEngineController -cover
# Expected: ≥95% coverage, runs on hardware

# NPUMemoryManager tests
go test ./pkg/axera -v -run TestMemoryManager -cover
# Expected: ≥95% coverage, Valgrind clean

# Backend tests
go test ./pkg/axera -v -run TestBackend -cover
# Expected: ≥95% coverage, hardware integration
```

# ## Integration Tests

``` bash
# End-to-end Phase 1 verification
go test ./tests/axera -v -run Phase1 -cover
# Expected: All tests pass on hardware
```

# ## Real Inference Validation (After Each Component)

``` bash
# Day 2: GGUF parsing
./fluxibri axera info --model path/to/model.gguf

# Day 4: Engine initialization
./fluxibri axera health --check-npu

# Day 5: First token generation
./fluxibri axera prompt --model path/to/model.gguf "Hello"

# Week 4: Full backend test
./fluxibri axera benchmark --model path/to/model.gguf --tokens 50
```

------------------------------------------------------------------------

# # Success Criteria (Phase 1 End)

# ## Performance Targets

-   ✅ GGUF parsing: \<100ms for Mistral-7B
-   ✅ Engine init: \<1 second
-   ✅ First token latency: \<5 seconds (cold start acceptable)
-   ✅ Memory overhead: \<10% (2GB model + 200MB overhead)

# ## Quality Targets

-   ✅ Unit test coverage: ≥95% per component
-   ✅ Integration tests: 100% pass rate
-   ✅ Resource leaks: 0 detected (Valgrind clean)
-   ✅ Error handling: All paths tested

# ## Real Inference Validation

-   ✅ Model loads to hardware
-   ✅ GGUF weights correctly parsed
-   ✅ Axera Engine API responds correctly
-   ✅ Memory allocations work end-to-end
-   ✅ Can generate at least 1 token

------------------------------------------------------------------------

# # Low-Hanging Fruits (Quick Wins)

# ## Week 3 Day 1-2: GGUF Reader CLI Tool

``` bash
# New tool: cmd/axera_gguf_info/main.go
# Show: tensor count, sizes, model size, layer structure

./fluxibri axera gguf-info mistral-7b.gguf
# Output:
# Model: Mistral-7B-Instruct-v0.1.Q4_K_M
# Size: 4.2 GB (INT4 quantized)
# Tensors: 291
# Layers: 32
# Embeddings: 32000 vocab, 4096 hidden
```

**Time:** 1-2 hours **Value:** Immediate feedback on model parsing

# ## Week 3 Day 3: Health Check Endpoint

``` bash
# New tool: cmd/axera_health_check/main.go
# Verify: SDK present, Engine accessible, NPU responsive

./fluxibri axera health
# Output:
# ✅ Axera SDK: /home/codeai/ax-llm/build/msp_3.6.2/out
# ✅ Engine libraries: libax_engine.so
# ✅ Engine init: SUCCESS
# ✅ NPU responsive: YES
# ✅ Ready for inference
```

**Time:** 1 hour **Value:** Confirm hardware setup before starting
inference

# ## Week 3 Day 5: Benchmark Utility

``` bash
# New tool: cmd/axera_benchmark/main.go
# Measure: token latency, throughput, memory usage

./fluxibri axera benchmark \
  --model mistral-7b.gguf \
  --tokens 10 \
  --measure

# Output:
# First token: 4.2s
# Avg token: 0.8s
# Throughput: 1.25 tok/s
# Memory: 2.9 GB
```

**Time:** 2 hours **Value:** Performance baseline established

------------------------------------------------------------------------

# # File Structure (Phase 1)

    Phase 1 Code:
    ├── pkg/axera/
    │   ├── gguf_loader.go              (NEW - 400 lines)
    │   ├── gguf_loader_test.go         (NEW - 300 lines)
    │   ├── engine_cgo.go               (NEW - 200 lines)
    │   ├── engine_cgo_test.go          (NEW - 200 lines)
    │   ├── memory.go                   (NEW - 300 lines)
    │   ├── memory_test.go              (NEW - 200 lines)
    │   ├── backend.go                  (NEW - 400 lines)
    │   ├── backend_test.go             (NEW - 300 lines)
    │   ├── types.go                    (NEW - 200 lines)
    │   └── config.go                   (NEW - 100 lines)
    │
    ├── internal/axera/cpp_bridge/
    │   ├── engine_controller.hpp       (NEW - 200 lines C++)
    │   ├── engine_controller.cpp       (NEW - 300 lines C++)
    │   ├── memory_manager.hpp          (NEW - 250 lines C++)
    │   ├── memory_manager.cpp          (NEW - 400 lines C++)
    │   ├── CMakeLists.txt              (NEW - 50 lines)
    │   └── build_llama_bridge.sh       (NEW - 100 lines)
    │
    ├── cmd/
    │   ├── axera_gguf_info/
    │   │   └── main.go                 (NEW - 150 lines)
    │   ├── axera_health_check/
    │   │   └── main.go                 (NEW - 150 lines)
    │   └── axera_benchmark/
    │       └── main.go                 (NEW - 300 lines)
    │
    └── tests/axera/
        ├── phase1_test.go              (NEW - 500 lines)
        ├── testdata/
        │   └── small_model.gguf        (TEST FIXTURE)
        └── fixtures.go                 (NEW - 100 lines)

    Total Phase 1 Code: ~6,000 lines

------------------------------------------------------------------------

# # Week 3-4 Schedule (Actual Dates Oct 28 - Nov 10)

  ---------------------------------------------------------------------------
  Week        Mon       Tue       Wed       Thu       Fri       Tasks
  ----------- --------- --------- --------- --------- --------- -------------
  **W3**      28        29        30        31        1         GGUF parser
                                                                (Mon-Tue),
                                                                Engine
                                                                wrapper
                                                                (Wed-Thu),
                                                                Checkpoint
                                                                (Fri)

  **W4**      4         5         6         7         8         Memory mgr
                                                                (Mon-Tue),
                                                                Backend
                                                                skeleton
                                                                (Wed-Thu),
                                                                Tests (Fri)
  ---------------------------------------------------------------------------

------------------------------------------------------------------------

# # Immediate Actions (Today - Oct 27)

# ## ✅ To-Do

1.  **Create `pkg/axera/types.go`** with core type definitions
    - `GGUFHeader`, `Tensor`, `DataType`, `QuantizationType`
    - `EngineHandle`, `NPUBuffer`
    - `Backend`, `BackendConfig`, `BackendStatus`
2.  **Create `internal/axera/cpp_bridge/CMakeLists.txt`**
    - Link Axera libraries
    - Add Cgo bindings support
    - Cross-compile for ARM64
3.  **Create `cmd/axera_gguf_info/main.go`** (quick start)
    - Parse GGUF header only
    - Show model metadata
    - Run end-of-day today for validation
4.  **Update `.github/copilot-instructions.md`**
    - Document Axera Phase 1 implementation approach
    - Reference PROJECT_CHARTER.md and IMPLEMENTATION.md

------------------------------------------------------------------------

# # Success Metrics (Phase 1 Gate)

    ✅ GGUFLoader working: Parse Mistral-7B in <100ms
    ✅ EngineController working: Init→Handle→Deinit cycle
    ✅ NPUMemoryManager working: Allocate/free without leaks
    ✅ Backend skeleton working: Full lifecycle functional
    ✅ Real inference: Generate at least 1 token on hardware
    ✅ Test coverage: ≥95% per component
    ✅ Documentation: API, examples, troubleshooting updated
    ✅ Ready for Phase 2: Token generation loop

**Phase 1 Complete When:** All success metrics achieved + hardware
validation + team review approved

------------------------------------------------------------------------

# # Next Phase (Phase 2 Preview)

Once Phase 1 complete, Phase 2 builds: - LayerRouter (decide CPU vs
NPU) - CPUExecutor (llama.cpp integration) - NPUExecutor (actual layer
inference) - Token generation loop

Expected Phase 2 result: **End-to-end token generation** (1-50 tokens)
