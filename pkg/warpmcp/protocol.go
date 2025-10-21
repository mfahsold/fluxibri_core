// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import "encoding/json"

// MCPRequest represents an incoming MCP protocol request.
type MCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// MCPResponse represents an outgoing MCP protocol response.
type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

// MCPError represents an MCP protocol error.
type MCPError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// ToolHandler is a function that handles tool invocations.
type ToolHandler func(params json.RawMessage) (interface{}, error)

// ResourceHandler is a function that handles resource reads.
type ResourceHandler func(uri string) (interface{}, error)

// PromptHandler is a function that handles prompt requests.
type PromptHandler func(params json.RawMessage) (interface{}, error)

// Tool Definition Types

// ToolDefinition describes an MCP tool.
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// ResourceDefinition describes an MCP resource.
type ResourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType,omitempty"`
}

// PromptDefinition describes an MCP prompt.
type PromptDefinition struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Arguments   []PromptArgument  `json:"arguments,omitempty"`
}

// PromptArgument describes a prompt parameter.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// Tool Request/Response Types

// SearchParams defines parameters for warp_search tool.
type SearchParams struct {
	Query  string            `json:"query"`
	TopK   int               `json:"topK,omitempty"`
	Hints  map[string]string `json:"hints,omitempty"`
}

// SearchResult defines the result of a warp_search operation.
type SearchResult struct {
	Results []SearchResultItem `json:"results"`
	Stats   SearchStats        `json:"stats"`
}

// SearchResultItem represents a single search result.
type SearchResultItem struct {
	DocID    string                 `json:"docId"`
	Content  string                 `json:"content"`
	Distance float32                `json:"distance"`
	Score    float32                `json:"score"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// SearchStats contains search operation statistics.
type SearchStats struct {
	QueryTimeMs     float64 `json:"queryTimeMs"`
	CandidatesFound int     `json:"candidatesFound"`
	TotalVectors    int64   `json:"totalVectors"`
}

// AnalyzeParams defines parameters for warp_analyze tool.
type AnalyzeParams struct {
	Query string `json:"query,omitempty"`
	Deep  bool   `json:"deep,omitempty"`
}

// AnalyzeResult defines the result of a warp_analyze operation.
type AnalyzeResult struct {
	IndexStructure  IndexStructureInfo  `json:"indexStructure"`
	VectorSpace     VectorSpaceInfo     `json:"vectorSpace"`
	Performance     PerformanceInfo     `json:"performance"`
	Energy          EnergyInfo          `json:"energy,omitempty"`
}

// IndexStructureInfo contains index structure details.
type IndexStructureInfo struct {
	YIndexMode     string  `json:"yIndexMode"`
	YIndexSize     int     `json:"yIndexSize"`
	MaxError       int     `json:"maxError,omitempty"`
	WindowSize     int     `json:"windowSize,omitempty"`
	QuantizerType  string  `json:"quantizerType"`
	RefinerMode    string  `json:"refinerMode"`
	CompressionRatio float64 `json:"compressionRatio"`
}

// VectorSpaceInfo contains vector space analysis.
type VectorSpaceInfo struct {
	TotalVectors  int64   `json:"totalVectors"`
	Dimensionality int    `json:"dimensionality"`
	PCAMode       string  `json:"pcaMode"`
	YVariance     float64 `json:"yVariance,omitempty"`
	CbCrVariance  float64 `json:"cbcrVariance,omitempty"`
}

// PerformanceInfo contains performance metrics.
type PerformanceInfo struct {
	AvgQueryLatencyMs  float64 `json:"avgQueryLatencyMs"`
	AvgInsertLatencyMs float64 `json:"avgInsertLatencyMs"`
	QPS                float64 `json:"qps"`
	CacheHitRate       float64 `json:"cacheHitRate,omitempty"`
}

// EnergyInfo contains energy-aware scheduling information.
type EnergyInfo struct {
	CurrentProfile  string  `json:"currentProfile"`
	Tau             float64 `json:"tau"`
	GPUEnabled      bool    `json:"gpuEnabled"`
	EnergyConsumed  float64 `json:"energyConsumed,omitempty"`
}

// ValidateParams defines parameters for warp_validate tool.
type ValidateParams struct {
	Query       string  `json:"query"`
	ExpectedDocs []string `json:"expectedDocs,omitempty"`
	Threshold   float32 `json:"threshold,omitempty"`
}

// ValidateResult defines the result of a warp_validate operation.
type ValidateResult struct {
	Valid       bool                   `json:"valid"`
	Issues      []ValidationIssue      `json:"issues,omitempty"`
	Metrics     ValidationMetrics      `json:"metrics"`
	Suggestions []string               `json:"suggestions,omitempty"`
}

// ValidationIssue describes a context validation problem.
type ValidationIssue struct {
	Type        string  `json:"type"`
	Severity    string  `json:"severity"`
	Description string  `json:"description"`
	DocID       string  `json:"docId,omitempty"`
}

// ValidationMetrics contains validation statistics.
type ValidationMetrics struct {
	Recall         float64 `json:"recall"`
	Precision      float64 `json:"precision"`
	AvgDistance    float32 `json:"avgDistance"`
	MaxDistance    float32 `json:"maxDistance"`
	ContextQuality float64 `json:"contextQuality"`
}

// EmbedParams defines parameters for warp_embed tool.
type EmbedParams struct {
	Text string `json:"text"`
}

// EmbedResult defines the result of a warp_embed operation.
type EmbedResult struct {
	Embedding  []float32 `json:"embedding"`
	Dimension  int       `json:"dimension"`
	Backend    string    `json:"backend"`
	LatencyMs  float64   `json:"latencyMs"`
}

// MetricsParams defines parameters for warp_metrics tool.
type MetricsParams struct {
	Window string `json:"window,omitempty"` // "1m", "5m", "1h"
}

// MetricsResult defines the result of a warp_metrics operation.
type MetricsResult struct {
	Timestamp   int64                  `json:"timestamp"`
	Store       StoreMetrics           `json:"store"`
	Performance PerformanceMetrics     `json:"performance"`
	Energy      EnergyMetrics          `json:"energy,omitempty"`
}

// StoreMetrics contains store-level metrics.
type StoreMetrics struct {
	TotalVectors     int64   `json:"totalVectors"`
	TotalInserts     int64   `json:"totalInserts"`
	TotalQueries     int64   `json:"totalQueries"`
	MemoryUsageBytes int64   `json:"memoryUsageBytes"`
	StorageSizeBytes int64   `json:"storageSizeBytes"`
	CompressionRatio float64 `json:"compressionRatio"`
}

// PerformanceMetrics contains performance statistics.
type PerformanceMetrics struct {
	AvgInsertLatency  float64 `json:"avgInsertLatency"`
	AvgQueryLatency   float64 `json:"avgQueryLatency"`
	QPS               float64 `json:"qps"`
	CacheHitRate      float64 `json:"cacheHitRate"`
	GPUDecodes        int64   `json:"gpuDecodes,omitempty"`
}

// EnergyMetrics contains energy-related telemetry.
type EnergyMetrics struct {
	Profile        string  `json:"profile"`
	Tau            float64 `json:"tau"`
	GPUEnabled     bool    `json:"gpuEnabled"`
	EnergyConsumed float64 `json:"energyConsumed"`
	PowerWatts     float64 `json:"powerWatts,omitempty"`
}

// Resource Types

// StatsResource represents the warp://stats resource.
type StatsResource struct {
	StoreStats StoreMetrics       `json:"storeStats"`
	IndexInfo  IndexStructureInfo `json:"indexInfo"`
	Config     ConfigInfo         `json:"config"`
}

// ConfigInfo contains store configuration.
type ConfigInfo struct {
	StorePath       string  `json:"storePath"`
	YIndexMode      string  `json:"yIndexMode"`
	PCAMode         string  `json:"pcaMode"`
	QuantizerType   string  `json:"quantizerType"`
	RefinerMode     string  `json:"refinerMode"`
	CachePolicy     string  `json:"cachePolicy"`
	EnergyMode      string  `json:"energyMode"`
	TauAdaptive     bool    `json:"tauAdaptive"`
	TauFloor        float32 `json:"tauFloor"`
}

// EnergyResource represents the warp://energy resource.
type EnergyResource struct {
	CurrentProfile  string                 `json:"currentProfile"`
	Tau             float64                `json:"tau"`
	GPUEnabled      bool                   `json:"gpuEnabled"`
	Signals         map[string]interface{} `json:"signals,omitempty"`
	Recommendations []string               `json:"recommendations,omitempty"`
}

// IndexResource represents the warp://index resource.
type IndexResource struct {
	YIndex     YIndexInfo     `json:"yIndex"`
	PCA        PCAInfo        `json:"pca"`
	Quantizer  QuantizerInfo  `json:"quantizer"`
	Refiner    RefinerInfo    `json:"refiner"`
}

// YIndexInfo contains Y-index details.
type YIndexInfo struct {
	Mode          string  `json:"mode"`
	Size          int     `json:"size"`
	MaxError      int     `json:"maxError,omitempty"`
	WindowSize    int     `json:"windowSize,omitempty"`
	AvgSearchMs   float64 `json:"avgSearchMs"`
}

// PCAInfo contains PCA component information.
type PCAInfo struct {
	Mode            string  `json:"mode"`
	Algorithm       string  `json:"algorithm"`
	DriftEvents     int64   `json:"driftEvents"`
	AvgTransformMs  float64 `json:"avgTransformMs"`
}

// QuantizerInfo contains quantizer details.
type QuantizerInfo struct {
	Type              string  `json:"type"`
	CompressionRatio  float64 `json:"compressionRatio"`
	CodebookSizeBytes int     `json:"codebookSizeBytes"`
	AvgDistortion     float64 `json:"avgDistortion"`
}

// RefinerInfo contains refiner details.
type RefinerInfo struct {
	Mode                  string  `json:"mode"`
	AvgRefinementMs       float64 `json:"avgRefinementMs"`
	AvgCandidatesPerQuery int     `json:"avgCandidatesPerQuery"`
	GPUDecodes            int64   `json:"gpuDecodes,omitempty"`
}

// Prompt Types

// OptimizePromptParams defines parameters for optimize-retrieval prompt.
type OptimizePromptParams struct {
	Goal      string  `json:"goal"`       // "recall", "latency", "energy"
	Budget    float64 `json:"budget,omitempty"` // Time (ms) or energy (J) budget
	QueryType string  `json:"queryType,omitempty"` // "factual", "reasoning", etc.
}

// DiagnosePromptParams defines parameters for diagnose-context prompt.
type DiagnosePromptParams struct {
	Query   string   `json:"query"`
	Results []string `json:"results,omitempty"`
}

// EnergyPromptParams defines parameters for energy-tuning prompt.
type EnergyPromptParams struct {
	Mode       string  `json:"mode"`       // "performance", "balanced", "efficiency"
	GPUBudget  float64 `json:"gpuBudget,omitempty"` // GPU time budget (ms)
	PowerLimit float64 `json:"powerLimit,omitempty"` // Power limit (W)
}
