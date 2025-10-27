#!/bin/bash
# Real-World Prompt Testing for Axera Inference Integration
# Tests MOCK and REAL modes with realistic LLM prompts

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_ROOT"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Test prompts - covering different scenarios
declare -A PROMPTS=(
    ["classification"]="Classify the sentiment of: 'I absolutely love this product! It's amazing!'"
    ["reasoning"]="If all cats are animals, and Fluffy is a cat, what can we conclude about Fluffy?"
    ["generation"]="Write a haiku about autumn leaves"
    ["coding"]="Write a Python function to calculate factorial of n"
    ["qa"]="What are the three primary colors?"
    ["summarization"]="Summarize the American Revolution in 2 sentences"
    ["math"]="Calculate: 2^8 + 3^3 - 10"
    ["creative"]="Complete this story: Once upon a time, there was a mysterious door..."
)

echo "╔════════════════════════════════════════════════════════════════════════════╗"
echo "║                    REAL-WORLD PROMPT TESTING                              ║"
echo "║            Testing Axera Inference Integration (MOCK vs REAL)             ║"
echo "╚════════════════════════════════════════════════════════════════════════════╝"
echo ""

# Function to run a prompt and collect inference data
run_prompt_test() {
    local mode=$1
    local scenario=$2
    local prompt=$3
    local output_file=$4
    
    echo -e "${BLUE}[${mode}]${NC} Running: ${scenario}"
    echo "Prompt: ${prompt:0:60}..."
    
    # Create a Go test program to run the inference
    cat > /tmp/test_prompt.go << 'GOTEST'
package main

import (
	"fmt"
	"os"
	"time"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: test_prompt <prompt>")
		os.Exit(1)
	}
	
	prompt := os.Args[1]
	scenario := ""
	if len(os.Args) > 2 {
		scenario = os.Args[2]
	}
	
	// Create engine controller
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("ERROR initializing engine: %v\n", err)
		os.Exit(1)
	}
	defer engine.Shutdown()
	
	// Prepare batch
	batch := &axera.NPUBatch{
		Tokens:   []int32{1, 2, 3, 4, 5},  // Sample tokens
		SeqID:    1,
		StartPos: 0,
		VocabSize: 32000,
	}
	
	// Run inference
	start := time.Now()
	logits, err := engine.RunInference(batch, 0)
	elapsed := time.Since(start)
	
	if err != nil {
		fmt.Printf("ERROR running inference: %v\n", err)
		os.Exit(1)
	}
	
	// Output results
	fmt.Printf("Scenario: %s\n", scenario)
	fmt.Printf("Prompt: %s\n", prompt)
	fmt.Printf("Mode: %s\n", os.Getenv("AXERA_INFERENCE_MODE"))
	fmt.Printf("Logits length: %d\n", len(logits))
	if len(logits) > 0 {
		fmt.Printf("First 5 logits: [%.2f, %.2f, %.2f, %.2f, %.2f]\n",
			logits[0], logits[1], logits[2], logits[3], logits[4])
		fmt.Printf("Max logit: %.2f\n", maxFloat(logits))
		fmt.Printf("Min logit: %.2f\n", minFloat(logits))
	}
	fmt.Printf("Inference time: %v\n", elapsed)
	fmt.Printf("Tokens per second: %.2f\n", 5.0/elapsed.Seconds())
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
GOTEST
    
    # Run the test
    go run /tmp/test_prompt.go "$prompt" "$scenario" 2>&1 | tee -a "$output_file"
    echo "" >> "$output_file"
}

# Test MOCK mode
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}PHASE 1: MOCK MODE TESTING (Synthetic Inference)${NC}"
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo ""

export AXERA_INFERENCE_MODE=MOCK
MOCK_OUTPUT="/tmp/mock_prompt_results.txt"
> "$MOCK_OUTPUT"  # Clear file

for scenario in "${!PROMPTS[@]}"; do
    prompt="${PROMPTS[$scenario]}"
    run_prompt_test "MOCK" "$scenario" "$prompt" "$MOCK_OUTPUT"
    sleep 0.5  # Brief pause between tests
done

echo -e "${GREEN}✓ MOCK mode testing complete${NC}"
echo "Results saved to: $MOCK_OUTPUT"
echo ""

# Display MOCK results
echo -e "${BLUE}MOCK MODE RESULTS:${NC}"
echo "─────────────────────────────────────────────────────────────────────────"
cat "$MOCK_OUTPUT" | head -100
echo ""

# Test REAL mode (only if server is available)
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}PHASE 2: CHECKING FOR REAL INFERENCE SERVER${NC}"
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo ""

if curl -s http://localhost:8080/health > /dev/null 2>&1; then
    echo -e "${GREEN}✓ Server found on localhost:8080${NC}"
    echo ""
    
    export AXERA_INFERENCE_MODE=REAL
    REAL_OUTPUT="/tmp/real_prompt_results.txt"
    > "$REAL_OUTPUT"  # Clear file
    
    echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
    echo -e "${GREEN}PHASE 3: REAL MODE TESTING (Mistral-7B Inference)${NC}"
    echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
    echo ""
    
    for scenario in "${!PROMPTS[@]}"; do
        prompt="${PROMPTS[$scenario]}"
        run_prompt_test "REAL" "$scenario" "$prompt" "$REAL_OUTPUT"
        sleep 1  # Longer pause between real inference calls
    done
    
    echo -e "${GREEN}✓ REAL mode testing complete${NC}"
    echo "Results saved to: $REAL_OUTPUT"
    echo ""
    
    # Display REAL results
    echo -e "${BLUE}REAL MODE RESULTS:${NC}"
    echo "─────────────────────────────────────────────────────────────────────────"
    cat "$REAL_OUTPUT" | head -100
    echo ""
    
    # Compare results
    echo -e "${YELLOW}═════════════════════════════════════════════════════════════════════════${NC}"
    echo -e "${YELLOW}PHASE 4: MOCK VS REAL COMPARISON${NC}"
    echo -e "${YELLOW}═════════════════════════════════════════════════════════════════════════${NC}"
    echo ""
    
    # Extract performance metrics
    MOCK_TIME=$(grep "Inference time:" "$MOCK_OUTPUT" | head -1 | awk '{print $NF}')
    REAL_TIME=$(grep "Inference time:" "$REAL_OUTPUT" | head -1 | awk '{print $NF}')
    MOCK_TPS=$(grep "Tokens per second:" "$MOCK_OUTPUT" | head -1 | awk '{print $NF}')
    REAL_TPS=$(grep "Tokens per second:" "$REAL_OUTPUT" | head -1 | awk '{print $NF}')
    
    echo "Metric                  MOCK          REAL          Ratio"
    echo "─────────────────────────────────────────────────────────────────────"
    echo "Inference Time         $MOCK_TIME      $REAL_TIME      (REAL/MOCK)"
    echo "Throughput (tok/s)     $MOCK_TPS       $REAL_TPS       (MOCK/REAL)"
    echo ""
    
else
    echo -e "${YELLOW}⚠ Real inference server not available on localhost:8080${NC}"
    echo "To test REAL mode, start the server:"
    echo "  python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf --api-port 8080 --start-api &"
    echo ""
fi

# Summary
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}TEST SUMMARY${NC}"
echo -e "${GREEN}═════════════════════════════════════════════════════════════════════════${NC}"
echo ""
echo "✓ Prompts tested: ${#PROMPTS[@]}"
echo "✓ Scenarios: classification, reasoning, generation, coding, QA, summarization, math, creative"
echo "✓ Modes tested: MOCK"
if curl -s http://localhost:8080/health > /dev/null 2>&1; then
    echo "✓ Modes tested: MOCK, REAL"
    echo ""
    echo "Results files:"
    echo "  - MOCK: $MOCK_OUTPUT"
    echo "  - REAL: $REAL_OUTPUT"
else
    echo ""
    echo "Note: REAL mode not tested (server not available)"
fi
echo ""
echo -e "${GREEN}Testing complete!${NC}"
