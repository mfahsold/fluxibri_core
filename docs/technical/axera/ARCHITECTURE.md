# Fluxibri-Axera: Technical Architecture

# # Architecture Overview

# ## Conceptual Model

    ┌─────────────────────────────────────────────────────────────────┐
    │                     Fluxibri Orchestrator                       │
    │  (Query routing, load balancing, context management)           │
    └────────────────────┬────────────────────────────────────────────┘
                         │
                         ├─ Backend: llm-d (HTTP)
                         └─ Backend: AxeraNPU (NEW) (wired to he llm-d infrence aswell)
                                │
            ┌───────────────────┴────────────────────┐
            │                                        │
       ┌────▼─────────┐                    ┌────────▼────┐
       │ AxeraNPUCore │                    │  CPUFallback│
       │ (C++/CGO)    │                    │ (llama.cpp) │
       └────┬─────────┘                    └────────┬────┘
            │                                      │
            ├─ GGUFLoader                          │
            ├─ EngineController (Axera API)       │
            ├─ LayerRouter                         │
            ├─ NPUMemoryManager                    │
            └─ PerformanceMonitor                  │

# ## Data Flow: Query → Response

        1. User Query (text prompt)
       │
        2. Fluxibri Orchestrator
       ├─ Route to AxeraNPU backend
       │
        3. AxeraNPU Backend Initialization
       ├─ Load GGUF (Mistral-7B)
       ├─ Parse layers
       ├─ Initialize Axera Engine
       ├─ Allocate NPU memory
       │
        4. Token Generation Loop
       │
       ├─ Token Embedding (CPU or NPU)
       │
       ├─ For each Transformer Layer:
       │  │
       │  ├─ Self-Attention
       │  │  ├─ Q,K,V projections → Layer Router
       │  │  │  ├─ Eligible for NPU? → NPUExecutor
       │  │  │  └─ CPU-only? → CPUExecutor
       │  │  │
       │  │  └─ Attention weights → CPU (control flow)
       │  │
       │  └─ FFN (Feed-Forward Network)
       │     ├─ Linear layers → NPU
       │     ├─ Activations → CPU
       │     └─ Linear layers → NPU
       │
       ├─ Logits head → CPU
       │
       ├─ Sampling (CPU)
       │
       └─ Repeat until EOS
       │
        5. Output response to Fluxibri
       │
        6. Response to user

    Performance Monitoring at each step:
      • Compute time (CPU vs NPU)
      • Memory usage (CPU vs NPU)
      • Throughput (tokens/sec)
      • Power consumption (if available)

------------------------------------------------------------------------

# # Component Design

# ## 1. AxeraNPUBackend (Go/Cgo wrapper)

**Purpose:** Main entry point, orchestrates all operations

``` go
// pkg/axera/backend.go

type AxeraNPUBackend struct {
    // Configuration
    ModelPath       string
    NPUThreads      int
    CPUThreads      int
    ContextSize     int

    // Core components
    ggufLoader      *GGUFLoader
    engineCtrl      *EngineController
    layerRouter     *LayerRouter
    memManager      *NPUMemoryManager
    perfMonitor     *PerformanceMonitor
    cpuExecutor     *CPUExecutor
    npuExecutor     *NPUExecutor

    // State
    currentModel    *LoadedModel
    sessionActive   bool
    mutex           sync.RWMutex
}

// Initialize backend and NPU
func (b *AxeraNPUBackend) Init() error
func (b *AxeraNPUBackend) LoadModel(path string) error
func (b *AxeraNPUBackend) GenerateTokens(ctx context.Context,
    prompt string, maxTokens int) (string, error)
func (b *AxeraNPUBackend) Benchmark() (*BenchmarkResult, error)
func (b *AxeraNPUBackend) Shutdown() error
```

# ## 2. GGUFLoader (Go)

**Purpose:** Parse GGUF format and extract metadata

``` go
// pkg/axera/gguf_loader.go

type GGUFLoader struct {
    file            *os.File
    header          GGUFHeader
    tensors         map[string]*Tensor
    metadata        map[string]interface{}
}

type Tensor struct {
    Name            string
    Shape           []uint32
    Type            DataType
    QuantType       QuantizationType
    FileOffset      int64
    Size            int64
}

func (l *GGUFLoader) Load(path string) (*GGUFModel, error)
func (l *GGUFLoader) ExtractLayer(name string) (*TensorData, error)
func (l *GGUFLoader) GetMetadata() map[string]interface{}
func (l *GGUFLoader) Close() error
```

# ## 3. EngineController (C++ via Cgo)

**Purpose:** Manages Axera Engine lifecycle and API calls

``` cpp
// internal/axera/c++_wrapper/engine_controller.hpp

class EngineController {
private:
    AX_ENGINE_HANDLE handle;
    AX_ENGINE_NPU_ATTR_T npu_attr;
    std::map<std::string, AX_ENGINE_IO_INFO_T> io_info;

public:
    // Lifecycle
    bool Init();
    bool LoadModel(const void* model_data, size_t size);
    bool CreateContext();
    bool Deinit();

    // Execution
    bool RunInference(AX_ENGINE_IO_T* input, AX_ENGINE_IO_T* output);

    // Info
    AX_ENGINE_IO_INFO_T* GetIOInfo(const std::string& name);
    uint32_t GetMemoryUsage();
};
```

**Cgo Bridge:**

``` go
// pkg/axera/engine_cgo.go

// #include "engine_controller.hpp"
// typedef struct { ... } EngineControllerCpp;
import "C"

type EngineController struct {
    cppObj *C.EngineControllerCpp
}

func (e *EngineController) Init() error {
    result := C.engine_init(e.cppObj)
    if result != 0 {
        return fmt.Errorf("engine init failed: %d", result)
    }
    return nil
}
```

# ## 4. LayerRouter (Go)

**Purpose:** Decide CPU vs NPU execution for each layer

``` go
// pkg/axera/layer_router.go

type LayerRouter struct {
    rules           map[string]ExecutionTarget
    profiling       *RoutingProfile
}

type ExecutionTarget int
const (
    ExecCPU    ExecutionTarget = 0
    ExecNPU    ExecutionTarget = 1
    ExecHybrid ExecutionTarget = 2 // Some ops CPU, some NPU
)

func (r *LayerRouter) RouteLayer(layer *TensorLayer) ExecutionTarget {
    // Decision tree:
    // 1. Is layer in NPU_ONLY list? → ExecNPU
    // 2. Is layer in CPU_ONLY list? → ExecCPU
    // 3. Is layer memory-heavy and compute-light? → ExecNPU
    // 4. Is layer control-heavy? → ExecCPU
    // 5. Default decision based on performance model
    return ExecCPU
}

func (r *LayerRouter) UpdateProfile(measurement *LayerMeasurement)
```

# ## 5. NPUMemoryManager (C++)

**Purpose:** Manage NPU memory allocations and transfers

``` cpp
class NPUMemoryManager {
private:
    std::map<std::string, NPUBuffer> buffers;
    size_t total_allocated;
    const size_t max_memory = 2048 * 1024 * 1024; // 2GB typical

public:
    NPUBuffer* Allocate(const std::string& name, size_t size);
    void Free(const std::string& name);

    // Data transfer
    void CopyToNPU(const std::string& name, const void* data);
    void CopyFromNPU(const std::string& name, void* data);

    // Query
    size_t GetTotalUsage();
    NPUBuffer* Get(const std::string& name);
};
```

# ## 6. CPUExecutor (Go + llama.cpp)

**Purpose:** Execute layers that can't/shouldn't run on NPU

``` go
// pkg/axera/cpu_executor.go

type CPUExecutor struct {
    llamaCpp        *llama.Context
    config          *ExecutorConfig
}

func (e *CPUExecutor) ExecuteLayer(layer *TensorLayer, input *Tensor) (*Tensor, error) {
    // For layers not suitable for NPU:
    // - Token embeddings
    // - Positional embeddings
    // - Control flow decisions
    // - Final logits/softmax
}

func (e *CPUExecutor) ExecuteAttention(q, k, v *Tensor) (*Tensor, error) {
    // Attention computation can be CPU or NPU depending on routing
}
```

# ## 7. NPUExecutor (C++)

**Purpose:** Execute layers on Axera NPU

``` cpp
class NPUExecutor {
private:
    EngineController& engine;
    NPUMemoryManager& mem_mgr;

public:
    // Execute tensor operation on NPU
    bool Execute(const std::string& layer_name,
                 const Tensor& input,
                 Tensor& output);

    // Batch execution
    bool ExecuteBatch(const std::vector<TensorOperation>& ops);
};
```

# ## 8. PerformanceMonitor (Go)

**Purpose:** Collect and report performance metrics

``` go
// pkg/axera/performance_monitor.go

type PerformanceMonitor struct {
    metrics         map[string]*LayerMetrics
    cpuUsage        *CPUMetrics
    npuUsage        *NPUMetrics
}

type LayerMetrics struct {
    LayerName       string
    ExecTime        time.Duration
    ExecTarget      ExecutionTarget
    Throughput      float64 // tokens/sec
    PowerEstimate   float64 // mW
}

func (m *PerformanceMonitor) RecordExecution(layer string, duration time.Duration, target ExecutionTarget)
func (m *PerformanceMonitor) GetReport() *PerformanceReport
```

------------------------------------------------------------------------

# # Execution Flow: Detailed

# ## Initialization Sequence

        1. AxeraNPUBackend.Init()
       ├─ EngineController.Init()
       │  └─ AX_ENGINE_Init(&npu_attr)
       ├─ Create GGUFLoader
       ├─ Create CPUExecutor (llama.cpp context)
       ├─ Create NPUMemoryManager
       ├─ Create LayerRouter
       ├─ Create PerformanceMonitor
       └─ return ready for model loading

        2. AxeraNPUBackend.LoadModel(path)
       ├─ GGUFLoader.Load(path)
       │  ├─ Parse GGUF header
       │  ├─ Read all tensor metadata
       │  └─ return TensorMap
       ├─ For each layer:
       │  ├─ Extract weights from GGUF
       │  ├─ LayerRouter.RouteLayer()
       │  ├─ If ExecNPU or ExecHybrid:
       │  │  └─ EngineController.LoadModel(weights)
       │  └─ If ExecCPU or ExecHybrid:
       │     └─ CPUExecutor.LoadLayer(weights)
       └─ ready for inference

# ## Token Generation Sequence

    For token N:

        1. Embedding Layer
       ├─ Route: LayerRouter.RouteLayer("embedding")
       ├─ If NPU: NPUExecutor.Execute()
       └─ If CPU: CPUExecutor.ExecuteEmbedding()
       └─ Output: [batch_size, seq_len, hidden_size]

        2. For each Transformer Layer (L=0..31 for Mistral-7B):

       a. Self-Attention
          ├─ Q = Route & Execute(W_q @ input)
          ├─ K = Route & Execute(W_k @ input)
          ├─ V = Route & Execute(W_v @ input)
          ├─ scores = (Q @ K^T) / sqrt(d) [CPU - control]
          ├─ weights = softmax(scores) [CPU - control]
          ├─ attn_out = weights @ V
          └─ attn_out = Route & Execute(W_o @ attn_out)

       b. Feed-Forward
          ├─ hidden = Route & Execute(W_1 @ attn_out)
          ├─ hidden = GELU(hidden) [CPU - activation]
          └─ output = Route & Execute(W_2 @ hidden)

       c. Layer Norm (CPU - simple operation)
          └─ output = LayerNorm(output + residual)

        3. Output Head
       ├─ logits = CPUExecutor.ExecuteHead(hidden)
       ├─ logits shape: [batch_size, vocab_size]
       │
        4. Sampling
       ├─ probs = softmax(logits / temperature)
       ├─ next_token = sample(probs)
       │
        5. Performance Recording
       └─ PerformanceMonitor.RecordToken(layer_metrics)

    Return next_token to Fluxibri

------------------------------------------------------------------------

# # API Specification

# ## Public Go Interface

``` go
// Backend interface for Fluxibri orchestrator integration
type Backend interface {
    // Lifecycle
    Init(ctx context.Context, config Config) error
    Shutdown(ctx context.Context) error

    // Inference
    GenerateTokens(ctx context.Context, req *GenerateRequest)
        (*GenerateResponse, error)

    // Management
    GetStatus() *BackendStatus
    GetMetrics() *BackendMetrics
}

// Configuration
type Config struct {
    ModelPath           string
    MaxContextLength    int
    BatchSize           int
    EnableNPU           bool
    FallbackToCPU       bool
    PerformanceTuning   TuningProfile
}

// Request/Response
type GenerateRequest struct {
    Prompt              string
    MaxTokens           int
    Temperature         float32
    TopP                float32
    StopSequences       []string
}

type GenerateResponse struct {
    Text                string
    Tokens              []int32
    Performance         PerformanceMetrics
}

// Metrics
type BackendMetrics struct {
    AverageLatency      time.Duration
    TokensPerSecond     float64
    NPUUtilization      float32 // 0-100%
    CPUUtilization      float32 // 0-100%
    MemoryUsage         MemoryBreakdown
}
```

------------------------------------------------------------------------

# # Fallback & Error Handling

# ## Fallback Hierarchy

    Preferred:  NPU Execution
        ├─ If NPU operation fails
        └─ Try: Hybrid (CPU+NPU)
            ├─ If hybrid fails
            └─ Try: CPU-only execution
                ├─ If CPU fails
                └─ Error: Unable to execute

    Always: CPU-only mode available

# ## Error Recovery

``` cpp
// In NPUExecutor::Execute()
bool result = AX_ENGINE_RunSync(handle, &io);

if (!result) {
    WARN("NPU execution failed, falling back to CPU");

    // Transfer data back to CPU
    mem_mgr.CopyFromNPU(layer, cpu_buffer);

    // Execute on CPU
    cpu_executor.ExecuteLayer(layer, cpu_buffer);

    // Continue
    return true;
}
```

------------------------------------------------------------------------

# # Performance Optimization Strategy

# ## Layer Routing Heuristics

    Decision: NPU vs CPU

    For each layer:
            1. Check layer type
         • MatMul, Conv, Attention → Likely NPU
         • Activation, Norm → Likely CPU
         • Embedding → Depends on size

            2. Check memory access pattern
         • Sequential reads → NPU good
         • Random access → CPU good

            3. Check data type
         • INT8 quantized → NPU excellent
         • FP16 → NPU good
         • FP32 → CPU often better (less overhead)

            4. Check NPU memory availability
         • Free > required? → NPU
         • Free < required? → CPU

            5. Check operation count
         • MACs > threshold? → NPU (amortizes overhead)
         • MACs < threshold? → CPU (lower latency)

    Final decision: Use profiling data if available

# ## Memory Optimization

    Goals:
    - Minimize PCIe/memory transfers
    - Reuse buffers where possible
    - Stream computation (don't wait for full layer)

    Strategy:
        1. Pre-allocate all buffers during model loading
        2. Double-buffer input/output for pipelining
        3. Use in-place operations where possible
        4. Stream attention heads in parallel

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests (Per Component)

    • GGUFLoader: Parse various GGUF versions
    • LayerRouter: Route decisions for different layer types
    • EngineController: API call sequencing
    • PerformanceMonitor: Metric collection accuracy

# ## Integration Tests

    • End-to-end: Load model → Generate token
    • Fallback: NPU failure → CPU recovery
    • Multi-layer: Full Mistral-7B inference
    • Performance: Throughput vs baseline

# ## Hardware Tests (On Device)

    • Real NPU execution
    • Power consumption
    • Thermal behavior
    • Edge cases (low memory, high load)

------------------------------------------------------------------------

# # Deployment Model

# ## Build Artifacts

        1. C++ Static Library: libaxera_bridge.a
        2. Go Package: github.com/fluxibri_core/pkg/axera
        3. Docker Image: fluxibri:axera-builder (cross-compile)
        4. Deployment Package: fluxibri-axera-v0.1.0.tar.gz

# ## Deployment Targets

        1. Development: Local cross-compile on x86-64
        2. Staging: QEMU simulation
        3. Production: Real Axera hardware (AX650, AX620)

------------------------------------------------------------------------

# # Success Metrics

  Metric           Target        Measurement
  ---------------- ------------- -----------------------
  Throughput       ≥ 3.0 tok/s   tokens/second
  Latency (TTFT)   ≤ 1000ms      time to first token
  Memory           \< 2GB        NPU memory
  CPU Usage        ≤ 30%         CPU utilization
  Fallback         100%          CPU fallback success
  Test Coverage    ≥ 90%         code coverage %
  Documentation    Complete      API+deployment guides
