// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

// handleInitialize handles the MCP initialize request.
func (s *Server) handleInitialize(req *MCPRequest) *MCPResponse {
	result := map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"serverInfo": map[string]interface{}{
			"name":    "warp-mcp",
			"version": "0.1.0",
		},
		"capabilities": map[string]interface{}{
			"tools":     map[string]interface{}{},
			"resources": map[string]interface{}{},
			"prompts":   map[string]interface{}{},
		},
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

// handleListTools handles the tools/list request.
func (s *Server) handleListTools(req *MCPRequest) *MCPResponse {
	tools := []ToolDefinition{
		{
			Name:        "warp_search",
			Description: "Search Warp-Core vector store for similar documents. Returns top-K nearest neighbors with distance and score metrics.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Search query text",
					},
					"topK": map[string]interface{}{
						"type":        "integer",
						"description": "Number of results to return (default: 10)",
						"minimum":     1,
						"maximum":     100,
					},
					"hints": map[string]interface{}{
						"type":        "object",
						"description": "Optional search hints (probe-scale, candidate-multiplier, probe-min, probe-max)",
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "warp_analyze",
			Description: "Analyze Warp-Core index structure, vector space properties, and performance characteristics. Provides deep insights into store configuration.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Optional query for query-specific analysis",
					},
					"deep": map[string]interface{}{
						"type":        "boolean",
						"description": "Enable deep analysis (slower, more detailed)",
					},
				},
			},
		},
		{
			Name:        "warp_validate",
			Description: "Validate context quality and relevance. Checks freshness, recall, and provides suggestions for improvement.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Query to validate context for",
					},
					"expectedDocs": map[string]interface{}{
						"type":        "array",
						"description": "Expected document IDs (for recall validation)",
						"items": map[string]interface{}{
							"type": "string",
						},
					},
					"threshold": map[string]interface{}{
						"type":        "number",
						"description": "Distance threshold for relevance (default: 0.8)",
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "warp_embed",
			Description: "Compute embedding vector for input text using configured backend (gRPC/HTTP). Returns vector and metadata.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"text": map[string]interface{}{
						"type":        "string",
						"description": "Text to embed",
					},
				},
				"required": []string{"text"},
			},
		},
		{
			Name:        "warp_metrics",
			Description: "Retrieve real-time Warp-Core metrics (QPS, latency, energy, cache stats) from Prometheus and store telemetry.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"window": map[string]interface{}{
						"type":        "string",
						"description": "Time window for metrics (1m, 5m, 1h)",
						"enum":        []string{"1m", "5m", "1h"},
					},
				},
			},
		},
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]interface{}{"tools": tools},
	}
}

// handleCallTool handles the tools/call request.
func (s *Server) handleCallTool(ctx interface{}, req *MCPRequest) *MCPResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}

	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32602,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}

	handler, ok := s.tools[params.Name]
	if !ok {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32601,
				Message: fmt.Sprintf("tool not found: %s", params.Name),
			},
		}
	}

	result, err := handler(params.Arguments)
	if err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32603,
				Message: fmt.Sprintf("tool execution failed: %v", err),
			},
		}
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

// handleListResources handles the resources/list request.
func (s *Server) handleListResources(req *MCPRequest) *MCPResponse {
	resources := []ResourceDefinition{
		{
			URI:         "warp://stats",
			Name:        "Warp-Core Statistics",
			Description: "Store statistics, index configuration, and performance metrics",
			MimeType:    "application/json",
		},
		{
			URI:         "warp://energy",
			Name:        "Energy Profile",
			Description: "Current energy profile, Honey Badger signals, and power telemetry",
			MimeType:    "application/json",
		},
		{
			URI:         "warp://index",
			Name:        "Index Details",
			Description: "Y-index, PCA, quantizer, and refiner component details",
			MimeType:    "application/json",
		},
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]interface{}{"resources": resources},
	}
}

// handleReadResource handles the resources/read request.
func (s *Server) handleReadResource(ctx interface{}, req *MCPRequest) *MCPResponse {
	var params struct {
		URI string `json:"uri"`
	}

	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32602,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}

	handler, ok := s.resources[params.URI]
	if !ok {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32601,
				Message: fmt.Sprintf("resource not found: %s", params.URI),
			},
		}
	}

	result, err := handler(params.URI)
	if err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32603,
				Message: fmt.Sprintf("resource read failed: %v", err),
			},
		}
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

// handleListPrompts handles the prompts/list request.
func (s *Server) handleListPrompts(req *MCPRequest) *MCPResponse {
	prompts := []PromptDefinition{
		{
			Name:        "optimize-retrieval",
			Description: "Optimize Warp-Core search parameters for specific goals (recall, latency, energy)",
			Arguments: []PromptArgument{
				{Name: "goal", Description: "Optimization goal: recall, latency, or energy", Required: true},
				{Name: "budget", Description: "Time (ms) or energy (J) budget", Required: false},
				{Name: "queryType", Description: "Query type: factual, reasoning, creative, etc.", Required: false},
			},
		},
		{
			Name:        "diagnose-context",
			Description: "Diagnose context quality issues and suggest improvements",
			Arguments: []PromptArgument{
				{Name: "query", Description: "Query to diagnose", Required: true},
				{Name: "results", Description: "Current results (doc IDs) for comparison", Required: false},
			},
		},
		{
			Name:        "energy-tuning",
			Description: "Configure energy-aware inference settings (Honey Badger profiles, GPU gates, tau thresholds)",
			Arguments: []PromptArgument{
				{Name: "mode", Description: "Energy mode: performance, balanced, efficiency", Required: true},
				{Name: "gpuBudget", Description: "GPU time budget (ms)", Required: false},
				{Name: "powerLimit", Description: "Power limit (W)", Required: false},
			},
		},
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]interface{}{"prompts": prompts},
	}
}

// handleGetPrompt handles the prompts/get request.
func (s *Server) handleGetPrompt(ctx interface{}, req *MCPRequest) *MCPResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}

	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32602,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}

	handler, ok := s.prompts[params.Name]
	if !ok {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32601,
				Message: fmt.Sprintf("prompt not found: %s", params.Name),
			},
		}
	}

	result, err := handler(params.Arguments)
	if err != nil {
		return &MCPResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &MCPError{
				Code:    -32603,
				Message: fmt.Sprintf("prompt execution failed: %v", err),
			},
		}
	}

	return &MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

// convertCoreResultsToSearchItems converts warpstore results to MCP format.
func convertCoreResultsToSearchItems(results []core.Result, store interface{}) []SearchResultItem {
	items := make([]SearchResultItem, len(results))
	for i, r := range results {
		items[i] = SearchResultItem{
			DocID:    fmt.Sprintf("warp_%d", r.DocID),
			Distance: r.Distance,
			Score:    r.Score,
		}
	}
	return items
}

// calculateQPS calculates queries per second from store stats.
func calculateQPS(totalQueries int64, uptime time.Duration) float64 {
	if uptime.Seconds() == 0 {
		return 0
	}
	return float64(totalQueries) / uptime.Seconds()
}
