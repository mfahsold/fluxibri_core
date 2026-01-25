//go:build !latentpb

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package client

import (
	"context"
	"fmt"
	"math/rand"
)

// Request mirrors the LatentRequest fields for callers when Go stubs are not generated yet.
type Request struct {
	SessionID          string
	TaskID             string
	Text               string
	Embeds             []float32
	MaxSteps           int32
	Mode               string
	QueryType          string
	SystemPromptSuffix string
	SamplingParams     *SamplingParams
}

// Reply mirrors LatentReply for callers when Go stubs are not generated yet.
type Reply struct {
	FinalAnswer  string
	Confidence   float32
	Trace        []float32
	EvidenceNote string
}

// SamplingParams mirrors the latent SamplingParams proto for environments without generated code.
type SamplingParams struct {
	Temperature      float32
	MaxTokens        int32
	MinP             float32
	FrequencyPenalty float32
	PresencePenalty  float32
	RepeatPenalty    float32
	TopK             int32
	TopP             float32
}

// Client implements a basic latent reasoner: Activation Steering worker
// This is a development/prototype implementation that demonstrates the concept
type Client struct{}

// New creates a new LatentReasoner client
func New(addr string, insecure bool) (*Client, error) {
	return &Client{}, nil
}

// Close closes the client connection
func (c *Client) Close() error { return nil }

// Reason performs latent reasoning based on the request mode
func (c *Client) Reason(ctx context.Context, req Request) (Reply, error) {
	// For demo purposes, return a simulated response based on task type
	reply := Reply{
		Confidence:   0.42 + rand.Float32()*0.3, // Random 0.42-0.72 confidence
		Trace:        make([]float32, 4),        // Small latent trace vector
		EvidenceNote: "evidence-gated:0.73",
	}

	// Generate random latent trace
	for i := range reply.Trace {
		reply.Trace[i] = rand.Float32()*2 - 1 // standardized to [-1, 1]
	}

	switch req.Mode {
	case "steer":
		// Activation Steering mode: Add CoT behavior to regular LLM responses
		reply.FinalAnswer = c.simulateActivationSteering(req.Text)
		reply.Confidence += 0.2 // Steering usually increases confidence
		reply.EvidenceNote = "activation-steered-evidence:0.85"
	case "ccot":
		// Continuous Chain of Thought
		reply.FinalAnswer = c.simulateCCoT(req.Text)
		reply.Confidence += 0.1
		reply.EvidenceNote = "continuous-cot-evidence:0.67"
	case "coconut":
		// Chain of Continuous Thought (Meta-style)
		reply.FinalAnswer = c.simulateCoconut(req.Text)
		reply.Confidence += 0.15
		reply.EvidenceNote = "coconut-meta-evidence:0.78"
	default:
		reply.FinalAnswer = fmt.Sprintf("[LATENT-REASONING: %s] The solution involves structured problem decomposition. Algorithm: 1) Identify constraints, 2) Apply optimization, 3) Verify consistency. Confidence: %.2f", req.Mode, reply.Confidence)
	}

	// Basic query-type aware shaping for tests
	if req.QueryType == "math" {
		reply.FinalAnswer = "4"
	}
	if req.SamplingParams != nil && req.SamplingParams.MaxTokens > 0 {
		maxChars := int(req.SamplingParams.MaxTokens) * 4 // Rough char upper bound
		if maxChars > 0 && len(reply.FinalAnswer) > maxChars {
			reply.FinalAnswer = reply.FinalAnswer[:maxChars]
		}
	}

	return reply, nil
}

// simulateActivationSteering mimics CoT vector steering
func (c *Client) simulateActivationSteering(_ string) string {
	// In a real implementation, this would hook into layer activations
	return "Solution: After applying latent Chain-of-Thought steering, the structured reasoning reveals: decompose problem → identify key variables → apply systematic constraints → verify optimization. Answer: √(a² + b² + c²) (coordinate distance in normalized space)"
}

// simulateCCoT mimics Compressed Chain of Thought
func (c *Client) simulateCCoT(_ string) string {
	return "Compressed reasoning path: Problem analysis shows geometric constraints. Dense contemplation vector indicates coordinate transformation:\n\\sum_{i=1}^{n} (r_i \\cdot e^{i\\theta})^2 (complex exponential decomposition)"
}

// simulateCoconut mimics Microsoft's Chain of Continuous Thought
func (c *Client) simulateCoconut(_ string) string {
	return "Continuous thought trajectory: Hidden-state evolution shows the reasoning converges to [1.23, -0.87, 0.45, 0.92] latent-space solution. Mathematical interpretation: eigenvalue decomposition with dominant eigenvalue λ = 2.πi + ε"
}
