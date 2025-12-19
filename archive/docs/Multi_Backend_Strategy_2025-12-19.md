---
title: "Multi Backend Strategy (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# Multi-Backend Inference Strategy for Fluxibri

# # Executive Summary

This document defines Fluxibri's strategy for integrating multiple
inference backends to optimize latency, throughput, energy consumption,
and hardware utilization. No single backend is optimal for all
scenarios---research shows that vLLM, TensorRT-LLM, DeepSpeed, SGLang,
PowerInfer, Tokasaurus, and Bitnet.cpp each excel in different
workloads.

**Key Principle**: The orchestrator selects the optimal backend
dynamically based on query complexity, hardware availability, energy
budget, and task requirements (structured output, voice latency, air-gap
constraints).

# # Phase 1 Update (October 2025): ollama and Ollama Adapters

-   ollama and Ollama join the supported backend roster as part of the
    sustainability pivot described in
    `docs/4_explanation/architecture/Energy_Aware_Open_Source_Integration.md`.
-   ollama now ships as the default backend
    (`FLUXIBRI_BACKEND=ollama`) for base deployments, with Ollama
    available via explicit overrides. The legacy llama.cpp adapters are
    deprecated and removed from the active registry.
-   Both adapters reuse the shared capability descriptor format so the
    backend selector can compare latency, energy cost, and feature flags
    without bespoke logic.
-   Energy-aware routing now considers Victron-derived
    GREEN/NEUTRAL/BROWN modes; ollama can run in CPU-only environments
    while Ollama provides macOS-friendly developer operations.
-   Backend registry examples are updated to include `ollama_cpu`,
    `ollama_gpu_vulkan`, and `ollama_macos` entries, each with explicit
    energy-per-token metrics that inform scheduling decisions.
-   Integration tests spin up real containers via Docker Compose
    profiles (`ollama`, `ollama`) and validate streaming compatibility,
    respecting the table-driven testing mandate in `.clinerules`.

# # Research Foundation

# ## Performance Benchmarks

1.  **Energy Efficiency Study** ([HotCarbon
    2024](https://hotcarbon.org))
    - No single engine dominates in all phases (prefill vs decode)
    - Energy efficiency increases with higher throughput but decreases
        with multi-GPU parallelism
    - Smaller models or MoE architectures reduce power consumption at
        comparable quality
2.  **FlashInfer** ([arXiv](https://arxiv.org))
    - Block-sparse attention formats with JIT compilation
    - Reduces inter-token latency by 29-69%
    - Increases parallel generation throughput by 13-17%
    - Integrated into vLLM and SGLang
3.  **SGLang** ([arXiv](https://arxiv.org), [Blog](https://wentao.site))
    - RadixAttention: KV-cache reuse via radix tree
    - Compressed FSM for structured decoding
    - 6.4× throughput improvement, 3.7× latency reduction
    - Hierarchical LRU cache for KV entries
4.  **PowerInfer** ([arXiv](https://arxiv.org))
    - Hybrid CPU-GPU strategy: "hot" neurons on GPU, "cold" on CPU
    - 11.69× speedup vs llama.cpp on consumer hardware
    - RTX 4090 achieves \~82% of A100 performance
5.  **Tokasaurus**
    ([Stanford](https://scalingintelligence.stanford.edu))
    - Dynamic prefix detection and sharing
    - Asynchronous tensor parallelism across GPUs
    - 2-3× throughput vs vLLM/SGLang
    - Minimal CPU overhead for small models
6.  **Bitnet.cpp** ([ACL Anthology](https://aclanthology.org))
    - Ternary 1-bit model engine (mpGEMM with Ternary LUT)
    - 6.25× speedup vs full-precision baseline
    - CPU-only, limited to Microsoft Bitnet models

# # Architecture Overview

    ┌─────────────────────────────────────────────────────────────┐
    │                      Orchestrator                           │
    │  ┌─────────────────────────────────────────────────────┐   │
    │  │           BackendSelector                           │   │
    │  │  • Complexity estimation                            │   │
    │  │  • Hardware availability check                      │   │
    │  │  • Energy budget evaluation                         │   │
    │  │  • Constraint filtering (air-gap, latency)          │   │
    │  └─────────────────────────────────────────────────────┘   │
    │                          │                                  │
    │                          ▼                                  │
    │  ┌─────────────────────────────────────────────────────┐   │
    │  │         Backend Registry (backends.yaml)            │   │
    │  │  llama.cpp | vLLM | SGLang | PowerInfer | ...       │   │
    │  └─────────────────────────────────────────────────────┘   │
    └─────────────────────────────────────────────────────────────┘
                              │
            ┌─────────────────┼─────────────────┬────────────┐
            ▼                 ▼                 ▼            ▼
      ┌──────────┐      ┌──────────┐     ┌──────────┐  ┌──────────┐
      │Worker    │      │Worker    │     │Worker    │  │Worker    │
      │llama.cpp │      │vLLM      │     │SGLang    │  │PowerInfer│
      │(CPU/GPU) │      │(GPU)     │     │(GPU)     │  │(Hybrid)  │
      └──────────┘      └──────────┘     └──────────┘  └──────────┘
           │                  │                │             │
           └──────────────────┴────────────────┴─────────────┘
                              │
                         Redis Streams
                  jobs.llama_cpp | jobs.vllm_gpu | ...

# # Implementation Strategy

# ## 1. Backend Registry Schema

**File**: `deploy/config/backends.yaml`

``` yaml
backends:
  - name: llama_cpp_small
    type: llama.cpp
    models:
      - Qwen2.5-3B-Instruct-Q4_K_M.gguf
      - SmolLM2-1.7B-Instruct-Q4_K_M.gguf
    hardware:
      cpu_cores: 4
      memory_gb: 8
      gpu: optional
    exec:
      command: llama_server
      args: ["--model", "{model}", "--ctx-size", "8192", "--n-gpu-layers", "0"]
    metrics:
      avg_tokens_per_sec: 45
      avg_latency_ms: 120
      energy_per_token_mw: 150
    constraints:
      air_gap: true
      offline: true
      license: MIT

  - name: vllm_gpu
    type: vllm
    models:
      - meta-llama/Llama-3-8B-Instruct
      - Qwen/Qwen2.5-7B-Instruct
    hardware:
      gpu: required
      vram_gb: 16
      cuda_compute: "7.5+"
    exec:
      command: vllm.entrypoints.openai.api_server
      args: ["--model", "{model}", "--tensor-parallel-size", "1"]
    metrics:
      avg_tokens_per_sec: 180
      avg_latency_ms: 45
      energy_per_token_mw: 800
    constraints:
      air_gap: false
      offline: true
      license: Apache-2.0

  - name: sglang_gpu
    type: sglang
    models:
      - meta-llama/Llama-3-8B-Instruct
    hardware:
      gpu: required
      vram_gb: 24
      cuda_compute: "8.0+"
    exec:
      command: python
      args: ["-m", "sglang.launch_server", "--model-path", "{model}", "--port", "30000"]
    metrics:
      avg_tokens_per_sec: 220
      avg_latency_ms: 38
      energy_per_token_mw: 950
    features:
      - structured_output
      - radix_attention
      - speculative_execution
    constraints:
      air_gap: false
      offline: true
      license: Apache-2.0

  - name: powerinfer_local
    type: powerinfer
    models:
      - ReluLLaMA-7B-PowerInfer-GGUF
    hardware:
      cpu_cores: 8
      memory_gb: 16
      gpu: optional  # RTX 3060+
      vram_gb: 8
    exec:
      command: ./powerinfer-server
      args: ["--model", "{model}", "--vram-budget", "8192"]
    metrics:
      avg_tokens_per_sec: 95
      avg_latency_ms: 85
      energy_per_token_mw: 320
    constraints:
      air_gap: true
      offline: true
      license: MIT

  - name: tokasaurus_gpu
    type: tokasaurus
    models:
      - meta-llama/Llama-3-70B-Instruct
    hardware:
      gpu: required
      gpu_count: 4
      vram_gb: 80
      interconnect: NVLink
    exec:
      command: tokasaurus-server
      args: ["--model", "{model}", "--tp", "4", "--enable-prefix-caching"]
    metrics:
      avg_tokens_per_sec: 420
      avg_latency_ms: 28
      energy_per_token_mw: 2400
    features:
      - prefix_sharing
      - async_tensor_parallel
      - dynamic_batching
    constraints:
      air_gap: false
      offline: true
      license: Apache-2.0

  - name: bitnet_cpu
    type: bitnetcpp
    models:
      - bitnet_b1_58-3B
    hardware:
      cpu_cores: 8
      memory_gb: 4
      cpu_features: ["AVX2", "AVX512"]
    exec:
      command: ./run_inference
      args: ["-m", "{model}", "-p", "{prompt}"]
    metrics:
      avg_tokens_per_sec: 75
      avg_latency_ms: 95
      energy_per_token_mw: 80
    constraints:
      air_gap: true
      offline: true
      license: MIT
      model_format: bitnet_ternary
```

# ## 2. BackendSelector Implementation

**File**: `pkg/orchestrator/backend_selector.go`

``` go
package orchestrator

import (
    "context"
    "fmt"
    "math"

    "github.com/mfahsold/fluxibri/pkg/config"
)

// BackendDefinition represents a single inference backend from backends.yaml
type BackendDefinition struct {
    Name        string              `yaml:"name"`
    Type        string              `yaml:"type"`
    Models      []string            `yaml:"models"`
    Hardware    HardwareRequirement `yaml:"hardware"`
    Exec        ExecConfig          `yaml:"exec"`
    Metrics     PerformanceMetrics  `yaml:"metrics"`
    Features    []string            `yaml:"features,omitempty"`
    Constraints Constraints         `yaml:"constraints"`
}

type HardwareRequirement struct {
    CPUCores    int      `yaml:"cpu_cores,omitempty"`
    MemoryGB    int      `yaml:"memory_gb,omitempty"`
    GPU         string   `yaml:"gpu,omitempty"` // "required", "optional", ""
    VRAMGB      int      `yaml:"vram_gb,omitempty"`
    GPUCount    int      `yaml:"gpu_count,omitempty"`
    CUDACompute string   `yaml:"cuda_compute,omitempty"`
    CPUFeatures []string `yaml:"cpu_features,omitempty"`
}

type ExecConfig struct {
    Command string   `yaml:"command"`
    Args    []string `yaml:"args"`
}

type PerformanceMetrics struct {
    AvgTokensPerSec  float64 `yaml:"avg_tokens_per_sec"`
    AvgLatencyMS     float64 `yaml:"avg_latency_ms"`
    EnergyPerTokenMW float64 `yaml:"energy_per_token_mw"`
}

type Constraints struct {
    AirGap      bool   `yaml:"air_gap"`
    Offline     bool   `yaml:"offline"`
    License     string `yaml:"license"`
    ModelFormat string `yaml:"model_format,omitempty"`
}

// QueryInfo encapsulates request characteristics
type QueryInfo struct {
    Text             string
    TextTokens       int
    Complexity       ComplexityLevel
    RequiresRAG      bool
    StructuredOutput bool
    VoiceMode        bool
}

// SelectionOptions defines runtime constraints and preferences
type SelectionOptions struct {
    HardwareAvailable []string // ["cpu", "gpu_rtx4090", "cuda_8.6"]
    EnergyBudget      float64  // mW·s total budget
    MaxLatencyMS      float64  // hard latency SLA
    HighThroughput    bool     // batch processing mode
    EdgeDevice        bool     // running on constrained hardware
    AirGapRequired    bool     // no internet access
}

// BackendSelector chooses optimal backend based on query and constraints
type BackendSelector struct {
    registry []BackendDefinition
}

// NewBackendSelector loads backends.yaml and initializes selector
func NewBackendSelector(configPath string) (*BackendSelector, error) {
    // Implementation: load YAML, parse, validate
    return &BackendSelector{
        registry: loadBackendRegistry(configPath),
    }, nil
}

// SelectBackend applies multi-criteria decision logic
func (bs *BackendSelector) SelectBackend(
    ctx context.Context,
    queryInfo QueryInfo,
    options SelectionOptions,
) (BackendDefinition, error) {

    // Phase 1: Filter by hard constraints
    candidates := bs.filterByConstraints(options)
    if len(candidates) == 0 {
        return BackendDefinition{}, fmt.Errorf("no backends match constraints")
    }

    // Phase 2: Complexity-based routing
    complexityScore := bs.evaluateComplexity(queryInfo)

    // Phase 3: Feature matching
    requiredFeatures := bs.extractRequiredFeatures(queryInfo)
    candidates = bs.filterByFeatures(candidates, requiredFeatures)

    // Phase 4: Energy-aware selection
    if options.EnergyBudget > 0 {
        candidates = bs.filterByEnergyBudget(candidates, queryInfo, options.EnergyBudget)
    }

    // Phase 5: Latency SLA enforcement
    if options.MaxLatencyMS > 0 {
        candidates = bs.filterByLatency(candidates, options.MaxLatencyMS)
    }

    // Phase 6: Score remaining candidates
    best := bs.scoreAndRank(candidates, queryInfo, options)

    return best, nil
}

// evaluateComplexity estimates query complexity (0.0 = trivial, 1.0 = expert)
func (bs *BackendSelector) evaluateComplexity(qi QueryInfo) float64 {
    score := 0.0

    // Token length scaling
    if qi.TextTokens < 100 {
        score += 0.1
    } else if qi.TextTokens < 500 {
        score += 0.3
    } else if qi.TextTokens < 2000 {
        score += 0.6
    } else {
        score += 0.9
    }

    // Complexity level override
    switch qi.Complexity {
    case ComplexitySimple:
        score = math.Min(score, 0.3)
    case ComplexityMedium:
        score = math.Max(score, 0.4)
    case ComplexityComplex:
        score = math.Max(score, 0.7)
    }

    // RAG adds reasoning overhead
    if qi.RequiresRAG {
        score += 0.2
    }

    // Voice mode requires low latency (often simpler models)
    if qi.VoiceMode {
        score = math.Min(score, 0.4)
    }

    return math.Min(score, 1.0)
}

// filterByConstraints removes backends that don't meet hard requirements
func (bs *BackendSelector) filterByConstraints(opts SelectionOptions) []BackendDefinition {
    var result []BackendDefinition

    for _, backend := range bs.registry {
        // Air-gap check
        if opts.AirGapRequired && !backend.Constraints.AirGap {
            continue
        }

        // Hardware availability check
        if !bs.hardwareMatches(backend.Hardware, opts.HardwareAvailable) {
            continue
        }

        result = append(result, backend)
    }

    return result
}

// extractRequiredFeatures maps QueryInfo to backend feature requirements
func (bs *BackendSelector) extractRequiredFeatures(qi QueryInfo) []string {
    features := []string{}

    if qi.StructuredOutput {
        features = append(features, "structured_output")
    }

    if qi.RequiresRAG {
        features = append(features, "radix_attention") // prefer KV-cache reuse
    }

    return features
}

// scoreAndRank applies weighted scoring to select best backend
func (bs *BackendSelector) scoreAndRank(
    candidates []BackendDefinition,
    qi QueryInfo,
    opts SelectionOptions,
) BackendDefinition {

    type scoredBackend struct {
        backend BackendDefinition
        score   float64
    }

    scores := make([]scoredBackend, 0, len(candidates))

    for _, backend := range candidates {
        score := 0.0

        // Throughput preference
        if opts.HighThroughput {
            score += backend.Metrics.AvgTokensPerSec / 500.0 // normalize to 0-1
        }

        // Latency preference (voice mode, interactive)
        if qi.VoiceMode || opts.MaxLatencyMS > 0 {
            latencyScore := 1.0 - (backend.Metrics.AvgLatencyMS / 200.0)
            score += math.Max(latencyScore, 0.0) * 2.0 // double weight
        }

        // Energy efficiency (edge devices, solar kiosks)
        if opts.EdgeDevice || opts.EnergyBudget > 0 {
            energyScore := 1.0 - (backend.Metrics.EnergyPerTokenMW / 3000.0)
            score += math.Max(energyScore, 0.0) * 1.5
        }

        scores = append(scores, scoredBackend{backend: backend, score: score})
    }

    // Sort by score descending
    best := scores[0]
    for _, sb := range scores {
        if sb.score > best.score {
            best = sb
        }
    }

    return best.backend
}

// Placeholder implementations
func (bs *BackendSelector) filterByFeatures(candidates []BackendDefinition, features []string) []BackendDefinition {
    // Implementation: check backend.Features contains all required features
    return candidates
}

func (bs *BackendSelector) filterByEnergyBudget(candidates []BackendDefinition, qi QueryInfo, budget float64) []BackendDefinition {
    // Implementation: estimate total energy = tokens * energy_per_token, filter > budget
    return candidates
}

func (bs *BackendSelector) filterByLatency(candidates []BackendDefinition, maxLatency float64) []BackendDefinition {
    var result []BackendDefinition
    for _, backend := range candidates {
        if backend.Metrics.AvgLatencyMS <= maxLatency {
            result = append(result, backend)
        }
    }
    return result
}

func (bs *BackendSelector) hardwareMatches(req HardwareRequirement, available []string) bool {
    // Implementation: parse available strings, check GPU, CUDA compute, CPU features
    return true // placeholder
}

func loadBackendRegistry(path string) []BackendDefinition {
    // Implementation: yaml.Unmarshal from file
    return []BackendDefinition{}
}
```

# ## 3. Job Format Extension

**File**: `proto/orchestrator.proto` (additions)

``` protobuf
message Job {
    string job_id = 1;
    string session_id = 2;
    string query = 3;

    // Multi-backend fields
    string backend = 10;        // e.g., "vllm_gpu", "sglang_gpu"
    string model = 11;          // e.g., "meta-llama/Llama-3-8B-Instruct"
    string fallback_backend = 12; // optional secondary backend for cascade

    // Existing fields...
    ComplexityLevel complexity = 4;
    int32 max_tokens = 5;
    repeated Document rag_context = 6;
    // ...
}

message BackendStatus {
    string backend_name = 1;
    string status = 2;  // "available", "busy", "offline"
    float load_factor = 3;  // 0.0-1.0
    PerformanceMetrics metrics = 4;
}
```

# ## 4. Worker Architecture

Each backend runs in a dedicated worker pool:

    deploy/compose/docker-compose.yml:
      worker-llama-cpp-small:
        build: ./workers/llama_cpp
        environment:
          - BACKEND_TYPE=llama.cpp
          - BACKEND_NAME=llama_cpp_small
          - REDIS_STREAM=jobs.llama_cpp_small

      worker-vllm-gpu:
        build: ./workers/vllm
        environment:
          - BACKEND_TYPE=vllm
          - BACKEND_NAME=vllm_gpu
          - REDIS_STREAM=jobs.vllm_gpu
        deploy:
          resources:
            reservations:
              devices:
                - driver: nvidia
                  count: 1
                  capabilities: [gpu]

Workers listen to backend-specific Redis streams. Orchestrator publishes
jobs to the stream matching the selected backend.

# ## 5. Backend Adapter Interface

**File**: `pkg/worker/backend_adapter/adapter.go`

``` go
package backend_adapter

import (
    "context"
    "io"
)

// InferenceAdapter provides unified interface across all backends
type InferenceAdapter interface {
    // Initialize loads model and prepares for inference
    Initialize(ctx context.Context, config BackendConfig) error

    // Generate performs streaming inference
    Generate(ctx context.Context, req GenerateRequest) (<-chan TokenChunk, error)

    // Health checks backend availability
    Health(ctx context.Context) error

    // Shutdown gracefully stops backend
    Shutdown(ctx context.Context) error

    // Metrics returns current performance stats
    Metrics(ctx context.Context) (*BackendMetrics, error)
}

type BackendConfig struct {
    Type        string            // "llama.cpp", "vllm", "sglang"
    ModelPath   string
    ExecCommand string
    ExecArgs    []string
    GPULayers   int
    ContextSize int
    ExtraParams map[string]string
}

type GenerateRequest struct {
    Prompt       string
    MaxTokens    int
    Temperature  float32
    StopSequences []string
    SystemPrompt string
    RAGContext   []string
}

type TokenChunk struct {
    Text        string
    TokenID     int
    Logprob     float32
    IsComplete  bool
    Error       error
}

type BackendMetrics struct {
    TokensPerSecond float64
    AvgLatencyMS    float64
    ActiveRequests  int
    QueueDepth      int
    GPUMemoryMB     int
}

// Implementations
type LlamaCppAdapter struct { /* ... */ }
type VLLMAdapter struct { /* ... */ }
type SGLangAdapter struct { /* ... */ }
type PowerInferAdapter struct { /* ... */ }
```

# ## 6. Cascade with Backend Fallback

**File**: `pkg/orchestrator/cascade.go` (modifications)

``` go
// executeWorkerCascade now supports backend fallback
func (o *Orchestrator) executeWorkerCascade(
    ctx context.Context,
    query string,
    complexity ComplexityLevel,
) (*Answer, error) {

    queryInfo := QueryInfo{
        Text:       query,
        TextTokens: estimateTokens(query),
        Complexity: complexity,
        RequiresRAG: o.shouldUseRAG(query),
    }

    options := SelectionOptions{
        HardwareAvailable: o.getAvailableHardware(),
        EnergyBudget:      o.getEnergyBudget(),
        MaxLatencyMS:      o.getLatencySLA(),
    }

    // Primary backend selection
    backend, err := o.backendSelector.SelectBackend(ctx, queryInfo, options)
    if err != nil {
        return nil, err
    }

    log.Info("Selected backend", "name", backend.Name, "type", backend.Type)

    // Attempt inference
    answer, confidence, err := o.runInferenceOnBackend(ctx, backend, query, queryInfo)

    // Fallback logic
    if err != nil || confidence < o.config.MinConfidence {
        log.Warn("Primary backend failed or low confidence",
            "backend", backend.Name,
            "confidence", confidence,
            "error", err)

        // Try fallback backend (different type or higher tier)
        fallback := o.selectFallbackBackend(backend, queryInfo, options)
        if fallback != nil {
            log.Info("Attempting fallback", "backend", fallback.Name)
            answer, confidence, err = o.runInferenceOnBackend(ctx, *fallback, query, queryInfo)
        }
    }

    return answer, err
}
```

# # Integration Roadmap

# ## Phase 1: Foundation (Weeks 1-6)

-   [x] Create `backends.yaml` schema and example configuration
-   [ ] Implement `BackendSelector` service in
    `pkg/orchestrator/backend_selector.go`
-   [ ] Extend `proto/orchestrator.proto` with backend fields
-   [ ] Update job publishing to use backend-specific Redis streams
-   [ ] Integrate vLLM as first GPU backend
-   [ ] Extend TUI monitor to show per-backend metrics

# ## Phase 2: Structured Output (Weeks 7-10)

-   [ ] Integrate SGLang backend
-   [ ] Implement structured output routing (JSON schema tasks → SGLang)
-   [ ] Add RadixAttention cache monitoring
-   [ ] Extend cascade logic for backend fallback
-   [ ] Test RAG pipelines with SGLang's speculative execution

# ## Phase 3: Edge & Hybrid (Weeks 11-16)

-   [ ] Integrate PowerInfer for edge devices
-   [ ] Add Tokasaurus for high-throughput batch workloads
-   [ ] Implement energy-aware backend selection
-   [ ] Test solar kiosk scenario (low power budget)
-   [ ] Optional: Evaluate Bitnet.cpp for ultra-low-power use cases

# ## Phase 4: Optimization (Ongoing)

-   [ ] Benchmark all backends with standardized dataset
-   [ ] Calibrate confidence thresholds per backend
-   [ ] Implement adaptive backend selection (learn from metrics)
-   [ ] Air-gap deployment testing
-   [ ] Document backend selection heuristics in operations guide

# # Monitoring & Metrics

# ## Key Metrics Per Backend

-   **Throughput**: tokens/second (prefill + decode)
-   **Latency**: P50, P95, P99 response time
-   **Energy**: milliwatts per token (estimated or measured)
-   **Reliability**: success rate, timeout rate, error types
-   **Resource Usage**: GPU memory, CPU load, queue depth

# ## Dashboard Extensions

    ┌─────────────────────────────────────────────────────────────┐
    │ Backend Performance (Last 1h)                               │
    ├──────────────┬──────────┬──────────┬──────────┬────────────┤
    │ Backend      │ Tokens/s │ Latency  │ Energy   │ Success %  │
    ├──────────────┼──────────┼──────────┼──────────┼────────────┤
    │ llama.cpp    │   45.2   │  120ms   │  150mW   │   98.5%    │
    │ vllm_gpu     │  182.7   │   45ms   │  800mW   │   99.2%    │
    │ sglang_gpu   │  215.3   │   38ms   │  950mW   │   97.8%    │
    │ powerinfer   │   88.1   │   85ms   │  320mW   │   96.4%    │
    └──────────────┴──────────┴──────────┴──────────┴────────────┘

# # Risk Mitigation

# ## 1. Complexity Management

-   **Start simple**: Implement basic rules (token count, complexity
    level)
-   **Iterate**: Add energy awareness, feature matching after foundation
    is stable
-   **Telemetry**: Log all selection decisions with reasoning

# ## 2. Backend Failures

-   **Health checks**: Periodic ping to each backend worker
-   **Automatic fallback**: Define primary → secondary → tertiary chains
-   **Circuit breaker**: Temporarily disable failing backends
    (exponential backoff)

# ## 3. License Compliance

-   Document license for each backend in `backends.yaml`
-   Verify model licenses (e.g., Llama 3 community license)
-   Ensure vLLM, SGLang, PowerInfer usage aligns with Apache-2.0

# ## 4. Model Availability

-   Implement lazy loading: download models on first use
-   Cache models in shared volume across workers
-   Support Hugging Face Hub and local model paths

# # Testing Strategy

# ## Unit Tests

-   Backend selector logic (mock registry, known inputs → expected
    outputs)
-   Hardware constraint filtering
-   Energy budget calculations

# ## Integration Tests

-   End-to-end inference on each backend
-   Cascade fallback scenarios (primary timeout → secondary success)
-   Structured output validation (JSON schema compliance)

# ## Benchmark Suite

-   Standard prompts (simple/medium/complex)
-   Measure latency, throughput, energy (via nvidia-smi, CPU counters)
-   Generate performance profiles for `backends.yaml` tuning

# ## Deployment Tests

-   Air-gap mode (no internet, only local models)
-   Solar kiosk simulation (energy budget enforcement)
-   Multi-GPU scaling (Tokasaurus with tensor parallelism)

# # Implementation Roadmap (October 2025)

# ## 1. Activate the Advanced Backend Selector

-   **Goal**: replace the heuristic selector in
    `pkg/backendselector/selector.go` with the multi-criteria engine in
    `pkg/orchestrator/backend_selector.go`.
-   **Outcome**: orchestrator reads full backend metadata (latency,
    energy, features) and routes queries according to constraints.

``` pseudo
on orchestrator.Start():
    registry := config.LoadBackendRegistry()
    selector := orchestrator.NewBackendSelector(registry)
    server.backendSelector = selector

on dispatcher.Route(query):
    info := QueryInfo{
        Text: query.raw,
        TextTokens: estimateTokens(query.raw),
        Complexity: DetectComplexity(query),
        RequiresRAG: query.needs_rag,
        StructuredOutput: query.requires_schema,
        VoiceMode: query.audio.low_latency,
    }
    opts := SelectionOptions{
        HardwareAvailable: registry.AvailableHardware(),
        EnergyBudget: energy.CurrentBudget(),
        MaxLatencyMS: query.sla.latency_ms,
        HighThroughput: scheduler.IsBatchWindow(),
        EdgeDevice: node.IsEdge(),
        AirGapRequired: config.IsAirGapMode(),
        PreferredBackend: query.BackendOverride(),
    }
    backend := selector.SelectBackend(ctx, info, opts)
    publishToStream(backend.Queue, query)
```

# ## 2. Introduce an OpenAI-Compatible Gateway (LiteLLM Proxy)

-   **Goal**: expose a single HTTP surface for external clients while
    delegating to Fluxibri's orchestrated workers.
-   **Outcome**: drop-in compatibility with existing OpenAI SDKs and
    alignment with market-standard gateways.

``` pseudo
process gateway.Start():
    config := litellm.Load("/etc/fluxibri/gateway.yaml")
    for backend in config.backends:
        litellm.RegisterRoute(
            model_name=backend.model_alias,
            base_url=backend.api_base,
            health_probe="/health",
        )
    server := litellm.NewServer(master_key=config.master_key)
    server.WithAuth(policy=config.auth)
    server.WithMetrics(prometheus.Registry())
    server.Serve(":4000")

gateway.yaml:
  - model_alias: fluxibri-micro
    api_base: http://orchestrator.internal/api/backends/micro
  - model_alias: fluxibri-gpu
    api_base: http://orchestrator.internal/api/backends/vllm
```

# ## 3. Export Deployment Recipes for Each Backend Class

-   **Goal**: deliver ready-to-run Compose/KServe manifests that mirror
    `backends.yaml`.
-   **Outcome**: operators can bring up GPU/CPU worker pools without
    reverse-engineering build scripts.

``` pseudo
# scripts/generate_backend_manifests.sh
for backend in backends.yaml.backends:
    case backend.type:
        "llama.cpp":
            tmpl := templates/docker/llamacpp-compose.yml.tmpl
        "vllm":
            tmpl := templates/docker/vllm-compose.yml.tmpl
        "sglang":
            tmpl := templates/kserve/sglang.yaml.tmpl
    rendered := render_template(tmpl, backend)
    write_file("deploy/generated/" + backend.name + suffix(tmpl), rendered)

# Example render hook for Compose
service:
  image: {{ backend.exec.command_image }}
  command: {{ join backend.exec.args " " }}
  deploy:
    resources:
      reservations:
        devices:
          - driver: nvidia
            capabilities: [gpu]
```

# ## 4. Extend Telemetry and Load Awareness

-   **Goal**: expose per-backend metrics (queue depth, latency,
    throughput) to inform routing and external monitoring.
-   **Outcome**: Prometheus dashboards and auto-scaling hooks receive
    up-to-date backend health.

``` pseudo
metrics.RegisterHistogram("backend_queue_depth", labels=["backend"])
metrics.RegisterGauge("backend_tokens_per_second", labels=["backend"])

func (w *Worker) loop():
    for job := range redis.Stream(w.Queue):
        start := time.Now()
        tokens := backend.Generate(job)
        duration := time.Since(start)
        metrics.Observe("backend_queue_depth", w.Name, redis.QueueDepth(w.Queue))
        metrics.Set("backend_tokens_per_second", w.Name, float64(tokens)/duration.Seconds())

func (s *Server) selectBackend(...):
    stats := metrics.Snapshot(["backend_queue_depth", "backend_tokens_per_second"])
    opts.WithLoad(stats.ForBackend(name))
```

# ## 5. CLI Insights and Validation Workflow

-   **Goal**: surface backend registry status and validation results
    through `./fluxibri backends`.
-   **Outcome**: operators gain pre-flight checks before enabling new
    hardware.

``` pseudo
command fluxibri backends list:
    registry := config.LoadBackendRegistry(pathFlag)
    for backend in registry.backends:
        status := health.Check(backend.endpoint)
        print(fmt.Sprintf("%-18s %-10s latency=%dms energy=%dmW status=%s",
            backend.name, backend.type,
            backend.metrics.avg_latency_ms,
            backend.metrics.energy_per_token_mw,
            status,
        ))

command fluxibri backends validate:
    registry := config.LoadBackendRegistry(pathFlag)
    errors := registry.ValidateSchema()
    errors += smoke.Run(registry.backends, tests.IntegrationSuite)
    if len(errors) > 0:
        exitWithFailures(errors)
    print("✅ backend registry validated")
```

# # References

1.  HotCarbon 2024: "Energy Efficient or Exhaustive? Benchmarking LLM
    Inference Engines"
2.  FlashInfer (arXiv): Block-sparse attention with JIT compilation
3.  SGLang (arXiv): RadixAttention and structured decoding
4.  PowerInfer (arXiv): Hybrid CPU-GPU inference for consumer hardware
5.  Tokasaurus (Stanford): Prefix sharing and async tensor parallelism
6.  Bitnet.cpp (ACL): Ternary 1-bit models with mpGEMM kernels

# # Appendix: Example Backend Selection Logic

``` python
# Pseudo-code for backend selection decision tree
def select_backend(query_info, options):
    complexity = estimate_complexity(query_info)

# Air-gap constraint
    if options.air_gap:
        candidates = filter(lambda b: b.air_gap, registry)
    else:
        candidates = registry

# Voice mode: ultra-low latency required
    if query_info.voice_mode:
        candidates = filter(lambda b: b.latency < 80, candidates)
        return min(candidates, key=lambda b: b.latency)

# Structured output: prefer SGLang
    if query_info.structured_output:
        sglang = find_backend("sglang_gpu", candidates)
        if sglang and sglang.available:
            return sglang

# Energy budget constraint
    if options.energy_budget < 500:  # mW·s
        return find_backend("bitnet_cpu", candidates) or find_backend("llama_cpp_small", candidates)

# High throughput batch workload
    if options.high_throughput:
        return find_backend("tokasaurus_gpu", candidates) or find_backend("vllm_gpu", candidates)

# Default routing by complexity
    if complexity < 0.3:
        return find_backend("llama_cpp_small", candidates)
    elif complexity < 0.7:
        return find_backend("vllm_gpu", candidates)
    else:
        return find_backend("sglang_gpu", candidates) or find_backend("vllm_gpu", candidates)
```

------------------------------------------------------------------------

**Document Status**: Living document, updated as backends are
integrated. **Owned by**: Orchestrator Team **Review Cycle**: After each
integration phase
