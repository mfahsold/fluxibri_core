//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors

//
// SPDX-License-Identifier: AGPL-3.0-or-later

// test_latent_reasoning is a standalone tool to test the LatentReasoner service
// directly without orchestrator or two-stage refinement.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type contextList []string

func (c *contextList) String() string {
	return strings.Join(*c, "; ")
}

func (c *contextList) Set(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	*c = append(*c, trimmed)
	return nil
}

func buildContextBlock(contexts []string) string {
	if len(contexts) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("[CONTEXT_SNIPPETS]\n")
	for _, ctx := range contexts {
		ctx = strings.TrimSpace(ctx)
		if ctx == "" {
			continue
		}
		sb.WriteString("- ")
		sb.WriteString(ctx)
		sb.WriteByte('\n')
	}
	sb.WriteString("[END_CONTEXT]\n\n")
	return sb.String()
}

func main() {
	addr := flag.String("addr", "localhost:9105", "LatentReasoner service address")
	query := flag.String("query", "", "Query to test (required)")
	mode := flag.String("mode", "auto", "Reasoning mode: auto, steer, ccot, coconut")
	maxSteps := flag.Int("steps", 10, "Maximum reasoning steps")
	verbose := flag.Bool("verbose", false, "Verbose output with trace details")
	var contexts contextList
	flag.Var(&contexts, "context", "Explicit context snippet injected via [CONTEXT_SNIPPETS] (repeat flag for multiple items).")
	flag.Parse()

	if *query == "" {
		fmt.Println("Usage: test_latent_reasoning -query 'Your question here'")
		fmt.Println("\nOptions:")
		flag.PrintDefaults()
		fmt.Println("\nExamples:")
		fmt.Println("  # Test reasoning query")
		fmt.Println("  test_latent_reasoning -query 'Why do transformers work better than RNNs?'")
		fmt.Println("\n  # Test math query with steering mode")
		fmt.Println("  test_latent_reasoning -query 'Calculate the derivative of x^3 + 2x' -mode steer")
		fmt.Println("\n  # Test with verbose trace output")
		fmt.Println("  test_latent_reasoning -query 'Explain photosynthesis' -verbose")
		os.Exit(1)
	}

	logging.Init("info")

	fmt.Println("🧠 Latent Space Reasoning Test")
	fmt.Println("================================")
	fmt.Printf("Query:     %s\n", *query)
	fmt.Printf("Mode:      %s\n", *mode)
	fmt.Printf("Max Steps: %d\n", *maxSteps)
	fmt.Printf("Address:   %s\n", *addr)
	if len(contexts) > 0 {
		fmt.Println("Context:")
		for i, ctx := range contexts {
			fmt.Printf("  %d. %s\n", i+1, ctx)
		}
	}
	fmt.Println()

	// Connect to LatentReasoner service
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, *addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		fmt.Printf("❌ Failed to connect to LatentReasoner service at %s: %v\n", *addr, err)
		fmt.Println("\nTroubleshooting:")
		fmt.Println("  1. Ensure latentreasoner is running:")
		fmt.Println("     LATENT_REASONER_PORT=9105 ./latentreasoner &")
		fmt.Println("  2. Check the service is listening:")
		fmt.Println("     netstat -tlnp | grep 9105")
		os.Exit(1)
	}
	defer conn.Close()

	client := latentpb.NewLatentReasonerClient(conn)

	fmt.Println("⏳ Calling LatentReasoner.Reason()...")
	start := time.Now()

	// Build request
	payload := strings.TrimSpace(buildContextBlock(contexts) + *query)
	req := &latentpb.LatentRequest{
		SessionId: "test-session",
		TaskId:    "test-task",
		Text:      payload,
		MaxSteps:  int32(*maxSteps),
		Mode:      *mode,
	}

	// Call Reason RPC
	resp, err := client.Reason(ctx, req)
	duration := time.Since(start)

	if err != nil {
		fmt.Printf("❌ Reason() RPC failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Completed in %v\n\n", duration)

	// Display results
	fmt.Println("📊 Results:")
	fmt.Println("───────────")
	fmt.Printf("Confidence:    %.2f\n", resp.Confidence)
	fmt.Printf("Trace Length:  %d dimensions\n", len(resp.Trace))
	fmt.Printf("Answer Length: %d characters\n", len(resp.FinalAnswer))
	fmt.Println()

	fmt.Println("🔍 Evidence Note:")
	fmt.Println(resp.EvidenceNote)
	fmt.Println()

	fmt.Println("💬 Latent Answer:")
	fmt.Println("═════════════════")
	fmt.Println(resp.FinalAnswer)
	fmt.Println()

	if *verbose && len(resp.Trace) > 0 {
		fmt.Println("🧮 Trace Vector (first 10 dimensions):")
		limit := 10
		if len(resp.Trace) < limit {
			limit = len(resp.Trace)
		}
		for i := 0; i < limit; i++ {
			fmt.Printf("  [%d] %.4f\n", i, resp.Trace[i])
		}
		if len(resp.Trace) > limit {
			fmt.Printf("  ... (%d more dimensions)\n", len(resp.Trace)-limit)
		}
		fmt.Println()
	}

	// Analysis
	fmt.Println("📈 Analysis:")
	fmt.Println("────────────")
	fmt.Printf("⏱️  Latency:        %v (pure latent reasoning, no LLM)\n", duration)
	fmt.Printf("🎯 Confidence:     %.0f%% (%s)\n", resp.Confidence*100, confidenceLabel(resp.Confidence))
	fmt.Printf("📝 Token Estimate: ~%d tokens (compressed scaffold)\n", len(resp.FinalAnswer)/4)
	fmt.Printf("🧠 Mode Used:      %s\n", extractMode(resp.EvidenceNote))
	fmt.Println()

	// Quality assessment
	fmt.Println("💡 Quality Assessment:")
	assessQuality(*query, resp)
}

func confidenceLabel(conf float32) string {
	switch {
	case conf >= 0.9:
		return "Excellent"
	case conf >= 0.8:
		return "High"
	case conf >= 0.7:
		return "Good"
	case conf >= 0.6:
		return "Moderate"
	default:
		return "Low"
	}
}

func extractMode(evidence string) string {
	// Extract mode from evidence note (format: "mode-name: ...")
	if len(evidence) > 0 {
		for _, mode := range []string{"steer", "ccot", "coconut"} {
			if len(evidence) > len(mode) && evidence[:len(mode)] == mode {
				return mode
			}
		}
	}
	return "unknown"
}

func assessQuality(query string, resp *latentpb.LatentReply) {
	score := 0
	feedback := []string{}

	// Check confidence
	if resp.Confidence >= 0.8 {
		score += 2
		feedback = append(feedback, "✅ High confidence reasoning")
	} else if resp.Confidence >= 0.7 {
		score += 1
		feedback = append(feedback, "⚠️  Moderate confidence - might benefit from refinement")
	} else {
		feedback = append(feedback, "❌ Low confidence - refinement recommended")
	}

	// Check answer length
	answerLen := len(resp.FinalAnswer)
	if answerLen >= 200 && answerLen <= 500 {
		score += 2
		feedback = append(feedback, "✅ Good answer length (compressed but informative)")
	} else if answerLen < 100 {
		feedback = append(feedback, "⚠️  Short answer - may lack detail")
	} else if answerLen > 800 {
		score += 1
		feedback = append(feedback, "⚠️  Long answer - latent compression not optimal")
	} else {
		score += 1
	}

	// Check for reasoning structure
	hasStructure := false
	structureKeywords := []string{"reasoning", "steps", "analysis", "trajectory", "iterations"}
	for _, kw := range structureKeywords {
		if strings.Contains(strings.ToLower(resp.FinalAnswer), kw) {
			hasStructure = true
			break
		}
	}
	if hasStructure {
		score += 2
		feedback = append(feedback, "✅ Contains reasoning structure")
	} else {
		feedback = append(feedback, "⚠️  Missing explicit reasoning steps")
	}

	// Check trace vector
	if len(resp.Trace) > 0 {
		score += 1
		feedback = append(feedback, fmt.Sprintf("✅ Generated %d-dimensional trace vector", len(resp.Trace)))
	}

	// Print feedback
	for _, f := range feedback {
		fmt.Printf("   %s\n", f)
	}

	fmt.Println()
	fmt.Printf("📊 Overall Score: %d/7\n", score)

	if score >= 6 {
		fmt.Println("🌟 Excellent! Latent reasoning produces high-quality output.")
		fmt.Println("   Consider using directly without two-stage refinement for speed.")
	} else if score >= 4 {
		fmt.Println("👍 Good! Latent reasoning provides solid foundation.")
		fmt.Println("   Two-stage refinement will enhance quality further.")
	} else {
		fmt.Println("🔧 Needs work. Two-stage refinement strongly recommended.")
	}
}
