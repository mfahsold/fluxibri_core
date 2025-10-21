// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// AnalysisService implements the Analysis gRPC service
type AnalysisService struct {
	UnimplementedAnalysisServer

	ctx                  context.Context
	logger               *zap.Logger
	roadmapPlanner       *RoadmapPlanner
	energyValidator      *EnergyValidator
	competitiveAnalyzer  *CompetitiveAnalyzer
	warpstoreClient      *WarpstoreClient  // Live Warp-Core client
	embeddingEngine      *EmbeddingEngine
	optimizationEngine   *OptimizationEngine
	contextValidator     *ContextValidator
}

// NewAnalysisService creates a new analysis service
func NewAnalysisService(ctx context.Context, logger *zap.Logger) (*AnalysisService, error) {
	roadmapPlanner, err := NewRoadmapPlanner(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create roadmap planner: %w", err)
	}

	energyValidator, err := NewEnergyValidator(ctx, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create energy validator: %w", err)
	}

	competitiveAnalyzer, err := NewCompetitiveAnalyzer(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create competitive analyzer: %w", err)
	}

	// Live components (optional dependencies)
	warpstoreClient := NewWarpstoreClient(logger)
	embeddingEngine := NewEmbeddingEngine(logger)
	optimizationEngine := NewOptimizationEngine(logger, roadmapPlanner)
	contextValidator := NewContextValidator(logger)

	// Wire up inter-component dependencies
	optimizationEngine.SetWarpstoreClient(warpstoreClient)
	contextValidator.SetWarpstoreClient(warpstoreClient)
	contextValidator.SetEmbeddingEngine(embeddingEngine)

	return &AnalysisService{
		ctx:                 ctx,
		logger:              logger,
		roadmapPlanner:      roadmapPlanner,
		energyValidator:     energyValidator,
		competitiveAnalyzer: competitiveAnalyzer,
		warpstoreClient:     warpstoreClient,
		embeddingEngine:     embeddingEngine,
		optimizationEngine:  optimizationEngine,
		contextValidator:    contextValidator,
	}, nil
}

// AnalyzeImplementationRoadmap analyzes the implementation roadmap
func (s *AnalysisService) AnalyzeImplementationRoadmap(
	ctx context.Context,
	req *RoadmapRequest,
) (*RoadmapResponse, error) {
	s.logger.Info("AnalyzeImplementationRoadmap called",
		zap.Strings("filters", req.Filter),
		zap.Bool("include_metrics", req.IncludeMetrics),
	)

	tasks, err := s.roadmapPlanner.AnalyzeTasks(ctx, req.Filter, req.EstimateEffort)
	if err != nil {
		s.logger.Error("Failed to analyze roadmap tasks", zap.Error(err))
		return nil, fmt.Errorf("failed to analyze roadmap: %w", err)
	}

	var metrics *RoadmapMetrics
	if req.IncludeMetrics {
		metrics = computeRoadmapMetrics(tasks)
	}

	return &RoadmapResponse{
		Tasks:        tasks,
		Metrics:      metrics,
		AnalysisDate: time.Now().Format(time.RFC3339),
		DataSource:   "combined",
	}, nil
}

// ValidateEnergyModel validates the energy model assumptions
func (s *AnalysisService) ValidateEnergyModel(
	ctx context.Context,
	req *EnergyValidationRequest,
) (*EnergyValidationResponse, error) {
	s.logger.Info("ValidateEnergyModel called",
		zap.String("hardware_profile", req.HardwareProfile),
		zap.Int32("test_vectors", req.TestVectors),
	)

	resp, err := s.energyValidator.Validate(ctx, req)
	if err != nil {
		s.logger.Error("Failed to validate energy model", zap.Error(err))
		return nil, fmt.Errorf("failed to validate energy model: %w", err)
	}

	resp.ValidationDate = time.Now().Format(time.RFC3339)
	return resp, nil
}

// CompetitiveAnalysis analyzes competitive positioning
func (s *AnalysisService) CompetitiveAnalysis(
	ctx context.Context,
	req *CompetitiveAnalysisRequest,
) (*CompetitiveAnalysisResponse, error) {
	s.logger.Info("CompetitiveAnalysis called",
		zap.String("analysis_type", req.AnalysisType),
		zap.Strings("competitors", req.Competitors),
	)

	resp, err := s.competitiveAnalyzer.Analyze(ctx, req)
	if err != nil {
		s.logger.Error("Failed to analyze competitive positioning", zap.Error(err))
		return nil, fmt.Errorf("failed to analyze competitive positioning: %w", err)
	}

	resp.AnalysisDate = time.Now().Format(time.RFC3339)
	return resp, nil
}

// ============================================================================
// Live Tools (4-6): Query Warp-Core Instance
// ============================================================================

// QueryVectorStore queries a live Warp-Core instance
func (s *AnalysisService) QueryVectorStore(
	ctx context.Context,
	req *QueryVectorStoreRequest,
) (*QueryVectorStoreResponse, error) {
	s.logger.Info("QueryVectorStore called",
		zap.String("instance_addr", req.InstanceAddr),
		zap.Int32("k", req.K),
	)

	resp, err := s.warpstoreClient.Query(ctx, req)
	if err != nil {
		s.logger.Error("Failed to query vector store", zap.Error(err))
		return nil, fmt.Errorf("failed to query vector store: %w", err)
	}

	return resp, nil
}

// EmbedDocuments embeds documents using a vectorization service
func (s *AnalysisService) EmbedDocuments(
	ctx context.Context,
	req *EmbedDocumentsRequest,
) (*EmbedDocumentsResponse, error) {
	s.logger.Info("EmbedDocuments called",
		zap.Int("text_count", len(req.Texts)),
		zap.String("model", req.Model),
	)

	resp, err := s.embeddingEngine.Embed(ctx, req)
	if err != nil {
		s.logger.Error("Failed to embed documents", zap.Error(err))
		return nil, fmt.Errorf("failed to embed documents: %w", err)
	}

	return resp, nil
}

// InspectStoreMetrics retrieves live metrics from a Warp-Core instance
func (s *AnalysisService) InspectStoreMetrics(
	ctx context.Context,
	req *InspectStoreMetricsRequest,
) (*InspectStoreMetricsResponse, error) {
	s.logger.Info("InspectStoreMetrics called",
		zap.String("instance_addr", req.InstanceAddr),
		zap.Bool("include_breakdown", req.IncludeBreakdown),
	)

	resp, err := s.warpstoreClient.InspectMetrics(ctx, req)
	if err != nil {
		s.logger.Error("Failed to inspect store metrics", zap.Error(err))
		return nil, fmt.Errorf("failed to inspect store metrics: %w", err)
	}

	return resp, nil
}

// ============================================================================
// Hybrid Tools (7-8): Combine Static + Live Analysis
// ============================================================================

// OptimizeRetrievalPipeline suggests optimizations for the retrieval pipeline
func (s *AnalysisService) OptimizeRetrievalPipeline(
	ctx context.Context,
	req *OptimizeRetrievalRequest,
) (*OptimizeRetrievalResponse, error) {
	s.logger.Info("OptimizeRetrievalPipeline called",
		zap.String("instance_addr", req.InstanceAddr),
		zap.String("constraint", req.Constraint),
		zap.Float32("target", req.Target),
	)

	resp, err := s.optimizationEngine.Optimize(ctx, req)
	if err != nil {
		s.logger.Error("Failed to optimize retrieval pipeline", zap.Error(err))
		return nil, fmt.Errorf("failed to optimize retrieval pipeline: %w", err)
	}

	resp.AnalysisDate = time.Now().Format(time.RFC3339)
	return resp, nil
}

// ValidateContextQuality validates the quality of context search results
func (s *AnalysisService) ValidateContextQuality(
	ctx context.Context,
	req *ValidateContextRequest,
) (*ValidateContextResponse, error) {
	s.logger.Info("ValidateContextQuality called",
		zap.String("instance_addr", req.InstanceAddr),
		zap.Int("sample_queries", len(req.SampleQueries)),
	)

	resp, err := s.contextValidator.Validate(ctx, req)
	if err != nil {
		s.logger.Error("Failed to validate context quality", zap.Error(err))
		return nil, fmt.Errorf("failed to validate context quality: %w", err)
	}

	resp.AnalysisDate = time.Now().Format(time.RFC3339)
	return resp, nil
}

// computeRoadmapMetrics computes aggregate metrics from tasks
func computeRoadmapMetrics(tasks []*RoadmapTask) *RoadmapMetrics {
	var totalEstimated, totalCompleted int32
	var completedCount, inProgressCount, pendingCount int32

	for _, task := range tasks {
		totalEstimated += int32(task.EstimatedDays)
		totalCompleted += int32(task.CompletionPercent * float32(task.EstimatedDays) / 100)

		switch task.Status {
		case "completed":
			completedCount++
		case "in_progress":
			inProgressCount++
		case "pending":
			pendingCount++
		}
	}

	var overallPercent float32
	if totalEstimated > 0 {
		overallPercent = float32(totalCompleted) / float32(totalEstimated) * 100
	}

	return &RoadmapMetrics{
		OverallCompletionPercent: overallPercent,
		TotalTasks:              int32(len(tasks)),
		CompletedTasks:          completedCount,
		InProgressTasks:         inProgressCount,
		PendingTasks:            pendingCount,
		TotalEstimatedDays:      totalEstimated,
		DaysCompleted:           totalCompleted,
	}
}
