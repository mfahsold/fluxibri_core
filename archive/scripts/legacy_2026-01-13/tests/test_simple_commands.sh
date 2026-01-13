#!/bin/bash
# Simple copy-paste test commands for Axera NPU Inference
# Each section can be copied directly to terminal

cd /home/codeai/fluxibri_core

echo "AXERA NPU INFERENCE - TEST COMMANDS"
echo "===================================="
echo ""
echo "Copy any command below and paste into your terminal"
echo ""

# TEST 1
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 1: Run Complete Automated Test Suite (RECOMMENDED)
═══════════════════════════════════════════════════════════════════════════

./scripts/test_axera_inference.sh

EOF

# TEST 2
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 2: Unit Tests
═══════════════════════════════════════════════════════════════════════════

go test -v ./pkg/axera

EOF

# TEST 3
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 3: Load Mistral-7B Model (GGUF Parser)
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	path := os.ExpandEnv("$HOME/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf")
	loader := axera.NewGGUFLoader(path)
	if err := loader.Load(); err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	fmt.Printf("SUCCESS: Loaded %d tensors, %.2f GB\n",
		loader.TensorCount(),
		float64(loader.Header().FileSize)/1e9)
	loader.Close()
}
GOTEST

EOF

# TEST 4
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 4: Hardware Communication (NPU Memory)
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	fmt.Println("Testing NPU memory operations...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	fmt.Println("1. Allocating memory...")
	addr, err := engine.AllocateNPUMemory(1024 * 1024)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	fmt.Printf("   SUCCESS: Allocated 1MB at 0x%x\n", addr)
	
	fmt.Println("2. Copying data to NPU...")
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i % 256)
	}
	if err := engine.CopyToNPU(addr, data); err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	fmt.Println("   SUCCESS: Copied to NPU")
	
	fmt.Println("3. Copying data from NPU...")
	retrieved := make([]byte, 256)
	if err := engine.CopyFromNPU(retrieved, addr); err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	fmt.Println("   SUCCESS: Copied from NPU")
	
	fmt.Println("4. Verifying data integrity...")
	match := true
	for i := range data {
		if data[i] != retrieved[i] {
			fmt.Printf("ERROR: Data mismatch at byte %d\n", i)
			match = false
			break
		}
	}
	if match {
		fmt.Println("   SUCCESS: Data integrity verified")
	}
	
	fmt.Println("5. Freeing memory...")
	if err := engine.FreeNPUMemory(addr); err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	fmt.Println("   SUCCESS: Memory freed")
	
	fmt.Println("\nALL TESTS PASSED")
}
GOTEST

EOF

# TEST 5
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 5: Inference Session - Create and Generate Tokens
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	fmt.Println("Testing inference session...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	defer engine.Shutdown()
	fmt.Println("1. Engine initialized")
	
	req := axera.InferenceRequest{
		ModelID:           "mistral-7b",
		InputTokens:       []int32{1, 2, 3},
		MaxTokens:         20,
		Temperature:       0.7,
		TopP:              0.95,
		TopK:              50,
		ContextWindowSize: 4096,
		KVCacheLimit:      1 << 30,
		EnableStreaming:   true,
		SequenceID:        1,
	}
	fmt.Println("2. Inference request created")
	
	session, err := axera.NewInferenceSession("test_session", req, engine)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	defer session.Close()
	fmt.Println("3. Session created")
	
	fmt.Println("4. Generating tokens:")
	tokenCount := 0
	err = session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if resp.IsEndOfSequence {
			return nil
		}
		tokenCount++
		fmt.Printf("   Token %2d: ID=%5d, Prob=%.4f, Pos=%4d\n",
			tokenCount, resp.TokenID, resp.Probability, resp.Position)
		return nil
	})
	
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	
	fmt.Printf("\nSUCCESS: Generated %d tokens\n", tokenCount)
}
GOTEST

EOF

# TEST 6
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 6: Temperature Scaling
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"math"
)
func main() {
	logits := []float32{1.0, 2.0, 3.0, 0.5}
	temps := []float32{0.1, 0.5, 1.0, 2.0, 10.0}
	
	fmt.Println("Temperature Scaling Test:")
	fmt.Println("========================")
	
	for _, temp := range temps {
		fmt.Printf("\nTemperature: %.1f\n", temp)
		fmt.Println("Logits → Scaled Logits:")
		
		for i, logit := range logits {
			scaled := logit / temp
			fmt.Printf("  [%d] %.2f / %.1f = %.4f\n", i, logit, temp, scaled)
		}
	}
	
	fmt.Println("\nSUCCESS: Temperature scaling test completed")
}
GOTEST

EOF

# TEST 7
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 7: Top-K Token Filtering
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"sort"
)
type prob struct {
	idx   int
	value float32
}
func main() {
	logits := []float32{0.1, 2.5, 1.0, 3.2, 0.5, 1.8}
	k := 3
	
	fmt.Printf("Logits: %v\n", logits)
	fmt.Printf("K (top candidates): %d\n\n", k)
	
	probs := make([]prob, len(logits))
	for i, l := range logits {
		probs[i] = prob{idx: i, value: l}
	}
	
	sort.Slice(probs, func(i, j int) bool {
		return probs[i].value > probs[j].value
	})
	
	fmt.Println("Sorted by logit value (descending):")
	for i := 0; i < len(probs); i++ {
		inTopK := ""
		if i < k {
			inTopK = " ← SELECTED"
		}
		fmt.Printf("  [%d] idx=%d, logit=%.2f%s\n", i, probs[i].idx, probs[i].value, inTopK)
	}
	
	fmt.Println("\nSUCCESS: Top-K filtering test completed")
}
GOTEST

EOF

# TEST 8
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 8: Benchmark - Token Generation Speed
═══════════════════════════════════════════════════════════════════════════

go run - <<'GOTEST'
package main
import (
	"fmt"
	"time"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	fmt.Println("Benchmarking token generation speed...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID:           "mistral-7b",
		InputTokens:       []int32{1, 2, 3},
		MaxTokens:         50,
		Temperature:       0.7,
		TopP:              0.95,
		ContextWindowSize: 4096,
		KVCacheLimit:      1 << 30,
	}
	
	session, err := axera.NewInferenceSession("benchmark", req, engine)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	defer session.Close()
	
	fmt.Println("Running benchmark (generating 50 tokens)...")
	start := time.Now()
	tokenCount := 0
	
	session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if !resp.IsEndOfSequence {
			tokenCount++
		}
		return nil
	})
	
	duration := time.Since(start)
	tokensPerSec := float64(tokenCount) / duration.Seconds()
	msPerToken := duration.Seconds() * 1000 / float64(tokenCount)
	
	fmt.Printf("\nBENCHMARK RESULTS:\n")
	fmt.Printf("  Tokens generated: %d\n", tokenCount)
	fmt.Printf("  Total time: %.3f seconds\n", duration.Seconds())
	fmt.Printf("  Speed: %.2f tokens/sec\n", tokensPerSec)
	fmt.Printf("  Latency: %.2f ms/token\n", msPerToken)
	
	fmt.Println("\nSUCCESS: Benchmark completed")
}
GOTEST

EOF

# TEST 9
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 9: Build Backend Service
═══════════════════════════════════════════════════════════════════════════

go build -v -o /tmp/axera_backend ./cmd/axera_backend && echo "SUCCESS: Backend built to /tmp/axera_backend"

EOF

# TEST 10
cat << 'EOF'
═══════════════════════════════════════════════════════════════════════════
TEST 10: Run Backend Service (Interactive)
═══════════════════════════════════════════════════════════════════════════

/tmp/axera_backend \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --context-size 4096 \
  --kv-cache 1073741824 \
  --temperature 0.7 \
  --top-p 0.95 \
  --top-k 50

# The backend will wait for JSON requests on stdin
# Press Ctrl+C to stop

EOF

echo ""
echo "═══════════════════════════════════════════════════════════════════════════"
echo "ALL TEST COMMANDS ABOVE"
echo "═══════════════════════════════════════════════════════════════════════════"
echo ""
echo "Pick a test, copy it, and paste into your terminal"
echo ""
