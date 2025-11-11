// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import (
	"fmt"
)

// handleStatsResource implements the warp://stats resource.
// Returns comprehensive store statistics, index configuration, and performance metrics.
func (s *Server) handleStatsResource(uri string) (interface{}, error) {
	if uri != "warp://stats" {
		return nil, fmt.Errorf("invalid URI: %s", uri)
	}

	stats := s.GetStats()

	storeMetrics := StoreMetrics{
		TotalVectors:     stats.TotalVectors,
		TotalInserts:     stats.TotalInserts,
		TotalQueries:     stats.TotalQueries,
		MemoryUsageBytes: stats.MemoryUsageBytes,
		StorageSizeBytes: stats.StorageSizeBytes,
		CompressionRatio: stats.CompressionRatio,
	}

	indexInfo := IndexStructureInfo{
		YIndexMode:       stats.YIndexBackend,
		YIndexSize:       int(stats.TotalVectors),
		MaxError:         stats.YIndexMaxError,
		WindowSize:       stats.YIndexWindow,
		QuantizerType:    stats.QuantizerBackend,
		RefinerMode:      stats.RefinerMode,
		CompressionRatio: stats.CompressionRatio,
	}

	configInfo := ConfigInfo{
		StorePath:     s.cfg.WarpStorePath,
		YIndexMode:    stats.YIndexBackend,
		PCAMode:       stats.PCAMode,
		QuantizerType: stats.QuantizerBackend,
		RefinerMode:   stats.RefinerMode,
		CachePolicy:   stats.CachePolicy,
		EnergyMode:    stats.EnergyMode,
		TauAdaptive:   true,                     // Inferred from presence of Tau
		TauFloor:      float32(stats.Tau) * 0.5, // Estimate floor as 50% of current tau
	}

	return &StatsResource{
		StoreStats: storeMetrics,
		IndexInfo:  indexInfo,
		Config:     configInfo,
	}, nil
}

// handleEnergyResource implements the warp://energy resource.
// Returns current energy profile, Honey Badger signals, and power telemetry.
func (s *Server) handleEnergyResource(uri string) (interface{}, error) {
	if uri != "warp://energy" {
		return nil, fmt.Errorf("invalid URI: %s", uri)
	}

	stats := s.GetStats()

	resource := &EnergyResource{
		CurrentProfile: stats.EnergyMode,
		Tau:            stats.Tau,
		GPUEnabled:     s.IsGPUEnabled(),
	}

	// Add Honey Badger signals if telemetry enabled
	if s.cfg.EnableTelemetry {
		resource.Signals = map[string]interface{}{
			"refinement_mode": stats.RefinerMode,
			"tau":             stats.Tau,
		}

		// Generate recommendations based on current state
		resource.Recommendations = []string{}

		if stats.EnergyMode == "performance" && stats.AvgQueryLatency < 10 {
			resource.Recommendations = append(resource.Recommendations,
				"Consider 'balanced' energy mode - query latency is already low")
		}

		if stats.EnergyMode == "efficiency" && stats.AvgQueryLatency > 100 {
			resource.Recommendations = append(resource.Recommendations,
				"Query latency is high - consider 'balanced' or 'performance' mode")
		}

		if !s.IsGPUEnabled() && stats.TotalVectors > 100000 {
			resource.Recommendations = append(resource.Recommendations,
				"Large vector count detected - consider enabling GPU acceleration")
		}
	}

	return resource, nil
}

// handleIndexResource implements the warp://index resource.
// Returns detailed information about Y-index, PCA, quantizer, and refiner components.
func (s *Server) handleIndexResource(uri string) (interface{}, error) {
	if uri != "warp://index" {
		return nil, fmt.Errorf("invalid URI: %s", uri)
	}

	stats := s.GetStats()
	yIndexStats := s.GetYIndexStats()

	yInfo := YIndexInfo{
		Mode:        stats.YIndexBackend,
		Size:        int(stats.TotalVectors),
		MaxError:    stats.YIndexMaxError,
		WindowSize:  stats.YIndexWindow,
		AvgSearchMs: yIndexStats.AvgSearchLatency,
	}

	pcaInfo := PCAInfo{
		Mode:           stats.PCAMode,
		Algorithm:      "oja", // Default, could be oja_fd or batch
		DriftEvents:    0,     // TODO: Add to stats
		AvgTransformMs: 0.1,   // Estimate
	}

	quantizerInfo := QuantizerInfo{
		Type:              stats.QuantizerBackend,
		CompressionRatio:  stats.CompressionRatio,
		CodebookSizeBytes: 0,   // TODO: Add to stats
		AvgDistortion:     0.0, // TODO: Add to stats
	}

	refinerInfo := RefinerInfo{
		Mode:                  stats.RefinerMode,
		AvgRefinementMs:       stats.AvgQueryLatency, // Refinement is part of query
		AvgCandidatesPerQuery: 0,                     // TODO: Add to stats
		GPUDecodes:            0,                     // TODO: Add to stats
	}

	return &IndexResource{
		YIndex:    yInfo,
		PCA:       pcaInfo,
		Quantizer: quantizerInfo,
		Refiner:   refinerInfo,
	}, nil
}
