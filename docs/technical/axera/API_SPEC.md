# # Fluxibri-Axera API Specification

This document defines the public Go API for the Axera NPU backend,
enabling Fluxibri's orchestrator to transparently route inference
workloads to hybrid CPU+NPU execution.

------------------------------------------------------------------------

# # Table of Contents

1.  [Backend Interface](#backend-interface)
2.  [Configuration API](#configuration-api)
3.  [Inference API](#inference-api)
4.  [Monitoring API](#monitoring-api)
5.  [Error Handling](#error-handling)
6.  [Usage Examples](#usage-examples)

------------------------------------------------------------------------

# # Backend Interface

# ## Core Interface

The Axera backend implements Fluxibri's `Backend` interface:

``` go
package axera

type Backend interface {
    // Lifecycle management
    Init(ctx context.Context, config *Config) error
    Shutdown(ctx context.Context) error

    // Inference
    GenerateTokens(ctx context.Context, req *GenerateRequest)
        (*GenerateResponse, error)

    // Query status and metrics
    GetStatus() *BackendStatus
    GetMetrics() *BackendMetrics
}
```

# ## Backend Lifecycle

# ### Init(ctx context.Context, config \*Config) error

Initializes the Axera backend and loads the model.

**Parameters:** - `ctx`: Context for cancellation - `config`: Backend
configuration (see [Configuration API](#configuration-api))

**Returns:** - `error`: Initialization error (connection, model load,
etc.)

**Side Effects:** - Initializes Axera Engine API - Allocates NPU
memory - Loads GGUF model - Creates CPU executor - Ready for inference

**Example:**

``` go
config := &axera.Config{
    ModelPath: "/models/mistral-7b-q8.gguf",
    MaxContextLength: 4096,
    BatchSize: 1,
    EnableNPU: true,
}
backend := axera.New()
err := backend.Init(ctx, config)
if err != nil {
    return fmt.Errorf("init failed: %w", err)
}
```

# ### Shutdown(ctx context.Context) error

Gracefully shut down the backend.

**Parameters:** - `ctx`: Context for cancellation (used for flushing
pending operations)

**Returns:** - `error`: Shutdown error (resource cleanup failure)

**Side Effects:** - Flushes any pending inference - Frees NPU memory -
Closes Axera Engine connection - Releases CPU resources

**Example:**

``` go
defer backend.Shutdown(context.Background())
```

------------------------------------------------------------------------

# # Configuration API

# ## Config Struct

``` go
type Config struct {
    // Model configuration
    ModelPath           string          // Path to GGUF file
    ModelName           string          // User-friendly name (optional)

    // Memory & compute configuration
    MaxContextLength    int             // Maximum context window (tokens)
    BatchSize           int             // Batch size for inference (default: 1)

    // NPU/CPU split configuration
    EnableNPU           bool            // Enable Axera NPU (default: true)
    NPUMemoryLimit      int64           // Max NPU memory bytes (default: 2GB)
    CPUThreads          int             // CPU threads for FFN (default: 4)

    // Execution strategy
    FallbackToCPU       bool            // Fallback on NPU error (default: true)
    HybridMode          HybridStrategy  // CPU+NPU split strategy

    // Performance tuning
    PerformanceTuning   *TuningProfile  // Layer routing hints

    // Debugging
    Verbose             bool            // Debug logging (default: false)
    BenchmarkMode       bool            // Measure every layer (default: false)
}
```

# ## HybridStrategy Enum

``` go
type HybridStrategy int

const (
    // NPU-first: Try all layers on NPU, fallback to CPU if memory/error
    StrategyNPUFirst HybridStrategy = iota

    // CPU-first: Use CPU, offload to NPU for bottlenecks
    StrategyCPUFirst

    // Balanced: Pre-profile, decide per-layer at load time
    StrategyBalanced

    // Custom: Use PerformanceTuning hints
    StrategyCustom
)
```

# ## TuningProfile Struct

``` go
type TuningProfile struct {
    // Per-layer routing hints
    LayerRouting    map[string]ExecutionTarget  // "layer.0.self_attn" -> ExecNPU

    // Global thresholds
    MACSThreshold   int64   // Offload to NPU if MACs > threshold
    MemThreshold    int64   // Use CPU if layer > threshold bytes

    // Optimization flags
    EnablePipelining    bool    // Pipeline CPU+NPU in parallel
    EnableQuantization  bool    // Use INT8 quantization on NPU
}

type ExecutionTarget int

const (
    ExecUnknown ExecutionTarget = iota
    ExecCPU                      // Must execute on CPU
    ExecNPU                      // Must execute on NPU
    ExecHybrid                   // CPU+NPU split
    ExecAuto                     // Automatic routing (default)
)
```

------------------------------------------------------------------------

# # Inference API

# ## GenerateTokens

``` go
func (b *Backend) GenerateTokens(ctx context.Context,
    req *GenerateRequest) (*GenerateResponse, error)
```

Main inference entry point. Generates text tokens from a prompt.

**Request:**

``` go
type GenerateRequest struct {
    // Input
    Prompt              string          // Text prompt

    // Generation parameters
    MaxTokens           int             // Max tokens to generate
    Temperature         float32         // Sampling temperature (0.0-2.0)
    TopP                float32         // Top-P nucleus sampling (0.0-1.0)
    TopK                int             // Top-K sampling
    RepeatPenalty       float32         // Penalize repeated tokens

    // Stopping criteria
    StopSequences       []string        // Stop token sequences

    // Caching
    UseKVCache          bool            // Use KV cache (default: true)
    CacheID             string          // Session ID for cache reuse
}
```

**Response:**

``` go
type GenerateResponse struct {
    // Output
    Text                string          // Generated text
    Tokens              []int32         // Generated token IDs

    // Performance data
    Performance         *PerformanceMetrics

    // Metadata
    StopReason          StopReason      // Why generation stopped
    InputTokens         int             // Number of input tokens
    OutputTokens        int             // Number of output tokens
}

type StopReason int

const (
    StopReasonUnknown StopReason = iota
    StopReasonLength              // Reached MaxTokens
    StopReasonStop                // Hit StopSequence
    StopReasonError               // Error during generation
)
```

**Error Handling:** - Returns context-specific errors with wrapping -
Never panics - Always falls back to CPU if NPU fails (if
`FallbackToCPU=true`)

**Performance Metrics:**

``` go
type PerformanceMetrics struct {
    // Timing
    TotalLatency        time.Duration   // End-to-end latency
    TTFTLatency         time.Duration   // Time to first token
    AvgTokenLatency     time.Duration   // Average per-token latency

    // Throughput
    TokensPerSecond     float64         // tok/sec

    // Resource utilization
    NPUUtilization      float32         // 0-100%
    CPUUtilization      float32         // 0-100%
    MemoryUsedNPU       int64           // Bytes
    MemoryUsedCPU       int64           // Bytes

    // Execution breakdown (per layer)
    LayerMetrics        []LayerMetric
}

type LayerMetric struct {
    LayerName           string
    ExecTarget          ExecutionTarget  // Where it ran
    Latency             time.Duration
    MemoryUsage         int64
}
```

**Example:**

``` go
req := &axera.GenerateRequest{
    Prompt:      "Q: What is machine learning?\nA:",
    MaxTokens:   256,
    Temperature: 0.7,
    TopP:        0.9,
}

resp, err := backend.GenerateTokens(ctx, req)
if err != nil {
    return fmt.Errorf("generate failed: %w", err)
}

fmt.Printf("Response: %s\n", resp.Text)
fmt.Printf("Throughput: %.1f tok/sec\n", resp.Performance.TokensPerSecond)
fmt.Printf("NPU Util: %.1f%%\n", resp.Performance.NPUUtilization)
```

------------------------------------------------------------------------

# # Monitoring API

# ## GetStatus

``` go
func (b *Backend) GetStatus() *BackendStatus
```

Query current backend status (non-blocking).

**Returns:**

``` go
type BackendStatus struct {
    // Operational state
    State               BackendState        // Running, Idle, Error, Shutdown
    LastError          error               // Last encountered error
    ErrorCount         int                 // Total errors since init

    // Model state
    ModelLoaded         bool                // Model successfully loaded
    ModelName           string              // Loaded model name

    // Resource state
    NPUAvailable        bool                // NPU responsive
    NPUMemoryFree       int64               // Bytes available on NPU
    CPUCoresAvailable   int                 // Available CPU cores

    // Session state
    ActiveSessions      int                 // Concurrent inference ops
    CacheUtilization    float32             // KV cache fill percentage (0-1)

    // Uptime
    UptimeSince         time.Time           // Backend start time
}

type BackendState int

const (
    StateUnknown BackendState = iota
    StateInitializing
    StateReady
    StateInference
    StateShuttingDown
    StateError
)
```

**Example:**

``` go
status := backend.GetStatus()
fmt.Printf("Model: %s\n", status.ModelName)
fmt.Printf("State: %v\n", status.State)
fmt.Printf("NPU Memory Free: %.1f MB\n",
    float64(status.NPUMemoryFree) / 1024 / 1024)
if status.LastError != nil {
    fmt.Printf("Last Error: %v\n", status.LastError)
}
```

# ## GetMetrics

``` go
func (b *Backend) GetMetrics() *BackendMetrics
```

Query cumulative performance metrics.

**Returns:**

``` go
type BackendMetrics struct {
    // Inference statistics
    TotalInference      int64               // Total inference requests
    TotalTokens         int64               // Total tokens generated
    AverageLatency      time.Duration       // Rolling average latency
    AvgTokensPerSecond  float64             // Average throughput

    // Resource usage (cumulative/average)
    AvgNPUUtilization   float32             // Average NPU utilization
    AvgCPUUtilization   float32             // Average CPU utilization
    PeakMemoryNPU       int64               // Peak memory used on NPU
    PeakMemoryCPU       int64               // Peak memory used on CPU

    // Reliability metrics
    SuccessfulInference int64               // Successful completions
    FailedInference     int64               // Failed inference
    SuccessRate         float32             // % successful (0-1)

    // Execution breakdown
    TokensExecutedNPU   int64               // Tokens on NPU
    TokensExecutedCPU   int64               // Tokens on CPU
    HybridSplitRatio    float32             // NPU% / CPU%

    // Fallback statistics
    FallbacksTriggered  int64               // Count of CPU fallbacks
    FallbackLatency     time.Duration       // Avg fallback overhead
}
```

**Example:**

``` go
metrics := backend.GetMetrics()
fmt.Printf("Total Inference: %d\n", metrics.TotalInference)
fmt.Printf("Success Rate: %.1f%%\n", metrics.SuccessRate * 100)
fmt.Printf("Hybrid Split: %.1f%% NPU, %.1f%% CPU\n",
    metrics.HybridSplitRatio * 100,
    (1 - metrics.HybridSplitRatio) * 100)
fmt.Printf("Throughput: %.1f tok/sec avg\n", metrics.AvgTokensPerSecond)
```

------------------------------------------------------------------------

# # Error Handling

# ## Error Types

``` go
// All errors from axera backend start with ErrAxera* prefix
var (
    // Initialization errors
    ErrAxeraNPUNotAvailable = errors.New("axera: NPU not available")
    ErrAxeraModelLoad       = errors.New("axera: failed to load model")
    ErrAxeraMemoryFull      = errors.New("axera: NPU memory exhausted")

    // Inference errors
    ErrAxeraInferenceFailed = errors.New("axera: inference execution failed")
    ErrAxeraContextExceeded = errors.New("axera: context length exceeded")
    ErrAxeraTimeout         = errors.New("axera: inference timeout")

    // Resource errors
    ErrAxeraCPUOverload     = errors.New("axera: CPU threads exhausted")
    ErrAxeraShutdown        = errors.New("axera: backend shutting down")
)
```

# ## Error Recovery Strategy

1.  **NPU Execution Error** → Attempt CPU fallback (if enabled)
2.  **Memory Exhaustion** → Return error with available memory in
    message
3.  **Timeout** → Return partial results if available, else error
4.  **Device Disconnected** → Mark NPU unavailable, retry with CPU

# ## Best Practices

``` go
// Do this:
resp, err := backend.GenerateTokens(ctx, req)
if err != nil {
    return fmt.Errorf("generate tokens: %w", err)  // Wrap errors!
}

// Not this:
if err != nil {
    log.Fatal(err)  // Don't panic
}

// Check status for non-fatal errors:
status := backend.GetStatus()
if status.State == axera.StateError {
    fmt.Printf("Backend error: %v\n", status.LastError)
    // Handle gracefully, don't abort
}
```

------------------------------------------------------------------------

# # Usage Examples

# ## Basic Usage

``` go
package main

import (
    "context"
    "fmt"
    "github.com/fluxibri_core/pkg/axera"
)

func main() {
    // Create backend
    backend := axera.New()

    // Configure
    config := &axera.Config{
        ModelPath: "/models/mistral-7b-q8.gguf",
        MaxContextLength: 4096,
        BatchSize: 1,
        EnableNPU: true,
        FallbackToCPU: true,
    }

    // Initialize
    ctx := context.Background()
    if err := backend.Init(ctx, config); err != nil {
        return fmt.Errorf("init: %w", err)
    }
    defer backend.Shutdown(ctx)

    // Generate
    req := &axera.GenerateRequest{
        Prompt: "Hello world",
        MaxTokens: 128,
    }

    resp, err := backend.GenerateTokens(ctx, req)
    if err != nil {
        return fmt.Errorf("generate: %w", err)
    }

    fmt.Println(resp.Text)
}
```

# ## With Monitoring

``` go
// Monitor backend health
func monitorBackend(backend *axera.Backend) {
    ticker := time.NewTicker(5 * time.Second)
    defer ticker.Stop()

    for range ticker.C {
        status := backend.GetStatus()
        metrics := backend.GetMetrics()

        fmt.Printf("NPU Util: %.1f%%, ", metrics.AvgNPUUtilization)
        fmt.Printf("CPU Util: %.1f%%\n", metrics.AvgCPUUtilization)

        if status.State == axera.StateError {
            fmt.Printf("ERROR: %v\n", status.LastError)
        }
    }
}
```

# ## Advanced: Custom Layer Routing

``` go
// Use custom execution strategy
profile := &axera.TuningProfile{
    LayerRouting: map[string]axera.ExecutionTarget{
        "embed_tokens": axera.ExecCPU,           // Small layer
        "model.layers.0.self_attn": axera.ExecNPU,  // Offload attention
        "model.layers.0.mlp": axera.ExecNPU,        // Offload FFN
    },
    MACSThreshold: 10_000_000,  // Offload if > 10M MACs
    MemThreshold: 100_000_000,  // Use CPU if > 100MB
}

config := &axera.Config{
    ModelPath: "/models/mistral-7b.gguf",
    EnableNPU: true,
    HybridMode: axera.StrategyCustom,
    PerformanceTuning: profile,
}
```

------------------------------------------------------------------------

# # Integration with Fluxibri Orchestrator

# ## Registration

``` go
// In orchestrator.go
func (o *Orchestrator) registerAxeraBackend() error {
    backend := axera.New()

    config := axera.ConfigFromViper()  // Load from viper config

    if err := backend.Init(o.ctx, config); err != nil {
        return fmt.Errorf("register axera: %w", err)
    }

    o.backends["axera"] = backend
    return nil
}
```

# ## Query Routing

``` go
// Orchestrator decides: send to Axera?
func (o *Orchestrator) selectBackend(query string) Backend {
    // Query characteristics
    length := len(strings.Fields(query))

    // Route decision:
    // - Long context, complex reasoning → LocalAI (bigger model)
    // - Short query, fast response → Axera (NPU-accelerated)
    // - Voice input → Ollama (has Whisper)

    if length < 20 && needsFastResponse {
        return o.backends["axera"]  // Fast path
    }

    return o.backends["localai"]    // Default
}
```

------------------------------------------------------------------------

# # Configuration Reference

# ## Environment Variables

``` bash
# Enable/disable Axera backend
AXERA_ENABLED=true

# Model path
AXERA_MODEL_PATH=/models/mistral-7b-q8.gguf

# Context length
AXERA_MAX_CONTEXT=4096

# Memory limits
AXERA_NPU_MEMORY_LIMIT=2147483648  # 2GB

# Execution strategy
AXERA_HYBRID_MODE=balanced         # balanced|npu_first|cpu_first|custom

# CPU threads
AXERA_CPU_THREADS=4

# Fallback behavior
AXERA_FALLBACK_TO_CPU=true

# Performance tuning
AXERA_ENABLE_PIPELINING=true
AXERA_ENABLE_QUANTIZATION=true

# Debug
AXERA_VERBOSE=false
AXERA_BENCHMARK_MODE=false
```

# ## Viper Configuration Precedence

1.  Environment variables (`AXERA_*`)
2.  `.env.local` file
3.  `config.toml` (`[axera]` section)
4.  `.env` file
5.  Built-in defaults
