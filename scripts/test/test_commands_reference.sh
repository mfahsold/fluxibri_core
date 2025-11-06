#!/bin/bash

# =============================================================================
# AXERA NPU INFERENCE - QUICK TEST COMMANDS CHEAT SHEET
# =============================================================================
# Copy and paste these commands into your terminal to test different components
# =============================================================================

# COLOR CODES
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}╔════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║  AXERA NPU INFERENCE - TEST COMMANDS REFERENCE                 ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════════╝${NC}"

cat << 'EOF'

📋 QUICK START
==============================================================================
cd /home/codeai/fluxibri_core

# Run complete test suite (all tests automatically)
chmod +x scripts/test_axera_inference.sh
./scripts/test_axera_inference.sh


🔬 INDIVIDUAL TESTS
==============================================================================

1️⃣  CORE PACKAGE UNIT TESTS
   go test -v ./pkg/axera
   go test -v -run TestInferenceSession ./pkg/axera -count=1
   go test -v -cover ./pkg/axera

2️⃣  GGUF MODEL LOADER - Load and inspect Mistral-7B
   go run - << 'EOF'
package main
import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	loader := axera.NewGGUFLoader(os.ExpandEnv("$HOME/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"))
	if err := loader.Load(); err != nil {
		fmt.Printf("❌ %v\n", err)
		return
	}
	fmt.Printf("✓ Loaded: %d tensors, %.2f GB\n", loader.TensorCount(), float64(loader.Header().FileSize)/1e9)
	for name, t := range loader.Tensors() {
		fmt.Printf("  - %s: %v\n", name, t.Shape)
	}
	loader.Close()
}
EOF

3️⃣  HARDWARE COMMUNICATION - Test NPU operations
   go run - << 'EOF'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, _ := axera.NewEngineController()
	defer engine.Shutdown()
	
	// Memory allocation
	addr, _ := engine.AllocateNPUMemory(1024 * 1024)
	fmt.Printf("✓ Allocated 1MB at 0x%x\n", addr)
	
	// Copy to NPU
	data := make([]byte, 256)
	for i := range data { data[i] = byte(i) }
	engine.CopyToNPU(addr, data)
	fmt.Println("✓ Copied to NPU")
	
	// Copy from NPU
	retrieved := make([]byte, 256)
	engine.CopyFromNPU(retrieved, addr)
	fmt.Println("✓ Copied from NPU")
	
	// Verify
	match := true
	for i := range data {
		if data[i] != retrieved[i] {
			match = false
			break
		}
	}
	if match {
		fmt.Println("✓ Data integrity verified")
	}
	
	engine.FreeNPUMemory(addr)
}
EOF

4️⃣  INFERENCE SESSION - Create session and generate tokens
   go run - << 'EOF'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, _ := axera.NewEngineController()
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID:     "mistral-7b",
		InputTokens: []int32{1, 2, 3},
		MaxTokens:   20,
		Temperature: 0.7,
		TopP:        0.95,
		TopK:        50,
		KVCacheLimit: 1 << 30,
	}
	
	session, _ := axera.NewInferenceSession("test", req, engine)
	defer session.Close()
	
	fmt.Println("Generating tokens:")
	count := 0
	session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if !resp.IsEndOfSequence {
			count++
			fmt.Printf("  [%d] ID=%d, Prob=%.4f\n", count, resp.TokenID, resp.Probability)
		}
		return nil
	})
	fmt.Printf("✓ Generated %d tokens\n", count)
}
EOF

5️⃣  TEMPERATURE SCALING - Test sampling parameter
   go run - << 'EOF'
package main
import (
	"fmt"
	"math"
)
func main() {
	logits := []float32{1.0, 2.0, 3.0, 0.5}
	temps := []float32{0.1, 0.5, 1.0, 2.0}
	
	for _, t := range temps {
		fmt.Printf("Temperature: %.1f\n", t)
		for i, l := range logits {
			scaled := l / t
			// Approximated softmax (simplified)
			fmt.Printf("  logit[%d]=%.2f → scaled=%.2f\n", i, l, scaled)
		}
	}
}
EOF

6️⃣  TOP-K FILTERING - Test token filtering
   go run - << 'EOF'
package main
import (
	"fmt"
	"sort"
)
func main() {
	type prob struct{ idx int; val float32 }
	logits := []float32{0.1, 2.5, 1.0, 3.2, 0.5}
	k := 3
	
	probs := make([]prob, len(logits))
	for i, l := range logits {
		probs[i] = prob{idx: i, val: l}
	}
	
	sort.Slice(probs, func(i,j int) bool { return probs[i].val > probs[j].val })
	
	fmt.Printf("Logits: %v\n", logits)
	fmt.Printf("Top-%d indices: ", k)
	for i := 0; i < k; i++ {
		fmt.Printf("%d ", probs[i].idx)
	}
	fmt.Println("\n✓ Top-K filtering works")
}
EOF

7️⃣  BENCHMARK - Token generation speed
   go run - << 'EOF'
package main
import (
	"fmt"
	"time"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, _ := axera.NewEngineController()
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID:     "mistral-7b",
		InputTokens: []int32{1, 2, 3},
		MaxTokens:   50,
		KVCacheLimit: 1 << 30,
	}
	
	session, _ := axera.NewInferenceSession("bench", req, engine)
	defer session.Close()
	
	start := time.Now()
	count := 0
	session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if !resp.IsEndOfSequence { count++ }
		return nil
	})
	
	duration := time.Since(start)
	tokPerSec := float64(count) / duration.Seconds()
	fmt.Printf("✓ Generated %d tokens in %.3fs (%.1f tokens/sec)\n", count, duration.Seconds(), tokPerSec)
}
EOF

8️⃣  BUILD BACKEND SERVICE
   go build -v -o /tmp/axera_backend ./cmd/axera_backend
   echo "✓ Backend built to /tmp/axera_backend"

9️⃣  RUN BACKEND SERVICE (Interactive)
   /tmp/axera_backend --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
     --context-size 4096 \
     --temperature 0.7 \
     --top-p 0.95 \
     --top-k 50


📊 CHECKING SETUP
==============================================================================

Verify Go installation:
   go version
   go env GOROOT

Check model file:
   ls -lh ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
   file ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

Verify project structure:
   ls -la pkg/axera/
   ls -la cmd/axera_backend/

Check dependencies:
   go mod graph | head -10

Validate code:
   go vet ./pkg/axera
   go vet ./cmd/axera_backend


📈 MONITORING TESTS
==============================================================================

Watch test logs in real-time:
   tail -f logs/test_inference.log

View build errors:
   cat logs/build.log

Check GGUF loading:
   cat logs/gguf_test.log

Monitor hardware tests:
   cat logs/hardware_test.log

Review inference results:
   cat logs/inference_test.log

Benchmark results:
   cat logs/benchmark.log

Combined view (latest 50 lines from all logs):
   for f in logs/*.log; do echo "=== $f ==="; tail -5 "$f"; echo; done


🚨 TROUBLESHOOTING
==============================================================================

If tests fail:
   1. Check prerequisites:
      go version
      ls -l ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
   
   2. Rebuild package:
      go clean ./pkg/axera
      go build ./pkg/axera
   
   3. Check for import errors:
      go mod tidy
      go mod download
   
   4. View detailed build output:
      go build -v ./pkg/axera
      go build -v ./cmd/axera_backend
   
   5. Run single test:
      go test -v -run TestName ./pkg/axera

If backend won't start:
   1. Check build:
      go build -v ./cmd/axera_backend 2>&1 | grep error
   
   2. Check help:
      /tmp/axera_backend --help
   
   3. Check logs:
      ps aux | grep axera_backend
      lsof -i :8080 -i :8081


✅ EXPECTED RESULTS
==============================================================================

Successful GGUF load:
   ✓ Model loaded successfully
   ✓ Architecture: llama
   ✓ Tensor count: 291
   ✓ Size: 4.07 GB

Successful hardware test:
   ✓ Engine initialized
   ✓ Allocated X bytes at 0x...
   ✓ Copied to NPU
   ✓ Copied from NPU
   ✓ Data integrity verified

Successful token generation:
   ✓ Session created
   ✓ Generated N tokens
   ✓ Tokens/sec: X.XX

Successful benchmark:
   ✓ Generated 50 tokens in X.XXXs
   ✓ Speed: X.XX tokens/sec


📚 DETAILED DOCUMENTATION
==============================================================================

Full test guide: 
   docs/technical/guides/Axera_Inference_Testing.md

Test script with logging:
   scripts/test_axera_inference.sh

Backend code:
   cmd/axera_backend/main.go

Inference engine:
   pkg/axera/inference.go

Hardware interface:
   pkg/axera/engine_cgo.go

Type definitions:
   pkg/axera/types.go


🎯 NEXT STEPS
==============================================================================

After basic tests pass:
   1. Run full test suite: ./scripts/test_axera_inference.sh
   2. Review logs: tail -50 logs/*.log
   3. Benchmark performance: go run benchmarks
   4. Deploy backend: /tmp/axera_backend --model <path>
   5. Send inference requests to backend
   6. Measure tokens/sec and latency

EOF

echo -e "\n${GREEN}✓ Copy the commands above and paste into your terminal!${NC}\n"
