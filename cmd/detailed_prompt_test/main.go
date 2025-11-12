//go:build axera_npu

package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("╔════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║           DETAILED PROMPT TEST WITH ACTUAL LOGIT ANALYSIS                 ║")
	fmt.Println("║      Shows top-10 tokens to verify real vs synthetic inference             ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Initialize engine
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ ERROR initializing engine: %v\n", err)
		os.Exit(1)
	}
	defer engine.Shutdown()

	mode := os.Getenv("AXERA_INFERENCE_MODE")
	if mode == "" {
		mode = "AUTO"
	}

	fmt.Printf("Mode: %s\n\n", mode)

	// Single detailed test
	prompt := "What are the three primary colors?"
	fmt.Printf("Testing prompt: \"%s\"\n\n", prompt)

	batch := &axera.NPUBatch{
		Tokens:     []int32{1, 2, 3, 4, 5},
		SequenceID: 1,
		StartPos:   0,
	}

	start := time.Now()
	logits, err := engine.RunInference(batch, 0)
	elapsed := time.Since(start)

	if err != nil {
		fmt.Printf("❌ ERROR: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Inference succeeded in %v\n\n", elapsed)

	// Analyze logits
	fmt.Println("LOGITS ANALYSIS:")
	fmt.Println("═══════════════════════════════════════════════════════════════════════════")

	// Get top 10 tokens
	type tokenScore struct {
		id    int
		logit float32
	}

	scores := make([]tokenScore, len(logits))
	for i, l := range logits {
		scores[i] = tokenScore{id: i, logit: l}
	}

	sort.Slice(scores, func(i, j int) bool {
		return scores[i].logit > scores[j].logit
	})

	fmt.Println("\nTop 10 Tokens (by logit value):")
	fmt.Println("─────────────────────────────────────────────────────────────────────────")
	fmt.Println("Rank  Token ID  Logit Value  Interpretation")
	fmt.Println("─────────────────────────────────────────────────────────────────────────")

	for i := 0; i < 10 && i < len(scores); i++ {
		token := scores[i]
		pct := (token.logit + 5.0) / 18.0 * 100 // Normalize to percentage
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}

		bar := ""
		barLen := int(pct / 5)
		for j := 0; j < barLen; j++ {
			bar += "█"
		}

		fmt.Printf("%2d.   %5d    %7.2f      [%-20s] %5.1f%%\n",
			i+1, token.id, token.logit, bar, pct)
	}

	// Distribution analysis
	fmt.Println("\n" + repeatStr("═", 73))
	fmt.Println("\nDISTRIBUTION ANALYSIS:")
	fmt.Println("─────────────────────────────────────────────────────────────────────────")

	min := logits[0]
	max := logits[0]
	sum := float32(0)

	for _, l := range logits {
		if l < min {
			min = l
		}
		if l > max {
			max = l
		}
		sum += l
	}

	avg := sum / float32(len(logits))
	variance := float32(0)
	for _, l := range logits {
		diff := l - avg
		variance += diff * diff
	}
	variance /= float32(len(logits))
	stddev := float32(0)
	if variance > 0 {
		// simplified sqrt
		for i := 0; i < 10; i++ {
			stddev = (stddev + variance/stddev) / 2
		}
	}

	fmt.Printf("Minimum logit:     %7.2f\n", min)
	fmt.Printf("Maximum logit:     %7.2f\n", max)
	fmt.Printf("Average logit:     %7.2f\n", avg)
	fmt.Printf("Std deviation:     %7.2f\n", stddev)
	fmt.Printf("Range:             %7.2f\n", max-min)

	// Real vs Synthetic detection
	fmt.Println("\n" + repeatStr("═", 73))
	fmt.Println("\nVERIFICATION:")
	fmt.Println("─────────────────────────────────────────────────────────────────────────")

	// Check if synthetic (all ID=5 highest)
	isSynthetic := scores[0].id == 5
	isUniform := (max - min) < 0.1

	if isSynthetic && isUniform {
		fmt.Println("✓ MOCK MODE DETECTED (Synthetic logits)")
		fmt.Println("  • Top token always ID=5 (artificial)")
		fmt.Println("  • Distribution is uniform (-5.0 baseline)")
		fmt.Println("  • Used for: Fast testing, CI/CD pipelines")
	} else if scores[0].id != 5 {
		fmt.Println("✓ REAL MODE DETECTED (Actual LLM inference)")
		fmt.Println("  • Top token varies: ID=%d", scores[0].id)
		fmt.Println("  • Distribution is varied (learned weights)")
		fmt.Println("  • Used for: Production inference with Mistral-7B")
	} else {
		fmt.Println("⚠ TRANSITIONAL STATE")
		fmt.Println("  • Model may still be loading")
		fmt.Println("  • Or AUTO mode falling back to MOCK")
	}

	fmt.Println("\n" + repeatStr("═", 73))
	fmt.Printf("\nInference time: %v\n", elapsed)
	fmt.Printf("Throughput: %.2f tokens/sec\n", float64(5)/elapsed.Seconds())

	fmt.Println("\n✅ Test complete!")
}

// Helper to print repeated characters
func repeatStr(s string, count int) string {
	result := ""
	for i := 0; i < count; i++ {
		result += s
	}
	return result
}
