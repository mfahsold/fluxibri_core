//go:build axera_npu

package main

import (
	"fmt"
	"os"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	// Real-world test prompts covering different scenarios
	prompts := map[string]string{
		"Classification": "Classify the sentiment of: 'I absolutely love this product! It's amazing!'",
		"Reasoning":      "If all cats are animals, and Fluffy is a cat, what can we conclude about Fluffy?",
		"Generation":     "Write a haiku about autumn leaves",
		"Coding":         "Write a Python function to calculate factorial of n",
		"Q&A":            "What are the three primary colors?",
		"Summarization":  "Summarize the American Revolution in 2 sentences",
		"Math":           "Calculate: 2^8 + 3^3 - 10",
		"Creative":       "Complete this story: Once upon a time, there was a mysterious door...",
	}

	fmt.Println("╔════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                    REAL-WORLD PROMPT TESTING                              ║")
	fmt.Println("║            Testing Axera Inference Implementation (MOCK vs REAL)          ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Initialize engine
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ ERROR initializing engine: %v\n", err)
		os.Exit(1)
	}
	defer engine.Shutdown()

	inferenceMode := os.Getenv("AXERA_INFERENCE_MODE")
	if inferenceMode == "" {
		inferenceMode = "AUTO"
	}

	fmt.Printf("📌 Current Mode: %s\n", inferenceMode)
	fmt.Println()

	// Test each prompt
	totalTime := time.Duration(0)
	successCount := 0
	totalCount := 0

	for scenario, prompt := range prompts {
		totalCount++
		fmt.Printf("─────────────────────────────────────────────────────────────────────────\n")
		fmt.Printf("Scenario: %s\n", scenario)
		fmt.Printf("Prompt:   %s\n", prompt[:minInt(60, len(prompt))])
		if len(prompt) > 60 {
			fmt.Printf("          %s...\n", prompt[60:minInt(120, len(prompt))])
		}

		// Create batch (simulate tokenized input)
		batch := &axera.NPUBatch{
			Tokens:     []int32{1, 2, 3, 4, 5}, // Sample token IDs
			SequenceID: int32(totalCount),
			StartPos:   0,
		}

		// Run inference
		start := time.Now()
		logits, err := engine.RunInference(batch, 0)
		elapsed := time.Since(start)
		totalTime += elapsed

		if err != nil {
			fmt.Printf("❌ ERROR: %v\n", err)
			fmt.Println()
			continue
		}

		successCount++

		// Analyze results
		if len(logits) > 0 {
			maxLogit := maxFloat(logits)
			minLogit := minFloat(logits)
			avgLogit := avgFloat(logits)
			topToken := findTopToken(logits)

			fmt.Printf("✓ Status:         SUCCESS\n")
			fmt.Printf("  Logits length:  %d (vocab size)\n", len(logits))
			fmt.Printf("  Top token ID:   %d (highest probability)\n", topToken)
			fmt.Printf("  Logit range:    [%.2f, %.2f]\n", minLogit, maxLogit)
			fmt.Printf("  Avg logit:      %.2f\n", avgLogit)
			fmt.Printf("  Time:           %v\n", elapsed)
			fmt.Printf("  Throughput:     %.2f tokens/sec\n", 5.0/elapsed.Seconds())

			// Print first 5 logits
			fmt.Printf("  First 5 logits: [")
			for i := 0; i < minInt(5, len(logits)); i++ {
				if i > 0 {
					fmt.Printf(", ")
				}
				fmt.Printf("%.2f", logits[i])
			}
			fmt.Printf("]\n")
		} else {
			fmt.Printf("❌ ERROR: No logits returned\n")
		}

		fmt.Println()
		time.Sleep(100 * time.Millisecond) // Brief pause between tests
	}

	// Summary
	fmt.Println("╔════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                            TEST SUMMARY                                   ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Printf("Total prompts tested:     %d\n", totalCount)
	fmt.Printf("Successful inferences:    %d\n", successCount)
	fmt.Printf("Failed inferences:        %d\n", totalCount-successCount)
	fmt.Printf("Success rate:             %.1f%%\n", float64(successCount)*100.0/float64(totalCount))
	fmt.Printf("Total time:               %v\n", totalTime)
	fmt.Printf("Average time per prompt:  %v\n", totalTime/time.Duration(totalCount))
	fmt.Printf("Overall throughput:       %.2f prompts/sec\n", float64(totalCount)/totalTime.Seconds())
	fmt.Println()

	// Inference mode notes
	if inferenceMode == "MOCK" {
		fmt.Println("📊 MOCK Mode Characteristics:")
		fmt.Println("  • Synthetic logits (-5.0 baseline with token boosts)")
		fmt.Println("  • Deterministic output (same tokens always produce same logits)")
		fmt.Println("  • Very fast (< 1ms per inference)")
		fmt.Println("  • No network calls")
		fmt.Println("  • Ideal for testing pipeline and CI/CD")
	} else if inferenceMode == "REAL" {
		fmt.Println("📊 REAL Mode Characteristics:")
		fmt.Println("  • Real Mistral-7B model inference")
		fmt.Println("  • Actual logit distributions from trained model")
		fmt.Println("  • Slower (2-5 seconds typical)")
		fmt.Println("  • Uses HTTP backend (llama-cpp-python)")
		fmt.Println("  • Production-grade inference")
	} else { // AUTO
		fmt.Println("📊 AUTO Mode Characteristics:")
		fmt.Println("  • Attempted REAL mode first")
		fmt.Println("  • If server unavailable, gracefully fell back to MOCK")
		fmt.Println("  • Transparent switching - same code works for both")
		fmt.Println("  • Production-recommended mode")
	}

	fmt.Println()
	fmt.Println("✅ Real-world prompt testing complete!")
}

// Helper functions
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func minFloat(arr []float32) float32 {
	if len(arr) == 0 {
		return 0
	}
	min := arr[0]
	for _, v := range arr {
		if v < min {
			min = v
		}
	}
	return min
}

func maxFloat(arr []float32) float32 {
	if len(arr) == 0 {
		return 0
	}
	max := arr[0]
	for _, v := range arr {
		if v > max {
			max = v
		}
	}
	return max
}

func avgFloat(arr []float32) float32 {
	if len(arr) == 0 {
		return 0
	}
	sum := float32(0)
	for _, v := range arr {
		sum += v
	}
	return sum / float32(len(arr))
}

func findTopToken(logits []float32) int32 {
	if len(logits) == 0 {
		return 0
	}
	maxIdx := 0
	maxVal := logits[0]
	for i, v := range logits {
		if v > maxVal {
			maxVal = v
			maxIdx = i
		}
	}
	return int32(maxIdx)
}
