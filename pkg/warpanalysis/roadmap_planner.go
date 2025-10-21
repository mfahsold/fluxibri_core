// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"
)

// RoadmapPlanner analyzes the implementation roadmap
type RoadmapPlanner struct {
	logger *zap.Logger
	repoRoot string
	tasks  map[string]*RoadmapTask
}

// NewRoadmapPlanner creates a new roadmap planner
func NewRoadmapPlanner(logger *zap.Logger) (*RoadmapPlanner, error) {
	// Find repo root (look for go.mod)
	repoRoot, err := findRepoRoot()
	if err != nil {
		return nil, fmt.Errorf("failed to find repo root: %w", err)
	}

	planner := &RoadmapPlanner{
		logger:   logger,
		repoRoot: repoRoot,
		tasks:    make(map[string]*RoadmapTask),
	}

	// Initialize default roadmap tasks
	planner.initializeDefaultTasks()

	return planner, nil
}

// AnalyzeTasks analyzes the roadmap tasks
func (rp *RoadmapPlanner) AnalyzeTasks(ctx context.Context, filters []string, estimateEffort bool) ([]*RoadmapTask, error) {
	rp.logger.Debug("Analyzing roadmap tasks", zap.Strings("filters", filters))

	// Parse test files to estimate implementation coverage
	coverage, err := rp.analyzeTestCoverage(ctx)
	if err != nil {
		rp.logger.Warn("Failed to analyze test coverage", zap.Error(err))
		// Continue with default estimates
	}

	// Analyze documentation for completion status
	docStatus, err := rp.analyzeDocumentation(ctx)
	if err != nil {
		rp.logger.Warn("Failed to analyze documentation", zap.Error(err))
	}

	// Apply analysis results to tasks
	rp.updateTasksFromAnalysis(coverage, docStatus)

	// Filter tasks
	var results []*RoadmapTask
	for _, task := range rp.tasks {
		if matchesFilter(task.Status, filters) {
			results = append(results, task)
		}
	}

	return results, nil
}

// analyzeTestCoverage scans test files to estimate implementation progress
func (rp *RoadmapPlanner) analyzeTestCoverage(ctx context.Context) (map[string]float32, error) {
	coverage := make(map[string]float32)

	// Scan pkg/warpstore for test files
	warpstorePath := filepath.Join(rp.repoRoot, "pkg", "warpstore")
	entries, err := os.ReadDir(warpstorePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read warpstore directory: %w", err)
	}

	var testCount, totalCount int
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_test.go") {
			testCount++
		}
		if strings.HasSuffix(entry.Name(), ".go") {
			totalCount++
		}
	}

	if totalCount > 0 {
		coverage["warpstore"] = float32(testCount) / float32(totalCount) * 100
	}

	// Scan pkg/memvid
	memvidPath := filepath.Join(rp.repoRoot, "pkg", "memvid")
	entries, err = os.ReadDir(memvidPath)
	if err == nil {
		testCount, totalCount = 0, 0
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), "_test.go") {
				testCount++
			}
			if strings.HasSuffix(entry.Name(), ".go") {
				totalCount++
			}
		}
		if totalCount > 0 {
			coverage["memvid"] = float32(testCount) / float32(totalCount) * 100
		}
	}

	return coverage, nil
}

// analyzeDocumentation checks documentation for task descriptions
func (rp *RoadmapPlanner) analyzeDocumentation(ctx context.Context) (map[string]string, error) {
	status := make(map[string]string)

	docPath := filepath.Join(rp.repoRoot, "docs", "technical", "concepts")
	entries, err := os.ReadDir(docPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read docs directory: %w", err)
	}

	for _, entry := range entries {
		if strings.Contains(entry.Name(), "Warp") {
			// Document exists, likely implementation exists
			status[entry.Name()] = "in_progress"
		}
	}

	return status, nil
}

// updateTasksFromAnalysis updates task status based on analysis
func (rp *RoadmapPlanner) updateTasksFromAnalysis(coverage map[string]float32, docStatus map[string]string) {
	// Update streaming PCA task based on test coverage
	if pct, ok := coverage["warpstore"]; ok && pct > 50 {
		rp.tasks["streaming_pca"].CompletionPercent = pct
		rp.tasks["streaming_pca"].Status = "in_progress"
	}

	// Update memvid tasks
	if pct, ok := coverage["memvid"]; ok && pct > 50 {
		rp.tasks["gpu_decode"].CompletionPercent = pct
		rp.tasks["gpu_decode"].Status = "in_progress"
	}
}

// initializeDefaultTasks sets up the default roadmap
func (rp *RoadmapPlanner) initializeDefaultTasks() {
	rp.tasks = map[string]*RoadmapTask{
		// Phase 1: Core Infrastructure
		"streaming_pca": {
			Id:                 "streaming_pca",
			Title:              "Streaming PCA + Memvid encode",
			Description:        "Implement streaming PCA updates with memvid video compression",
			Status:             "completed",
			CompletionPercent:  100,
			EstimatedDays:      5,
			Dependencies:       []string{},
			RiskLevel:          "low",
			RiskNotes:          "Core foundation, already implemented",
		},
		"pq_refinement": {
			Id:                 "pq_refinement",
			Title:              "PQ/AVQ refinement & raw rerank",
			Description:        "Implement product quantization and asymmetric vector quantization refinement",
			Status:             "completed",
			CompletionPercent:  100,
			EstimatedDays:      4,
			Dependencies:       []string{"streaming_pca"},
			RiskLevel:          "low",
			RiskNotes:          "Well-tested refinement pipeline",
		},

		// Phase 2: GPU Integration
		"gpu_decode": {
			Id:                 "gpu_decode",
			Title:              "GPU scratch pool & NVML integration",
			Description:        "Implement GPU memory management with NVIDIA telemetry",
			Status:             "completed",
			CompletionPercent:  100,
			EstimatedDays:      6,
			Dependencies:       []string{"pq_refinement"},
			RiskLevel:          "medium",
			RiskNotes:          "GPU-specific; may need tuning per hardware",
		},
		"hnsw_frontend": {
			Id:                 "hnsw_frontend",
			Title:              "HNSW graph frontend integration",
			Description:        "Integrate HNSW graph-based indexing as frontend to IVF",
			Status:             "in_progress",
			CompletionPercent:  75,
			EstimatedDays:      5,
			Dependencies:       []string{"gpu_decode"},
			RiskLevel:          "medium",
			RiskNotes:          "Recall sweeps and benchmarking pending",
		},

		// Phase 3: Energy & Optimization
		"duplicate_detection": {
			Id:                 "duplicate_detection",
			Title:              "Duplicate analytics & guardrails",
			Description:        "Hash-based duplicate detection for swollen IVF lists",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      4,
			Dependencies:       []string{"pq_refinement"},
			RiskLevel:          "low",
			RiskNotes:          "Well-scoped, affects recall preservation",
		},
		"adaptive_thresholds": {
			Id:                 "adaptive_thresholds",
			Title:              "Adaptive confidence thresholds",
			Description:        "Machine-learned confidence thresholds for refinement decisions",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      6,
			Dependencies:       []string{"hnsw_frontend"},
			RiskLevel:          "high",
			RiskNotes:          "Requires calibration harness; complex ML tuning",
		},
		"llm_memory_cotraining": {
			Id:                 "llm_memory_cotraining",
			Title:              "LLM memory co-training",
			Description:        "Integrate retrieval signals with KV-cache warming",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      8,
			Dependencies:       []string{"adaptive_thresholds"},
			RiskLevel:          "high",
			RiskNotes:          "Exploratory; architecture changes needed",
		},

		// Phase 4: Advanced Compression
		"advanced_compression": {
			Id:                 "advanced_compression",
			Title:              "4-bit quantization & OPQ rotations",
			Description:        "Implement 4-bit quantization (ICMLA 2024) and optimized PQ rotations",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      5,
			Dependencies:       []string{"pq_refinement"},
			RiskLevel:          "medium",
			RiskNotes:          "Must maintain GPU decode efficiency",
		},

		// Phase 5: Graph & RL Integration
		"graph_retrieval": {
			Id:                 "graph_retrieval",
			Title:              "Graph-structured retrieval",
			Description:        "Extend memgraph for semantic relationship traversal",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      6,
			Dependencies:       []string{"llm_memory_cotraining"},
			RiskLevel:          "high",
			RiskNotes:          "Complex graph operations; performance critical",
		},
		"rl_scheduling": {
			Id:                 "rl_scheduling",
			Title:              "RL-driven scheduling policies",
			Description:        "Train Gym-style environment for adaptive query routing",
			Status:             "pending",
			CompletionPercent:  0,
			EstimatedDays:      10,
			Dependencies:       []string{"adaptive_thresholds"},
			RiskLevel:          "high",
			RiskNotes:          "Experimental; may require new infrastructure",
		},
	}
}

// matchesFilter checks if a status matches any of the provided filters
func matchesFilter(status string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, f := range filters {
		if strings.EqualFold(f, status) {
			return true
		}
	}
	return false
}

// findRepoRoot searches for the repository root (go.mod)
func findRepoRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(cwd, "go.mod")); err == nil {
			return cwd, nil
		}
		parent := filepath.Dir(cwd)
		if parent == cwd {
			return "", fmt.Errorf("repository root not found")
		}
		cwd = parent
	}
}
