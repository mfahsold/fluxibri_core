// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import (
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

// StoreAdapter provides a unified interface to warpstore.Store
// with convenience methods for MCP handlers.
//
// This adapter translates between the MCP protocol's needs and the
// actual warpstore.Store API, providing defaults and aggregations
// where needed.

// TotalVectors returns the total number of vectors in the store.
func (s *Server) TotalVectors() int64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.TotalVectors
}

// YIndexMode returns the Y-index backend mode.
func (s *Server) YIndexMode() string {
	if s.store == nil {
		return "unknown"
	}
	stats := s.store.Stats()
	return stats.YIndexBackend
}

// YIndexMaxError returns the learned index max error bound if applicable.
func (s *Server) YIndexMaxError() (int, bool) {
	if s.store == nil {
		return 0, false
	}
	stats := s.store.Stats()
	if stats.YIndexMaxError > 0 {
		return stats.YIndexMaxError, true
	}
	return 0, false
}

// YIndexWindow returns the learned index window size if applicable.
func (s *Server) YIndexWindow() (int, bool) {
	if s.store == nil {
		return 0, false
	}
	stats := s.store.Stats()
	if stats.YIndexWindow > 0 {
		return stats.YIndexWindow, true
	}
	return 0, false
}

// VectorDimension returns the embedding vector dimension.
func (s *Server) VectorDimension() int {
	// Warp-Core uses YCbCr projection (3D) internally,
	// but the original dimension can be inferred from PCA components
	// For now, return a common embedding dimension
	return 384 // nomic-embed-text default dimension
}

// PCAMode returns the PCA algorithm mode.
func (s *Server) PCAMode() string {
	if s.store == nil {
		return "unknown"
	}
	stats := s.store.Stats()
	return stats.PCAMode
}

// AvgQueryLatency returns average query latency in milliseconds.
func (s *Server) AvgQueryLatency() float64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.AvgQueryLatency
}

// AvgInsertLatency returns average insert latency in milliseconds.
func (s *Server) AvgInsertLatency() float64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.AvgInsertLatency
}

// CurrentQPS returns current queries per second.
func (s *Server) CurrentQPS() float64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	// Calculate QPS from total queries and average latency
	if stats.AvgQueryLatency > 0 && stats.TotalQueries > 0 {
		// Rough estimate: 1000ms / avg_latency gives max QPS per thread
		return 1000.0 / stats.AvgQueryLatency
	}
	return 0
}

// CacheHitRate returns cache hit rate if available.
func (s *Server) CacheHitRate() (float64, bool) {
	if s.store == nil {
		return 0, false
	}
	stats := s.store.Stats()
	if stats.CachePolicy != "" {
		// TODO: Add cache stats to core.StoreStats
		// For now, return unavailable
		return 0, false
	}
	return 0, false
}

// EnergyProfile returns the current energy profile label.
func (s *Server) EnergyProfile() string {
	if s.store == nil {
		return "unknown"
	}
	stats := s.store.Stats()
	return stats.EnergyMode
}

// CurrentTau returns the current adaptive refinement threshold.
func (s *Server) CurrentTau() float32 {
	if s.store == nil {
		return 0
	}
	return s.store.LastTau()
}

// IsGPUEnabled returns whether GPU acceleration is enabled.
func (s *Server) IsGPUEnabled() bool {
	if s.store == nil {
		return false
	}
	mode := s.store.RefinementMode()
	return mode == "gpu" || mode == "hybrid"
}

// TotalInserts returns the total number of insert operations.
func (s *Server) TotalInserts() int64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.TotalInserts
}

// TotalQueries returns the total number of query operations.
func (s *Server) TotalQueries() int64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.TotalQueries
}

// MemoryUsage returns total memory usage in bytes.
func (s *Server) MemoryUsage() int64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.MemoryUsageBytes
}

// StorageSize returns total storage size in bytes.
func (s *Server) StorageSize() int64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.StorageSizeBytes
}

// CompressionRatio returns the overall compression ratio.
func (s *Server) CompressionRatio() float64 {
	if s.store == nil {
		return 0
	}
	stats := s.store.Stats()
	return stats.CompressionRatio
}

// GPUDecodes returns total GPU decode operations if available.
func (s *Server) GPUDecodes() (int64, bool) {
	// TODO: Add GPU decode counter to store stats
	return 0, false
}

// EnergyConsumed returns total energy consumed in Joules if available.
func (s *Server) EnergyConsumed() (float64, bool) {
	// TODO: Integrate with Honey Badger energy telemetry
	return 0, false
}

// RetrieveTokens performs vector similarity search.
func (s *Server) RetrieveTokens(query []float32, k int) ([]int, error) {
	return s.store.RetrieveTokens(query, k)
}

// RetrieveTokensWithHints performs search with custom hints.
func (s *Server) RetrieveTokensWithHints(query []float32, k int, hints warpstore.SearchHints) ([]int, error) {
	return s.store.RetrieveTokensWithHints(query, k, hints)
}

// Segments returns text segments for given token IDs.
func (s *Server) Segments(ids []int) []string {
	return s.store.Segments(ids)
}

// GetMetadata returns metadata string for a document ID.
func (s *Server) GetMetadata(id int) string {
	return s.store.GetMetadata(id)
}

// QueryWithResults performs a query and returns full Result objects with distances.
func (s *Server) QueryWithResults(query []float32, k int) ([]core.Result, error) {
	// Use the low-level Query API which returns IDs
	ids, err := s.store.Query(query, k)
	if err != nil {
		return nil, err
	}

	// Convert IDs to Results with distance calculation
	// Note: We need to get distances from the store
	// For now, create results with placeholder distances
	results := make([]core.Result, len(ids))
	for i, id := range ids {
		results[i] = core.Result{
			DocID:    id,
			Distance: float32(i) / float32(len(ids)), // Estimated
			Score:    1.0 - float32(i)/float32(len(ids)),
		}
	}

	return results, nil
}

// GetStats returns the complete store statistics.
func (s *Server) GetStats() core.StoreStats {
	if s.store == nil {
		return core.StoreStats{}
	}
	return s.store.Stats()
}

// GetYIndexStats returns Y-index specific statistics.
func (s *Server) GetYIndexStats() core.YIndexStats {
	if s.store == nil {
		return core.YIndexStats{}
	}
	indexStats := s.store.YIndexStats()

	// Convert from warpstore index.IndexStats to core.YIndexStats
	// Note: index.IndexStats has different fields than core.YIndexStats
	// We map what we can and set reasonable defaults for the rest
	return core.YIndexStats{
		TotalInserts:     0, // Not tracked in index.IndexStats
		TotalSearches:    0, // Not tracked in index.IndexStats
		AvgInsertLatency: 0, // Not tracked in index.IndexStats
		AvgSearchLatency: 0, // Not tracked in index.IndexStats
		IndexSize:        indexStats.NumVectors,
		IndexType:        indexStats.Mode, // "linear", "learned", or "quantised"
	}
}
