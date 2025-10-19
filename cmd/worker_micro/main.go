// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_micro implements Perceiver-lite latent core for Latent Space Computing (LSC).
//
// This worker handles the "micro" tier operations in Fluxibri's latent reasoning pipeline:
//   - Perceiver-lite: Fixed-size latent array (32×256) for bounded computation
//   - Latent refinement: Attend between panel vectors and latent array
//   - Short decoding: Generate compact answers from latent summaries
//   - Latent dynamics: Simple planning rollouts in latent space
//
// This implementation now uses the new unified worker framework for better maintainability
// while preserving all existing functionality and performance characteristics.
//
// Performance characteristics:
//   - Bounded latency: Fixed latent array size prevents attention explosion
//   - Memory efficient: 32×256 latent array = 32KB per session
//   - ONNX/TensorRT ready: Designed for hardware acceleration
//   - Coconut integration: Meta-style continuous reasoning support
//
// Integration with LSC pipeline:
//
//	worker_pico → worker_micro (Perceiver-lite) → worker_small (refinement) → worker_big (polish)
//
// Research foundation: Perceiver IO (Jaegle et al., 2021) + Coconut (Hao et al., 2024).
//
// Migration: This worker now uses the new pkg/worker framework for improved DRY compliance.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/pkg/workerbase"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latentpanel"
)

func workerName() string {
	if n := viper.GetString("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_micro"
}

func waitForBackchannel()                           { simpleworker.WaitClient() }
func sendBackchannelRequest(jobID, q string, k int) { simpleworker.SendRequest(jobID, q, k) }

// reference optional helper for optional backchannel usage
var _ = sendBackchannelRequest

// MicroJob represents a Perceiver-lite latent operation request
type MicroJob struct {
	JobID        string    `json:"job_id"`
	SessionID    string    `json:"session_id"`
	Operation    string    `json:"operation"`     // "perceiver_refine" | "latent_decode" | "dynamics_rollout"
	Question     string    `json:"question"`      // Original question for context
	PanelSize    int       `json:"panel_size"`    // Number of latent vectors to process
	LatentArray  int       `json:"latent_array"`  // Size of latent array (default 32)
	VectorDim    int       `json:"vector_dim"`    // Vector dimension (default 256)
	RolloutSteps int       `json:"rollout_steps"` // For dynamics planning
	Timestamp    time.Time `json:"timestamp"`
}

// MicroResult represents the result of a Perceiver-lite operation
type MicroResult struct {
	JobID       string    `json:"job_id"`
	SessionID   string    `json:"session_id"`
	Operation   string    `json:"operation"`
	Success     bool      `json:"success"`
	Result      any       `json:"result,omitempty"`
	ShortAnswer string    `json:"short_answer,omitempty"` // For decode operations
	Error       string    `json:"error,omitempty"`
	Duration    int64     `json:"duration_ns"`
	Confidence  float32   `json:"confidence"`
	Timestamp   time.Time `json:"timestamp"`
}

// LatentDynamics implements simple planning rollouts in latent space
type LatentDynamics struct {
	perceiver *latent.PerceiverLite
	steps     int // Number of rollout steps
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

// Rollout performs planning rollouts in latent space (Dreamer/MuZero inspired)
func (ld *LatentDynamics) Rollout(initialState [][]float32, goalState []float32) ([][]float32, float32) {
	currentState := make([][]float32, len(initialState))
	for i, vec := range initialState {
		currentState[i] = make([]float32, len(vec))
		copy(currentState[i], vec)
	}

	trajectory := make([][]float32, 0, ld.steps+1)
	trajectory = append(trajectory, copyState(currentState)...)

	bestScore := float32(-1.0)
	bestState := currentState

	// Simple rollout: iteratively refine towards goal state
	for step := 0; step < ld.steps; step++ {
		// Compute utility score (distance to goal)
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

		trajectory = append(trajectory, copyState(currentState)...)
	}

	return bestState, bestScore
}

// computeUtility calculates how good a latent state is (higher is better)
func (ld *LatentDynamics) computeUtility(state [][]float32, goal []float32) float32 {
	if len(state) == 0 || len(goal) == 0 {
		return 0.0
	}

	// Simple utility: negative distance to goal state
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
	return 1.0 / (1.0 + avgDist) // Higher utility for closer states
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

func latentConfigFromEnv(defaultLatentSize, defaultVectorDim int) (int, int) {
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

func loadModelRunnerFromEnv(latentSize, vectorDim int) (latent.ModelRunner, latent.RunnerOptions, error) {
	modelPath := viper.GetString("WORKER_MICRO_LATENT_MODEL")
	if modelPath == "" {
		modelPath = viper.GetString("LATENT_MODEL_PATH")
	}
	decodePath := viper.GetString("WORKER_MICRO_LATENT_DECODE_MODEL")
	if decodePath == "" {
		decodePath = viper.GetString("LATENT_DECODE_MODEL_PATH")
	}
	fallbackVar := ""
	if decodePath == "" {
		if v := viper.GetString("LATENT_MODEL_DECODE_MODEL_PATH"); v != "" {
			decodePath = v
			fallbackVar = "LATENT_MODEL_DECODE_MODEL_PATH"
		}
	}
	if decodePath == "" {
		if v := viper.GetString("LATENT_MODEL_DECODE_PATH"); v != "" {
			decodePath = v
			fallbackVar = "LATENT_MODEL_DECODE_PATH"
		}
	}
	if fallbackVar != "" {
		logging.Logger.Sugar().Warnw(
			"deprecated latent decode env in use",
			"env", fallbackVar,
			"preferred_env", "LATENT_DECODE_MODEL_PATH",
		)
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
	if v := viper.GetString("LATENT_MODEL_THREADS"); v != "" {
		if threads, err := strconv.Atoi(v); err == nil && threads > 0 {
			opts.Threads = threads
		}
	}

	if opts.RefineModelPath == "" {
		return nil, opts, latent.ErrModelNotConfigured
	}

	runner, err := latent.LoadModelRunner(opts)
	if err != nil {
		return nil, opts, err
	}
	return runner, opts, nil
}

// MicroOperations handles all Perceiver-lite latent operations
type MicroOperations struct {
	fallback     *latent.PerceiverLite
	dynamics     *LatentDynamics
	latentClient pb.LatentPanelOpsClient
	runner       latent.ModelRunner
	vectorDim    int
}

// NewMicroOperations creates a new micro operations handler
func NewMicroOperations(latentClient pb.LatentPanelOpsClient, perceiver *latent.PerceiverLite, runner latent.ModelRunner, vectorDim int) *MicroOperations {
	if perceiver == nil {
		perceiver = latent.NewPerceiverLite(32, 256) // default bounded configuration
	}
	dynamics := NewLatentDynamics(perceiver, 3)
	if vectorDim <= 0 {
		vectorDim = perceiver.VectorDim()
	}

	return &MicroOperations{
		fallback:     perceiver,
		dynamics:     dynamics,
		latentClient: latentClient,
		runner:       runner,
		vectorDim:    vectorDim,
	}
}

// PerceiverRefine processes panel vectors through Perceiver-lite bottleneck
func (mo *MicroOperations) PerceiverRefine(ctx context.Context, job MicroJob) (*MicroResult, error) {
	start := time.Now()

	exportReq := &pb.ExportRequest{SessionId: job.SessionID, IncludeMetadata: true}
	exportResp, err := mo.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &MicroResult{
			Success:  false,
			Error:    fmt.Sprintf("failed to export panel: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	inputVectors := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		inputVectors[i] = vec.Values
	}

	if len(inputVectors) > 0 && mo.vectorDim > 0 {
		if len(inputVectors[0]) != mo.vectorDim {
			projected, projErr := latent.ProjectVectors(inputVectors, mo.vectorDim)
			if projErr != nil {
				return &MicroResult{
					Success:  false,
					Error:    fmt.Sprintf("projection failed: %v", projErr),
					Duration: time.Since(start).Nanoseconds(),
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

	if mo.runner != nil {
		inferenceStart := time.Now()
		if result, runErr := mo.runner.Refine(ctx, inputVectors); runErr != nil {
			logging.Logger.Sugar().Warnf("PerceiverRefine runner failed: %v; falling back to heuristic", runErr)
			latent.RecordReasoningFallback("refine")
		} else if len(result) > 0 {
			refined = result
			provider = "onnx"
			confidence = 0.92
			latent.RecordReasoningSuccess("refine", time.Since(inferenceStart))
		}
	}

	if len(refined) == 0 {
		refined, err = mo.fallback.Refine(inputVectors)
		if err != nil {
			return &MicroResult{
				Success:  false,
				Error:    fmt.Sprintf("perceiver refinement failed: %v", err),
				Duration: time.Since(start).Nanoseconds(),
			}, err
		}
		if mo.runner != nil {
			latent.RecordReasoningFallback("refine")
		}
	}

	logging.Logger.Sugar().Infof("PerceiverRefine: session=%s provider=%s input=%d refined=%d latency=%v",
		job.SessionID, provider, len(inputVectors), len(refined), time.Since(start))

	return &MicroResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result: map[string]any{
			"input_vectors":   len(inputVectors),
			"refined_vectors": len(refined),
			"latent_array":    mo.fallback.LatentSize(),
			"provider":        provider,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: confidence,
		Timestamp:  time.Now(),
	}, nil
}

// LatentDecode generates short answers from refined latent state
func (mo *MicroOperations) LatentDecode(ctx context.Context, job MicroJob) (*MicroResult, error) {
	start := time.Now()

	// Get refined latent state from panel
	exportReq := &pb.ExportRequest{
		SessionId:       job.SessionID,
		IncludeMetadata: true,
	}

	exportResp, err := mo.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &MicroResult{
			Success:  false,
			Error:    fmt.Sprintf("failed to export refined panel: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	// Convert to latent vectors
	refinedVectors := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		refinedVectors[i] = vec.Values
	}

	if len(refinedVectors) > 0 && mo.vectorDim > 0 {
		if len(refinedVectors[0]) != mo.vectorDim {
			projected, projErr := latent.ProjectVectors(refinedVectors, mo.vectorDim)
			if projErr != nil {
				return &MicroResult{
					Success:  false,
					Error:    fmt.Sprintf("projection failed: %v", projErr),
					Duration: time.Since(start).Nanoseconds(),
				}, projErr
			}
			refinedVectors = projected
		}
	}

	provider := "fallback"
	shortAnswer := ""
	confidence := float32(0)

	if mo.runner != nil {
		inferenceStart := time.Now()
		if answer, conf, runErr := mo.runner.Decode(ctx, refinedVectors, job.Question); runErr == nil && answer != "" {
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

	if shortAnswer == "" {
		shortAnswer, confidence = mo.fallback.Decode(refinedVectors, job.Question)
		latent.RecordConfidence(float64(confidence))
		if mo.runner != nil {
			latent.RecordReasoningFallback("decode")
		}
	}

	logging.Logger.Sugar().Infof("LatentDecode: session=%s provider=%s confidence=%.2f answer_length=%d latency=%v",
		job.SessionID, provider, confidence, len(shortAnswer), time.Since(start))

	return &MicroResult{
		JobID:       job.JobID,
		SessionID:   job.SessionID,
		Operation:   job.Operation,
		Success:     true,
		ShortAnswer: shortAnswer,
		Result: map[string]any{
			"answer_length": len(shortAnswer),
			"confidence":    confidence,
			"provider":      provider,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: confidence,
		Timestamp:  time.Now(),
	}, nil
}

// DynamicsRollout performs planning rollouts in latent space
func (mo *MicroOperations) DynamicsRollout(ctx context.Context, job MicroJob) (*MicroResult, error) {
	start := time.Now()

	// Get current latent state
	exportReq := &pb.ExportRequest{
		SessionId:       job.SessionID,
		IncludeMetadata: true,
	}

	exportResp, err := mo.latentClient.Export(ctx, exportReq)
	if err != nil {
		return &MicroResult{
			Success:  false,
			Error:    fmt.Sprintf("failed to export panel for rollout: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	// Use first vector as goal state (in practice, this would be question embedding)
	if len(exportResp.Vectors) == 0 {
		return &MicroResult{
			Success:  false,
			Error:    "no vectors in panel for goal state",
			Duration: time.Since(start).Nanoseconds(),
		}, fmt.Errorf("empty panel")
	}

	initialState := make([][]float32, len(exportResp.Vectors))
	for i, vec := range exportResp.Vectors {
		initialState[i] = vec.Values
	}

	goalState := exportResp.Vectors[0].Values // Use first vector as goal

	// Perform latent dynamics rollout
	bestState, bestScore := mo.dynamics.Rollout(initialState, goalState)

	logging.Logger.Sugar().Infof("DynamicsRollout: session=%s steps=%d best_score=%.3f latency=%v",
		job.SessionID, job.RolloutSteps, bestScore, time.Since(start))

	return &MicroResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result: map[string]any{
			"rollout_steps": job.RolloutSteps,
			"best_score":    bestScore,
			"final_state":   len(bestState),
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: bestScore,
		Timestamp:  time.Now(),
	}, nil
}

// Process handles a micro job request
func (mo *MicroOperations) Process(ctx context.Context, job MicroJob) (*MicroResult, error) {
	switch job.Operation {
	case "perceiver_refine":
		return mo.PerceiverRefine(ctx, job)
	case "latent_decode":
		return mo.LatentDecode(ctx, job)
	case "dynamics_rollout":
		return mo.DynamicsRollout(ctx, job)
	default:
		return &MicroResult{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     fmt.Sprintf("unknown operation: %s", job.Operation),
		}, fmt.Errorf("unknown operation: %s", job.Operation)
	}
}

// Global micro operations instance
var microOps *MicroOperations

// microSetup performs worker-specific initialization for MicroWorker
func microSetup(ctx context.Context, creds credentials.TransportCredentials) error {
	// Connect to latent reasoner service
	latentHost := viper.GetString("LATENT_REASONER_HOST")
	if latentHost == "" {
		latentHost = "localhost"
	}
	latentPort := viper.GetString("LATENT_REASONER_PORT")
	if latentPort == "" {
		latentPort = "5001"
	}

	latentTarget := latentHost + ":" + latentPort
	var latentDialOpts []grpc.DialOption
	latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(creds))

	latentConn, err := grpc.Dial(latentTarget, latentDialOpts...)
	if err != nil {
		return fmt.Errorf("failed to connect to latent reasoner: %w", err)
	}

	latentClient := pb.NewLatentPanelOpsClient(latentConn)
	latentSize, vectorDim := latentConfigFromEnv(32, 256)
	perceiver := latent.NewPerceiverLite(latentSize, vectorDim)
	runner, runnerOpts, runnerErr := loadModelRunnerFromEnv(latentSize, vectorDim)
	if runnerErr != nil {
		switch {
		case errors.Is(runnerErr, latent.ErrModelNotConfigured):
			logging.Logger.Sugar().Info("No latent model configured; defaulting to Perceiver-lite fallback")
		case errors.Is(runnerErr, latent.ErrModelNotAvailable):
			logging.Logger.Sugar().Info("Binary built without ONNX support; defaulting to Perceiver-lite fallback")
		default:
			logging.Logger.Sugar().Warnf("Failed to load latent model runner: %v", runnerErr)
		}
		runner = nil
	} else if runner != nil {
		vectorDim = runnerOpts.VectorDim
		latentSize = runnerOpts.LatentSize
	}
	if perceiver.VectorDim() != vectorDim || perceiver.LatentSize() != latentSize {
		perceiver = latent.NewPerceiverLite(latentSize, vectorDim)
	}

	// Initialize micro operations with latent client
	microOps = NewMicroOperations(latentClient, perceiver, runner, vectorDim)

	return nil
}

func microEnhancedSetup(bw *workerbase.BaseWorker, ctx context.Context, flags *workerbase.CommonFlags) error {
	// Setup TLS credentials for micro - reuse BaseWorker standard setup
	creds, err := workerbase.SetupTLS(flags)
	if err != nil {
		return fmt.Errorf("micro TLS setup: %w", err)
	}
	bw.Options().Creds = creds // Update BaseWorker with credentials

	// Micro's specific setup logic
	if err := microSetup(ctx, creds); err != nil {
		return fmt.Errorf("micro custom setup: %w", err)
	}

	// Configure micro-specific options
	opts := bw.Options()
	opts.Name = "worker_micro"
	opts.QueueEnv = "JOB_QUEUE_MICRO"
	opts.DefaultQueue = "jobs.micro"
	opts.ModelEnv = "MICRO_MODEL_PATH"
	opts.AltModelEnv = "WORKER_MICRO_PATH"
	opts.Models = []string{viper.GetString("MICRO_MODEL_REPO")}

	// Micro handles its own complex job processing loop
	go registerAndProcessMicroJobs(ctx, opts)

	return nil
}

func registerAndProcessMicroJobs(ctx context.Context, opts *workerbase.WorkerOptions) {
	// Micro's complex job processing loop
	// Handles Perceiver-lite refinement, latent decoding, and dynamics

	// CRITICAL FIX: EnhancedSetup bypasses BaseWorker.Run(), so we MUST call simpleworker.Run() here
	logging.Logger.Sugar().Infow("🚀 [WORKER_MICRO_START] Starting micro worker job processing loop",
		"name", opts.Name,
		"queue", opts.DefaultQueue,
		"tier", opts.Tier,
	)

	// Convert to simpleworker.Options and start the XREADGROUP polling loop
	simpleOpts := simpleworker.Options{
		Name:            opts.Name,
		ModelEnv:        opts.ModelEnv,
		AltModelEnv:     opts.AltModelEnv,
		QueueEnv:        opts.QueueEnv,
		DefaultQueue:    opts.DefaultQueue,
		Creds:           opts.Creds,
		Tier:            opts.Tier,
		Models:          opts.Models,
		EnableStreaming: opts.EnableStreaming,
	}

	logging.Logger.Sugar().Infow("🔧 [WORKER_MICRO_CONFIG] Worker configuration ready",
		"name", simpleOpts.Name,
		"queue", simpleOpts.DefaultQueue,
		"model_env", simpleOpts.ModelEnv,
		"alt_model_env", simpleOpts.AltModelEnv,
	)

	// Run the actual worker loop (this blocks until context is done)
	if err := simpleworker.Run(ctx, simpleOpts, nil); err != nil && !errors.Is(err, context.Canceled) {
		logging.Logger.Sugar().Errorw("❌ [WORKER_MICRO_ERROR] Worker loop failed",
			"error", err.Error(),
			"error_type", fmt.Sprintf("%T", err),
		)
		return
	}

	logging.Logger.Sugar().Infow("✅ [WORKER_MICRO_STOP] Micro worker shutting down gracefully")
}

func processNextMicroJob(ctx context.Context, opts *workerbase.WorkerOptions) {
	// Simplified job processing for micro
	// In reality, this would integrate with the complex latent reasoning pipeline
	// This function is not currently called - job processing happens in BaseWorker.Run()
}

func main() {
	// Load configuration
	if err := config.LoadAll(); err != nil {
		log.Fatalf("❌ [WORKER_MICRO_CONFIG_ERROR] Failed to load configuration: %v", err)
	}

	// Initialize logging BEFORE any Logger.Sugar() calls
	if err := logging.InitFromEnv("info"); err != nil {
		log.Fatalf("❌ [WORKER_MICRO_LOGGING_ERROR] Failed to initialize logging: %v", err)
	}

	logging.Logger.Sugar().Infow("🚀 [WORKER_MICRO_START] Starting micro worker (Perceiver-lite latent core)",
		"tier", "micro",
		"queue_env", "JOB_QUEUE_MICRO",
		"default_queue", "jobs.micro",
		"model_env", "MICRO_MODEL_PATH",
		"latent_model", viper.GetString("LATENT_MODEL_PATH"),
	)

	// CRITICAL: Micro worker has custom latent reasoning setup
	// Must call microSetup() before simpleworker.Run()
	ctx := context.Background()
	
	// Load TLS credentials from environment for orchestrator connection
	// grpcutil.ClientTransportCredentials() honors WORKER_INSECURE, GRPC_INSECURE, and TLS cert paths
	creds, err := grpcutil.ClientTransportCredentials("orchestrator:9000")
	if err != nil {
		logging.Logger.Sugar().Fatalw("❌ [WORKER_MICRO_TLS_ERROR] Failed to load TLS credentials",
			"error", err.Error(),
		)
	}

	// Setup latent panel connection (using same credentials)
	if err := microSetup(ctx, creds); err != nil {
		logging.Logger.Sugar().Fatalw("❌ [WORKER_MICRO_SETUP_ERROR] Micro setup failed",
			"error", err.Error(),
		)
	}	// Use proven simpleworker implementation
	opts := simpleworker.Options{
		Name:            "worker_micro",
		ModelEnv:        "MICRO_MODEL_PATH",
		AltModelEnv:     "WORKER_MICRO_PATH",
		QueueEnv:        "JOB_QUEUE_MICRO",
		DefaultQueue:    "jobs.micro",
		Creds:           creds,
		Tier:            "micro",
		EnableStreaming: viper.GetBool("ENABLE_STREAMING"),
	}

	logging.Logger.Sugar().Infow("🔧 [WORKER_MICRO_CONFIG] Worker configuration ready",
		"name", opts.Name,
		"queue", opts.DefaultQueue,
		"model_env", opts.ModelEnv,
		"latent_ops", microOps != nil,
	)

	// Run the worker (blocks until context done)
	logging.Logger.Sugar().Infow("🔄 [WORKER_MICRO_LOOP_START] Starting job processing loop")

	if err := simpleworker.Run(ctx, opts, nil); err != nil && !errors.Is(err, context.Canceled) {
		logging.Logger.Sugar().Fatalw("❌ [WORKER_MICRO_FATAL] Worker loop failed",
			"error", err.Error(),
			"error_type", fmt.Sprintf("%T", err),
			"tier", "micro",
		)
	}

	logging.Logger.Sugar().Infow("✅ [WORKER_MICRO_STOP] Micro worker shutting down gracefully")
}
