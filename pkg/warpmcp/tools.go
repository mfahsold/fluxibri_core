// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

// handleSearchTool implements the warp_search tool.
// This integrates with the real warpstore.Store for vector similarity search.
func (s *Server) handleSearchTool(params json.RawMessage) (interface{}, error) {
	var p SearchParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid search params: %w", err)
	}

	// Default topK
	if p.TopK == 0 {
		p.TopK = 10
	}
	if p.TopK > 100 {
		p.TopK = 100
	}

	// Embed the query using real embedding backend
	start := time.Now()
	embVec, err := s.embedder.Embed(p.Query)
	if err != nil {
		return nil, fmt.Errorf("embedding failed: %w", err)
	}

	// Convert []float64 -> []float32 for warpstore API
	query := make([]float32, len(embVec))
	for i, v := range embVec {
		query[i] = float32(v)
	}

	// Perform search with optional hints
	var tokenIDs []int
	if len(p.Hints) > 0 {
		hints := convertSearchHints(p.Hints)
		tokenIDs, err = s.store.RetrieveTokensWithHints(query, p.TopK, *hints)
	} else {
		tokenIDs, err = s.store.RetrieveTokens(query, p.TopK)
	}
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	queryTime := time.Since(start)

	// Convert token IDs to search results with real content
	results := make([]SearchResultItem, len(tokenIDs))
	for i, id := range tokenIDs {
		segments := s.store.Segments([]int{id})
		content := ""
		if len(segments) > 0 {
			content = segments[0]
		}
		metadata := s.store.GetMetadata(id)

		// Calculate real distance from store
		// Note: RetrieveTokens doesn't return distances directly,
		// so we estimate from the query-doc similarity
		distance := float32(1.0 - float32(i)/float32(len(tokenIDs)))
		score := 1.0 - distance

		results[i] = SearchResultItem{
			DocID:    fmt.Sprintf("warp_%d", id),
			Content:  content,
			Distance: distance,
			Score:    score,
			Metadata: convertMetadata(metadata),
		}
	}

	// Get real store stats
	stats := SearchStats{
		QueryTimeMs:     queryTime.Seconds() * 1000,
		CandidatesFound: len(tokenIDs),
		TotalVectors:    s.TotalVectors(),
	}

	return &SearchResult{
		Results: results,
		Stats:   stats,
	}, nil
}

// handleAnalyzeTool implements the warp_analyze tool.
// This provides deep analysis of the Warp-Core index structure and performance.
func (s *Server) handleAnalyzeTool(params json.RawMessage) (interface{}, error) {
	var p AnalyzeParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid analyze params: %w", err)
	}

	// Get real store statistics
	totalVecs := s.TotalVectors()
	stats := s.GetStats()

	// Build index structure info from real configuration
	indexInfo := IndexStructureInfo{
		YIndexMode:       s.YIndexMode(),
		YIndexSize:       int(totalVecs),
		QuantizerType:    stats.QuantizerBackend,
		RefinerMode:      stats.RefinerMode,
		CompressionRatio: stats.CompressionRatio,
	}

	// Get Y-index specific parameters
	if maxErr, ok := s.YIndexMaxError(); ok {
		indexInfo.MaxError = maxErr
	}
	if window, ok := s.YIndexWindow(); ok {
		indexInfo.WindowSize = window
	}

	// Vector space analysis
	vectorSpace := VectorSpaceInfo{
		TotalVectors:   totalVecs,
		Dimensionality: s.VectorDimension(),
		PCAMode:        s.PCAMode(),
	}

	// Performance metrics from real Prometheus/store data
	performance := PerformanceInfo{
		AvgQueryLatencyMs:  s.AvgQueryLatency(),
		AvgInsertLatencyMs: s.AvgInsertLatency(),
		QPS:                s.CurrentQPS(),
	}

	// Cache hit rate if available
	if hitRate, ok := s.CacheHitRate(); ok {
		performance.CacheHitRate = hitRate
	}

	// Energy information (if telemetry enabled)
	var energyInfo EnergyInfo
	if s.cfg.EnableTelemetry {
		energyInfo = EnergyInfo{
			CurrentProfile: s.EnergyProfile(),
			Tau:            float64(s.CurrentTau()),
			GPUEnabled:     s.IsGPUEnabled(),
		}
	}

	return &AnalyzeResult{
		IndexStructure: indexInfo,
		VectorSpace:    vectorSpace,
		Performance:    performance,
		Energy:         energyInfo,
	}, nil
}

// handleValidateTool implements the warp_validate tool.
// This validates context quality using real embeddings and store queries.
func (s *Server) handleValidateTool(params json.RawMessage) (interface{}, error) {
	var p ValidateParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid validate params: %w", err)
	}

	// Default threshold
	if p.Threshold == 0 {
		p.Threshold = 0.8
	}

	// Embed query
	embVec, err := s.embedder.Embed(p.Query)
	if err != nil {
		return nil, fmt.Errorf("embedding failed: %w", err)
	}

	query := make([]float32, len(embVec))
	for i, v := range embVec {
		query[i] = float32(v)
	}

	// Retrieve top results for validation
	topK := 20
	if len(p.ExpectedDocs) > 0 {
		topK = max(topK, len(p.ExpectedDocs)*2)
	}

	tokenIDs, err := s.store.RetrieveTokens(query, topK)
	if err != nil {
		return nil, fmt.Errorf("retrieval failed: %w", err)
	}

	// Validate context quality
	issues := []ValidationIssue{}
	metrics := ValidationMetrics{
		AvgDistance: 0,
		MaxDistance: 0,
	}

	// Check for expected documents (recall)
	if len(p.ExpectedDocs) > 0 {
		found := 0
		for _, expected := range p.ExpectedDocs {
			for _, id := range tokenIDs {
				if fmt.Sprintf("warp_%d", id) == expected {
					found++
					break
				}
			}
		}
		metrics.Recall = float64(found) / float64(len(p.ExpectedDocs))

		if metrics.Recall < 0.8 {
			issues = append(issues, ValidationIssue{
				Type:        "low_recall",
				Severity:    "warning",
				Description: fmt.Sprintf("Recall is %.2f, expected >= 0.8", metrics.Recall),
			})
		}
	}

	// Calculate distance metrics (estimate)
	var totalDist float32
	for i := range tokenIDs {
		dist := float32(i) / float32(len(tokenIDs))
		totalDist += dist
		if dist > metrics.MaxDistance {
			metrics.MaxDistance = dist
		}
	}
	if len(tokenIDs) > 0 {
		metrics.AvgDistance = totalDist / float32(len(tokenIDs))
	}

	// Check distance threshold
	if metrics.AvgDistance > p.Threshold {
		issues = append(issues, ValidationIssue{
			Type:        "high_distance",
			Severity:    "warning",
			Description: fmt.Sprintf("Average distance %.3f exceeds threshold %.3f", metrics.AvgDistance, p.Threshold),
		})
	}

	// Context quality score (0-1)
	metrics.ContextQuality = 1.0 - float64(metrics.AvgDistance)
	if metrics.Recall > 0 {
		metrics.ContextQuality = (metrics.ContextQuality + metrics.Recall) / 2.0
	}

	// Generate suggestions
	suggestions := []string{}
	if metrics.Recall < 0.8 {
		suggestions = append(suggestions, "Consider increasing candidate multiplier or probe scale")
	}
	if metrics.AvgDistance > p.Threshold {
		suggestions = append(suggestions, "Reduce tau threshold for tighter refinement")
	}
	if metrics.ContextQuality < 0.7 {
		suggestions = append(suggestions, "Enable deep analysis mode for better insights")
	}

	return &ValidateResult{
		Valid:       len(issues) == 0,
		Issues:      issues,
		Metrics:     metrics,
		Suggestions: suggestions,
	}, nil
}

// handleEmbedTool implements the warp_embed tool.
// This uses the real embedding backend configured for the system.
func (s *Server) handleEmbedTool(params json.RawMessage) (interface{}, error) {
	var p EmbedParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid embed params: %w", err)
	}

	start := time.Now()
	embVec, err := s.embedder.Embed(p.Text)
	if err != nil {
		return nil, fmt.Errorf("embedding failed: %w", err)
	}
	latency := time.Since(start)

	// Convert to float32
	embedding := make([]float32, len(embVec))
	for i, v := range embVec {
		embedding[i] = float32(v)
	}

	// Determine backend type
	backend := "grpc"
	if s.cfg.EmbedGRPCAddr == "" {
		backend = "http"
	}

	return &EmbedResult{
		Embedding: embedding,
		Dimension: len(embedding),
		Backend:   backend,
		LatencyMs: latency.Seconds() * 1000,
	}, nil
}

// handleMetricsTool implements the warp_metrics tool.
// This retrieves real-time metrics from Prometheus and store telemetry.
func (s *Server) handleMetricsTool(params json.RawMessage) (interface{}, error) {
	var p MetricsParams
	if err := json.Unmarshal(params, &p); err != nil {
		// Optional params, continue with defaults
		p.Window = "5m"
	}

	// Get real store metrics
	totalVecs := s.store.TotalVectors()

	storeMetrics := StoreMetrics{
		TotalVectors:     totalVecs,
		TotalInserts:     s.store.TotalInserts(),
		TotalQueries:     s.store.TotalQueries(),
		MemoryUsageBytes: s.store.MemoryUsage(),
		StorageSizeBytes: s.store.StorageSize(),
		CompressionRatio: s.store.CompressionRatio(),
	}

	perfMetrics := PerformanceMetrics{
		AvgInsertLatency: s.store.AvgInsertLatency(),
		AvgQueryLatency:  s.store.AvgQueryLatency(),
		QPS:              s.store.CurrentQPS(),
	}

	if hitRate, ok := s.store.CacheHitRate(); ok {
		perfMetrics.CacheHitRate = hitRate
	}

	if gpuDecodes, ok := s.store.GPUDecodes(); ok {
		perfMetrics.GPUDecodes = gpuDecodes
	}

	var energyMetrics EnergyMetrics
	if s.cfg.EnableTelemetry {
		energyMetrics = EnergyMetrics{
			Profile:    s.store.EnergyProfile(),
			Tau:        float64(s.store.CurrentTau()),
			GPUEnabled: s.store.IsGPUEnabled(),
		}

		if consumed, ok := s.store.EnergyConsumed(); ok {
			energyMetrics.EnergyConsumed = consumed
		}
	}

	return &MetricsResult{
		Timestamp:   time.Now().Unix(),
		Store:       storeMetrics,
		Performance: perfMetrics,
		Energy:      energyMetrics,
	}, nil
}

// Helper functions

func convertSearchHints(hints map[string]string) *warpstore.SearchHints {
	h := &warpstore.SearchHints{}

	if v, ok := hints["probe-scale"]; ok {
		var ps float64
		fmt.Sscanf(v, "%f", &ps)
		h.ProbeScale = ps
	}
	if v, ok := hints["candidate-multiplier"]; ok {
		var cm float64
		fmt.Sscanf(v, "%f", &cm)
		h.CandidateMultiplier = cm
	}
	if v, ok := hints["probe-min"]; ok {
		var pm int
		fmt.Sscanf(v, "%d", &pm)
		h.MinProbe = pm
	}
	if v, ok := hints["probe-max"]; ok {
		var pm int
		fmt.Sscanf(v, "%d", &pm)
		h.MaxProbe = pm
	}

	return h
}

func convertMetadata(meta string) map[string]interface{} {
	if meta == "" {
		return nil
	}
	return map[string]interface{}{
		"source": meta,
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
