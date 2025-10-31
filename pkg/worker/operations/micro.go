// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides micro worker operations for latent reasoning.
// This extracts the complex latent reasoning logic from worker_micro main.go
// into a focused, testable implementation of the WorkerOperations interface.
package operations

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latentpanel"
)

// MicroOperations implements WorkerOperations for latent reasoning tasks.
// This handles Perceiver-lite operations, latent decoding, and dynamics rollouts.
type MicroOperations struct {
	// Core components
	latentClient pb.LatentPanelOpsClient
	perceiver    *latent.PerceiverLite
	dynamics     *LatentDynamics
	runner       latent.ModelRunner
	vectorDim    int

	// Configuration
	latentSize int
	config     WorkerConfig
}

// NewMicroOperations creates a new micro operations handler.
func NewMicroOperations() *MicroOperations {
	return &MicroOperations{
		latentSize: viper.GetInt("LATENT_MODEL_SIZE"),       // From Viper (default: 32)
		vectorDim:  viper.GetInt("LATENT_MODEL_VECTOR_DIM"), // From Viper (default: 256)
	}
}

// Setup initializes the micro operations with latent services.
func (m *MicroOperations) Setup(ctx context.Context, cfg WorkerConfig) error {
	m.config = cfg

	// Connect to latent reasoner service (from Viper config with defaults from init.go - WRK-CF-004)
	latentHost := viper.GetString("LATENT_REASONER_HOST")
	if latentHost == "" {
		latentHost = "localhost" // This should not happen, but safety fallback
	}
	latentPort := viper.GetString("LATENT_REASONER_PORT")
	if latentPort == "" {
		latentPort = "5001" // This should not happen, but safety fallback
	}

	latentTarget := latentHost + ":" + latentPort
	conn, err := grpc.Dial(latentTarget, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to connect to latent reasoner: %w", err)
	}

	m.latentClient = pb.NewLatentPanelOpsClient(conn)

	// Configure latent dimensions
	m.latentSize, m.vectorDim = m.latentConfigFromEnv(32, 256)

	// Initialize perceiver
	m.perceiver = latent.NewPerceiverLite(m.latentSize, m.vectorDim)
	m.dynamics = NewLatentDynamics(m.perceiver, 3)

	// Load model runner (optional, falls back to perceiver-lite)
	m.runner, err = m.loadModelRunnerFromEnv(m.latentSize, m.vectorDim)
	if err != nil {
		logging.Logger.Sugar().Warnf("Failed to load latent model runner: %v", err)
		// This is not fatal - we'll use fallback perceiver-lite
	}

	logging.Logger.Sugar().Infow("MicroOperations setup complete",
		"tier", cfg.Tier,
		"latent_size", m.latentSize,
		"vector_dim", m.vectorDim,
		"has_runner", m.runner != nil,
	)

	return nil
}

// ProcessJob handles a micro job request.
func (m *MicroOperations) ProcessJob(ctx context.Context, job Job) (*Result, error) {
	start := time.Now()

	// Validate job
	if err := ValidateJob(job); err != nil {
		return &Result{
			Success:   false,
			Error:     err.Error(),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	// Route to appropriate handler based on operation
	switch job.Operation {
	case "perceiver_refine":
		return m.handlePerceiverRefine(ctx, job, start)
	case "latent_decode":
		return m.handleLatentDecode(ctx, job, start)
	case "dynamics_rollout":
		return m.handleDynamicsRollout(ctx, job, start)
	default:
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     fmt.Sprintf("unknown operation: %s", job.Operation),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, ErrUnknownOperation
	}
}

// Shutdown cleans up micro operations resources.
func (m *MicroOperations) Shutdown(ctx context.Context) error {
	// Close latent client connection
	if m.latentClient != nil {
		// gRPC connections are typically closed by the calling code
		logging.Logger.Sugar().Debug("MicroOperations shutdown complete")
	}
	return nil
}

// Helper methods for each operation type

func (m *MicroOperations) handlePerceiverRefine(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}

	exportReq := &pb.ExportRequest{SessionId: sessionID, IncludeMetadata: true}
	exportResp, err := m.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &Result{
			JobID:     job.JobID,
			SessionID: sessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     fmt.Sprintf("failed to export panel: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	inputVectors := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		inputVectors[i] = vec.Values
	}

	// Project vectors if needed
	if len(inputVectors) > 0 && m.vectorDim > 0 {
		if len(inputVectors[0]) != m.vectorDim {
			projected, projErr := latent.ProjectVectors(inputVectors, m.vectorDim)
			if projErr != nil {
				return &Result{
					Success:   false,
					Error:     fmt.Sprintf("projection failed: %v", projErr),
					Duration:  time.Since(start).Nanoseconds(),
					Timestamp: time.Now(),
				}, projErr
			}
			inputVectors = projected
		}
	}

	var (
		refined    [][]float32
		provider   = "fallback"
		confidence = float32(0.8)
	)

	// Try ONNX runner first if available
	if m.runner != nil {
		inferenceStart := time.Now()
		if result, runErr := m.runner.Refine(ctx, inputVectors); runErr != nil {
			logging.Logger.Sugar().Warnf("PerceiverRefine runner failed: %v; falling back to heuristic", runErr)
			latent.RecordReasoningFallback("refine")
		} else if len(result) > 0 {
			refined = result
			provider = "onnx"
			confidence = 0.92
			latent.RecordReasoningSuccess("refine", time.Since(inferenceStart))
		}
	}

	// Fallback to perceiver-lite if needed
	if len(refined) == 0 {
		refined, err = m.perceiver.Refine(inputVectors)
		if err != nil {
			return &Result{
				Success:   false,
				Error:     fmt.Sprintf("perceiver refinement failed: %v", err),
				Duration:  time.Since(start).Nanoseconds(),
				Timestamp: time.Now(),
			}, err
		}
		if m.runner != nil {
			latent.RecordReasoningFallback("refine")
		}
	}

	logging.Logger.Sugar().Infof("PerceiverRefine: session=%s provider=%s input=%d refined=%d latency=%v",
		sessionID, provider, len(inputVectors), len(refined), time.Since(start))

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"input_vectors":   len(inputVectors),
			"refined_vectors": len(refined),
			"latent_array":    m.perceiver.LatentSize(),
			"provider":        provider,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: confidence,
		Timestamp:  time.Now(),
	}, nil
}

func (m *MicroOperations) handleLatentDecode(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	question := job.GetPayloadString("question")

	exportReq := &pb.ExportRequest{SessionId: sessionID, IncludeMetadata: true}
	exportResp, err := m.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("failed to export refined panel: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	refinedVectors := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		refinedVectors[i] = vec.Values
	}

	// Project vectors if needed
	if len(refinedVectors) > 0 && m.vectorDim > 0 {
		if len(refinedVectors[0]) != m.vectorDim {
			projected, projErr := latent.ProjectVectors(refinedVectors, m.vectorDim)
			if projErr != nil {
				return &Result{
					Success:   false,
					Error:     fmt.Sprintf("projection failed: %v", projErr),
					Duration:  time.Since(start).Nanoseconds(),
					Timestamp: time.Now(),
				}, projErr
			}
			refinedVectors = projected
		}
	}

	provider := "fallback"
	shortAnswer := ""
	confidence := float32(0)

	// Try ONNX runner first if available
	if m.runner != nil {
		inferenceStart := time.Now()
		if answer, conf, runErr := m.runner.Decode(ctx, refinedVectors, question); runErr == nil && answer != "" {
			shortAnswer = answer
			if conf <= 0 {
				confidence = 0.88
			} else {
				confidence = conf
			}
			provider = "onnx"
			latent.RecordReasoningSuccess("decode", time.Since(inferenceStart))
			latent.RecordConfidence(float64(confidence))
		} else {
			if errors.Is(runErr, latent.ErrDecodeUnavailable) {
				logging.Logger.Sugar().Info("Latent decode unavailable in configured runner; using fallback decoder")
			} else if runErr != nil {
				logging.Logger.Sugar().Warnf("LatentDecode runner failed: %v; using fallback", runErr)
				latent.RecordReasoningFallback("decode")
			}
		}
	}

	// Fallback to perceiver-lite if needed
	if shortAnswer == "" {
		shortAnswer, confidence = m.perceiver.Decode(refinedVectors, question)
		latent.RecordConfidence(float64(confidence))
		if m.runner != nil {
			latent.RecordReasoningFallback("decode")
		}
	}

	logging.Logger.Sugar().Infof("LatentDecode: session=%s provider=%s confidence=%.2f answer_length=%d latency=%v",
		sessionID, provider, confidence, len(shortAnswer), time.Since(start))

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"answer":        shortAnswer,
			"answer_length": len(shortAnswer),
			"confidence":    confidence,
			"provider":      provider,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: confidence,
		Timestamp:  time.Now(),
	}, nil
}

func (m *MicroOperations) handleDynamicsRollout(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	rolloutSteps := job.GetPayloadInt("rollout_steps")
	if rolloutSteps <= 0 {
		rolloutSteps = 3 // default
	}

	exportReq := &pb.ExportRequest{SessionId: sessionID, IncludeMetadata: true}
	exportResp, err := m.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("failed to export panel for rollout: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	if len(exportResp.Vectors) == 0 {
		return &Result{
			Success:   false,
			Error:     "no vectors in panel for goal state",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("empty panel")
	}

	initialState := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		initialState[i] = vec.Values
	}

	goalState := exportResp.Vectors[0].Values // Use first vector as goal

	// Perform latent dynamics rollout
	bestState, bestScore := m.dynamics.Rollout(initialState, goalState)

	logging.Logger.Sugar().Infof("DynamicsRollout: session=%s steps=%d best_score=%.3f latency=%v",
		sessionID, rolloutSteps, bestScore, time.Since(start))

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"rollout_steps": rolloutSteps,
			"best_score":    bestScore,
			"final_state":   len(bestState),
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: bestScore,
		Timestamp:  time.Now(),
	}, nil
}

// Helper methods (extracted from original worker_micro)

// LatentDynamics implements simple planning rollouts in latent space
type LatentDynamics struct {
	perceiver *latent.PerceiverLite
	steps     int
}

// NewLatentDynamics creates a new latent dynamics module
func NewLatentDynamics(perceiver *latent.PerceiverLite, rolloutSteps int) *LatentDynamics {
	if rolloutSteps <= 0 {
		rolloutSteps = 3 // Default short rollout
	}

	return &LatentDynamics{
		perceiver: perceiver,
		steps:     rolloutSteps,
	}
}

// Rollout performs planning rollouts in latent space
func (ld *LatentDynamics) Rollout(initialState [][]float32, goalState []float32) ([][]float32, float32) {
	currentState := make([][]float32, len(initialState))
	for i, vec := range initialState {
		currentState[i] = make([]float32, len(vec))
		copy(currentState[i], vec)
	}

	bestScore := float32(-1.0)
	bestState := currentState

	// Simple rollout: iteratively refine towards goal state
	for step := 0; step < ld.steps; step++ {
		score := ld.computeUtility(currentState, goalState)

		if score > bestScore {
			bestScore = score
			bestState = copyState(currentState)
		}

		// Simple dynamics: move 10% towards goal state
		alpha := float32(0.1)
		for i := range currentState {
			for j := range currentState[i] {
				currentState[i][j] = (1.0-alpha)*currentState[i][j] + alpha*goalState[j]
			}
		}
	}

	return bestState, bestScore
}

// computeUtility calculates how good a latent state is (higher is better)
func (ld *LatentDynamics) computeUtility(state [][]float32, goal []float32) float32 {
	if len(state) == 0 || len(goal) == 0 {
		return 0.0
	}

	var totalDist float32
	count := 0

	for _, vec := range state {
		for j, val := range vec {
			dist := val - goal[j]
			totalDist += dist * dist
			count++
		}
	}

	if count == 0 {
		return 0.0
	}

	avgDist := totalDist / float32(count)
	return 1.0 / (1.0 + avgDist)
}

// copyState creates a deep copy of latent state
func copyState(state [][]float32) [][]float32 {
	if state == nil {
		return nil
	}

	copied := make([][]float32, len(state))
	for i, vec := range state {
		copied[i] = make([]float32, len(vec))
		copy(copied[i], vec)
	}
	return copied
}

func (m *MicroOperations) latentConfigFromEnv(defaultLatentSize, defaultVectorDim int) (int, int) {
	latentSize := defaultLatentSize
	vectorDim := defaultVectorDim

	if v := viper.GetString("LATENT_MODEL_LATENT_SIZE"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			latentSize = parsed
		}
	}
	if v := viper.GetString("LATENT_MODEL_VECTOR_DIM"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			vectorDim = parsed
		}
	}
	return latentSize, vectorDim
}

func (m *MicroOperations) loadModelRunnerFromEnv(latentSize, vectorDim int) (latent.ModelRunner, error) {
	modelPath := viper.GetString("WORKER_MICRO_LATENT_MODEL")
	if modelPath == "" {
		modelPath = viper.GetString("LATENT_MODEL_PATH")
	}
	decodePath := viper.GetString("WORKER_MICRO_LATENT_DECODE_MODEL")
	if decodePath == "" {
		decodePath = viper.GetString("LATENT_DECODE_MODEL_PATH")
	}

	opts := latent.RunnerOptions{
		RefineModelPath:         modelPath,
		DecodeModelPath:         decodePath,
		LatentSize:              latentSize,
		VectorDim:               vectorDim,
		PanelInputName:          viper.GetString("LATENT_MODEL_PANEL_INPUT"),
		LatentOutputName:        viper.GetString("LATENT_MODEL_LATENT_OUTPUT"),
		DecodeLatentInputName:   viper.GetString("LATENT_MODEL_DECODE_INPUT"),
		DecodeQuestionInputName: viper.GetString("LATENT_MODEL_DECODE_QUESTION"),
		DecodeOutputName:        viper.GetString("LATENT_MODEL_DECODE_OUTPUT"),
		Provider:                viper.GetString("LATENT_MODEL_PROVIDER"),
	}

	if opts.RefineModelPath == "" {
		return nil, latent.ErrModelNotConfigured
	}

	runner, err := latent.LoadModelRunner(opts)
	if err != nil {
		return nil, err
	}
	return runner, nil
}
