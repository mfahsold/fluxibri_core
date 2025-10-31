package axera

import (
	"context"
	"time"
)

// ============================================================================
// GGUF Types
// ============================================================================

// DataType represents tensor data type in GGUF format
type DataType int

const (
	DataTypeF32 DataType = iota
	DataTypeF16
	DataTypeQ4_0
	DataTypeQ4_1
	DataTypeQ4_K
	DataTypeQ5_K
	DataTypeQ6_K
	DataTypeQ8_0
	DataTypeI8
	DataTypeI16
	DataTypeI32
)

// QuantizationType represents GGUF quantization type
type QuantizationType int

const (
	QuantTypeNone QuantizationType = iota
	QuantTypeQ4_0
	QuantTypeQ4_1
	QuantTypeQ5_0
	QuantTypeQ5_1
	QuantTypeQ8_0
	QuantTypeQ2_K
	QuantTypeQ3_K
	QuantTypeQ4_K
	QuantTypeQ5_K
	QuantTypeQ6_K
	QuantTypeQ8_K
)

// GGUFHeader represents GGUF file header
type GGUFHeader struct {
	MagicNumber uint32
	Version     uint32
	TensorCount uint64
	MetadataKVs uint64
	FileSize    int64
}

// Tensor represents a GGUF tensor with metadata
type Tensor struct {
	Name       string
	Shape      []uint32
	Type       DataType
	QuantType  QuantizationType
	FileOffset int64
	Size       int64
}

// GGUFModel represents a loaded GGUF model
type GGUFModel struct {
	Header    *GGUFHeader
	Tensors   map[string]*Tensor
	Metadata  map[string]interface{}
	FilePath  string
	TotalSize int64
}

// ============================================================================
// Engine Types
// ============================================================================

// EngineHandle represents an Axera Engine execution handle
type EngineHandle struct {
	ID        uint64
	ModelID   string
	Timestamp time.Time
}

// AxmodelHandle represents a loaded .axmodel file on the NPU
type AxmodelHandle struct {
	Handle    uint64    // AXCL runtime handle
	ModelPath string    // Path to the .axmodel file
	LoadedAt  time.Time // When the model was loaded
}

// NPUBuffer represents allocated NPU memory
type NPUBuffer struct {
	Name     string
	Size     int64
	Address  uint64
	Offset   int64
	Tensor   *Tensor
	IsInput  bool
	IsOutput bool
}

// ============================================================================
// Backend Configuration Types
// ============================================================================

// Config defines Axera backend configuration
type Config struct {
	// Model configuration
	ModelPath        string
	ModelName        string
	MaxContextLength int
	BatchSize        int

	// NPU/CPU split configuration
	EnableNPU      bool
	NPUMemoryLimit int64
	CPUThreads     int
	FallbackToCPU  bool

	// Execution strategy
	HybridMode        HybridStrategy
	PerformanceTuning *TuningProfile

	// Debugging
	Verbose       bool
	BenchmarkMode bool
}

// HybridStrategy defines how to split execution between CPU and NPU
type HybridStrategy int

const (
	StrategyNPUFirst HybridStrategy = iota
	StrategyCPUFirst
	StrategyBalanced
	StrategyCustom
)

// TuningProfile defines per-layer execution hints
type TuningProfile struct {
	LayerRouting     map[string]ExecutionTarget
	MACSThreshold    int64
	MemThreshold     int64
	EnablePipelining bool
}

// ExecutionTarget defines where a layer executes
type ExecutionTarget int

const (
	ExecUnknown ExecutionTarget = iota
	ExecCPU
	ExecNPU
	ExecHybrid
	ExecAuto
)

// ============================================================================
// Backend Status Types
// ============================================================================

// BackendState represents backend operational state
type BackendState int

const (
	StateUnknown BackendState = iota
	StateInitializing
	StateReady
	StateInference
	StateShuttingDown
	StateError
)

// BackendStatus represents current backend status
type BackendStatus struct {
	State             BackendState
	LastError         error
	ErrorCount        int
	ModelLoaded       bool
	ModelName         string
	NPUAvailable      bool
	NPUMemoryFree     int64
	CPUCoresAvailable int
	ActiveSessions    int
	CacheUtilization  float32
	UptimeSince       time.Time
}

// ============================================================================
// Inference Types
// ============================================================================

// GenerateRequest defines inference input
type GenerateRequest struct {
	Prompt        string
	MaxTokens     int
	Temperature   float32
	TopP          float32
	TopK          int
	RepeatPenalty float32
	StopSequences []string
	UseKVCache    bool
	CacheID       string
}

// StopReason explains why generation stopped
type StopReason int

const (
	StopReasonUnknown StopReason = iota
	StopReasonLength
	StopReasonStop
	StopReasonError
)

// GenerateResponse defines inference output
type GenerateResponse struct {
	Text         string
	Tokens       []int32
	Performance  *PerformanceMetrics
	StopReason   StopReason
	InputTokens  int
	OutputTokens int
}

// ============================================================================
// Performance Metrics Types
// ============================================================================

// PerformanceMetrics defines performance characteristics
type PerformanceMetrics struct {
	TotalLatency    time.Duration
	TTFTLatency     time.Duration
	AvgTokenLatency time.Duration
	TokensPerSecond float64
	NPUUtilization  float32
	CPUUtilization  float32
	MemoryUsedNPU   int64
	MemoryUsedCPU   int64
	LayerMetrics    []LayerMetric
}

// LayerMetric defines per-layer performance data
type LayerMetric struct {
	LayerName   string
	ExecTarget  ExecutionTarget
	Latency     time.Duration
	MemoryUsage int64
}

// BackendMetrics defines cumulative backend metrics
type BackendMetrics struct {
	TotalInference      int64
	TotalTokens         int64
	AverageLatency      time.Duration
	AvgTokensPerSecond  float64
	AvgNPUUtilization   float32
	AvgCPUUtilization   float32
	PeakMemoryNPU       int64
	PeakMemoryCPU       int64
	SuccessfulInference int64
	FailedInference     int64
	SuccessRate         float32
	TokensExecutedNPU   int64
	TokensExecutedCPU   int64
	HybridSplitRatio    float32
	FallbacksTriggered  int64
	FallbackLatency     time.Duration
}

// ============================================================================
// Backend Interface
// ============================================================================

// Backend defines the Axera NPU backend interface
type Backend interface {
	// Lifecycle management
	Init(ctx context.Context, config *Config) error
	Shutdown(ctx context.Context) error

	// Inference
	GenerateTokens(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error)

	// Status and metrics
	GetStatus() *BackendStatus
	GetMetrics() *BackendMetrics
}

// ============================================================================
// Error Types
// ============================================================================

// AxeraError represents an NPU-specific error for error type checking
// Compatible with errors.As() for error handling (Rule EH-001)
type AxeraError struct {
	Message string
}

// Error implements the error interface
func (e *AxeraError) Error() string {
	return e.Message
}

// These follow Fluxibri standard error wrapping (Rule EH-001)
// All errors use fmt.Errorf("context: %w", err) pattern

var (
	// Initialization errors
	ErrAxeraNPUNotAvailable = "axera: NPU not available"
	ErrAxeraModelLoad       = "axera: failed to load model"
	ErrAxeraMemoryFull      = "axera: NPU memory exhausted"

	// Inference errors
	ErrAxeraInferenceFailed = "axera: inference execution failed"
	ErrAxeraContextExceeded = "axera: context length exceeded"
	ErrAxeraTimeout         = "axera: inference timeout"

	// Resource errors
	ErrAxeraCPUOverload = "axera: CPU threads exhausted"
	ErrAxeraShutdown    = "axera: backend shutting down"
)
