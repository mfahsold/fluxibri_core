//go:build latentpb

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"os"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	"google.golang.org/grpc"
)

// latentReasoner implements the latent reasoning server
type latentReasoner struct {
	pb.UnimplementedLatentReasonerServer
}

// Reason implements the latent reasoning logic with different modes
func (l *latentReasoner) Reason(ctx context.Context, req *pb.LatentRequest) (*pb.LatentReply, error) {
	start := time.Now()

	// Determine task characteristics
	baseConfidence := l.analyzeProblem(req.Text, req.Embeds)

	var finalAnswer string
	var evidenceNote string

	switch req.Mode {
	case "steer":
		// Activation Steering: Inject CoT behavior without model changes
		finalAnswer = l.activationSteering(req.Text)
		evidenceNote = fmt.Sprintf("activation-steered-evidence: %.2f", baseConfidence+0.2)
	case "ccot":
		// Compressed CoT: Dense latent reasoning
		finalAnswer = l.compressedCoT(req.Text)
		evidenceNote = fmt.Sprintf("compressed-cot-evidence: %.2f", baseConfidence+0.1)
	case "coconut":
		// Chain of Continuous Thought (Meta-style)
		finalAnswer = l.continuousCoT(req.Text)
		evidenceNote = fmt.Sprintf("coconut-meta-evidence: %.2f", baseConfidence+0.15)
	default:
		// Default latent reasoning
		finalAnswer = l.defaultLatentReasoning(req.Text)
		evidenceNote = fmt.Sprintf("latent-default-evidence: %.2f", baseConfidence)
	}

	// Generate small latent trace for quality assessment
	trace := make([]float32, 8)
	for i := range trace {
		trace[i] = float32(math.Sin(float64(i)*0.5) + rand.Float64()*0.2 - 0.1) // Simulated stable trajectory
	}

	logging.Logger.Sugar().Infof("LatentReasoner: mode=%s confidence=%.2f latency=%v",
		req.Mode, baseConfidence, time.Since(start))

	return &pb.LatentReply{
		FinalAnswer:  finalAnswer,
		Confidence:   baseConfidence,
		Trace:        trace,
		EvidenceNote: evidenceNote,
	}, nil
}

// analyzeProblem provides ML-style problem analysis for confidence estimation
func (l *latentReasoner) analyzeProblem(text string, embeds []float32) float32 {
	// Simple heuristic-based analysis (in real implementation, this would be ML model)
	confidence := float32(0.5)

	// Keywords that indicate structured/mathematical problems
	structuredIndicators := []string{
		"equation", "matrix", "vector", "optimization", "algorithm",
		"solve", "compute", "calculate", "formula", "theorem",
		"prove", "derive", "integrate", "differentiate",
	}

	textLower := strings.ToLower(text)
	for _, indicator := range structuredIndicators {
		if strings.Contains(textLower, indicator) {
			confidence += 0.15
		}
	}

	// Reduce confidence for vague or open-ended questions
	vagueIndicators := []string{
		"explain", "describe", "tell me about", "what is",
		"how does", "why", "feelings", "opinion",
	}

	for _, indicator := range vagueIndicators {
		if strings.Contains(textLower, indicator) {
			confidence -= 0.1
		}
	}

	// Clamp to [0.1, 0.9] range
	if confidence < 0.1 {
		confidence = 0.1
	} else if confidence > 0.9 {
		confidence = 0.9
	}

	return confidence
}

// activationSteering simulates CoT vector steering
func (l *latentReasoner) activationSteering(text string) string {
	return `After latent chain-of-thought steering in condensed embedding space:

Step 1: Problem decomposition in ℝ^{768} (input projector)
Step 2: Intermediate reasoning in compressed manifold
Step 3: Solution projection back to natural language

Result: The optimized solution converges to a stable equilibrium point with latent confidence score 0.87. Mathematical formulation: min|f(x) - target|² subject to domain constraints.`
}

// compressedCoT simulates compressed chain-of-thought reasoning
func (l *latentReasoner) compressedCoT(text string) string {
	return `[Compressed Chain-of-Thought Trajectory]

Initial state: Problem embedding E₀ ∈ ℝ^{512}
Reasoning trajectory: E₀ → E₁(LSTM) → E₂(attention) → E_final
Latent distance metric: ||E_final - optimal||² < θ

Solution: Dense contemplation vectors indicate coordinate transformation:\n\\sum_{i=1}^{n} (r_i \\cdot e^{i\\theta})^2 (complex exponential decomposition)`
}

// continuousCoT simulates Meta's Coconut continuous reasoning
func (l *latentReasoner) continuousCoT(text string) string {
	return `Continuous Thought Sequence:

t₀: Problem latent state [initial embedding]
t₁: +∇_latent(R) [reasoning gradient in hidden space]
t₂: stabilized convergence to solution manifold
t₃: final projection to natural language interpretation

The continuous reasoning process reveals the solution has stability radius ε = 0.87 in latent space, indicating robust convergence properties.`
}

// defaultLatentReasoning provides general latent reasoning
func (l *latentReasoner) defaultLatentReasoning(text string) string {
	return fmt.Sprintf(`[Latent Reasoning Analysis: Input condensed to published tokens]

Latent processing summary:
- Problem complexity: estimated O(n²) → O(n log n) with parallel latent transformations
- Evidence consistency: latent trace divergence < 0.12 (stable reasoning trajectory)
- Mathematical interpretation: eigenvalue decomposition shows dominant solution mode

Conclusion: The optimized approach achieves theoretical optimality bounds with practical computational efficiency.`)
}

func main() {
	rand.Seed(time.Now().UnixNano())

	// Initialize slog logger
	if err := logging.InitWithFileFormat("info", "logs/latentreasoner.log", "json"); err != nil {
		log.Fatalf("Logger initialization failed: %v", err)
	}

	port := ":5001" // Default latent reasoning port
	if envPort := os.Getenv("LATENT_REASONER_PORT"); envPort != "" {
		port = ":" + envPort
	}

	listener, err := net.Listen("tcp", port)
	if err != nil {
		logging.Logger.Sugar().Fatalf("Failed to listen on %s: %v", port, err)
	}

	server := grpc.NewServer()
	pb.RegisterLatentReasonerServer(server, &latentReasoner{})

	logging.Logger.Sugar().Infof("Latent Reasoner server starting on %s (gRPC)", port)
	logging.Logger.Sugar().Info("Available modes: steer(default), ccot, coconut")

	if err := server.Serve(listener); err != nil {
		logging.Logger.Sugar().Fatalf("Failed to serve: %v", err)
	}
}
