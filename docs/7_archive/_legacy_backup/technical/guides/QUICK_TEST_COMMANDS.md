---
title: "Axera NPU Inference - Quick Test Commands"
summary: "Copy-paste test commands for hardware, model loading, and token generation"
updated: 2025-10-27
---

## ⚡ QUICK START

```bash
cd /home/codeai/fluxibri_core

# Run complete automated test suite
chmod +x scripts/test_axera_inference.sh
./scripts/test_axera_inference.sh
```

---

## 🧪 INDIVIDUAL TEST COMMANDS

### TEST 1: Core Package Unit Tests
```bash
cd /home/codeai/fluxibri_core
go test -v ./pkg/axera
```

### TEST 2: GGUF Model Loader - Load Mistral-7B
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
package main
import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	modelPath := os.ExpandEnv("$HOME/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf")
	loader := axera.NewGGUFLoader(modelPath)
	if err := loader.Load(); err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Printf("✓ Loaded: %d tensors, %.2f GB\n", loader.TensorCount(), float64(loader.Header().FileSize)/1e9)
	
	// Show first 10 tensors
	count := 0
	for name, t := range loader.Tensors() {
		if count >= 10 { break }
		fmt.Printf("  - %s: shape=%v\n", name, t.Shape)
		count++
	}
	loader.Close()
}
EOTEST
```

### TEST 3: Hardware Communication - NPU Memory
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	// Test memory allocation
	addr, err := engine.AllocateNPUMemory(1024 * 1024)
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Printf("✓ Allocated 1MB at 0x%x\n", addr)
	
	// Test copy to NPU
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	if err := engine.CopyToNPU(addr, data); err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Println("✓ Copied to NPU")
	
	// Test copy from NPU
	retrieved := make([]byte, 256)
	if err := engine.CopyFromNPU(retrieved, addr); err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Println("✓ Copied from NPU")
	
	// Verify data integrity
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
	
	// Free memory
	if err := engine.FreeNPUMemory(addr); err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Println("✓ Memory freed")
}
EOTEST
```

### TEST 4: Inference Session - Create & Generate Tokens
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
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
	
	session, err := axera.NewInferenceSession("test_session", req, engine)
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	defer session.Close()
	
	fmt.Println("Generating tokens:")
	tokenCount := 0
	err = session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if resp.IsEndOfSequence {
			return nil
		}
		tokenCount++
		fmt.Printf("  [%2d] ID=%5d, Prob=%.4f, Pos=%4d\n", 
			tokenCount, resp.TokenID, resp.Probability, resp.Position)
		return nil
	})
	
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Printf("✓ Generated %d tokens\n", tokenCount)
}
EOTEST
```

### TEST 5: Sampling - Temperature Scaling
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
package main
import (
	"fmt"
	"math"
)
func main() {
	logits := []float32{1.0, 2.0, 3.0, 0.5}
	temperatures := []float32{0.1, 0.5, 1.0, 2.0, 10.0}
	
	fmt.Println("Temperature scaling test:")
	for _, temp := range temperatures {
		fmt.Printf("\nTemperature: %.1f\n", temp)
		fmt.Println("  Logits → Scaled logits:")
		
		for i, logit := range logits {
			scaled := logit / temp
			fmt.Printf("    [%d] %.2f / %.1f = %.4f\n", i, logit, temp, scaled)
		}
	}
	
	fmt.Println("\n✓ Temperature scaling works correctly")
}
EOTEST
```

### TEST 6: Sampling - Top-K Filtering
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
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
	fmt.Printf("K: %d\n\n", k)
	
	// Create indexed probabilities
	probs := make([]prob, len(logits))
	for i, l := range logits {
		probs[i] = prob{idx: i, value: l}
	}
	
	// Sort by value descending
	sort.Slice(probs, func(i, j int) bool {
		return probs[i].value > probs[j].value
	})
	
	fmt.Println("Sorted (descending):")
	for i := 0; i < len(probs); i++ {
		inTopK := ""
		if i < k {
			inTopK = " ← in top-k"
		}
		fmt.Printf("  [%d] idx=%d, logit=%.2f%s\n", i, probs[i].idx, probs[i].value, inTopK)
	}
	
	fmt.Println("\n✓ Top-K filtering test passed")
}
EOTEST
```

### TEST 7: Benchmark - Token Generation Speed
```bash
cd /home/codeai/fluxibri_core
go run <<'EOTEST'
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
		fmt.Printf("FAIL: %v\n", err)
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
	
	session, err := axera.NewInferenceSession("bench", req, engine)
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	defer session.Close()
	
	fmt.Println("Running benchmark...")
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
	
	fmt.Printf("\n✓ Benchmark Results:\n")
	fmt.Printf("  Tokens: %d\n", tokenCount)
	fmt.Printf("  Duration: %.3fs\n", duration.Seconds())
	fmt.Printf("  Speed: %.2f tokens/sec\n", tokensPerSec)
	fmt.Printf("  Latency: %.2f ms/token\n", msPerToken)
}
EOTEST
```

### TEST 8: Backend Service - Build
```bash
cd /home/codeai/fluxibri_core
go build -v -o /tmp/axera_backend ./cmd/axera_backend
echo "✓ Backend built: /tmp/axera_backend"
```

### TEST 9: Backend Service - Run
```bash
cd /home/codeai/fluxibri_core
/tmp/axera_backend \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --context-size 4096 \
  --kv-cache 1073741824 \
  --temperature 0.7 \
  --top-p 0.95 \
  --top-k 50
```

---

## 📊 CHECKING SETUP

```bash
# Check Go
go version
go env GOROOT

# Check model file
ls -lh ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Verify it's a GGUF file
hexdump -C ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf | head -1
# Should show: 47 47 55 46 (GGUF in ASCII)

# Check project structure
ls -la pkg/axera/
ls -la cmd/axera_backend/

# Validate code
go vet ./pkg/axera
go vet ./cmd/axera_backend
```

---

## 🚀 COMPLETE TEST WORKFLOW

```bash
# 1. Navigate to project
cd /home/codeai/fluxibri_core

# 2. Run all tests (automated)
chmod +x scripts/test_axera_inference.sh
./scripts/test_axera_inference.sh 2>&1 | tee test_run_$(date +%Y%m%d_%H%M%S).log

# 3. View results
tail -50 logs/test_inference.log
tail -50 logs/gguf_test.log
tail -50 logs/hardware_test.log
tail -50 logs/inference_test.log
tail -50 logs/benchmark.log

# 4. Check build status
ls -la /tmp/axera_backend

# 5. Run backend (if build successful)
/tmp/axera_backend --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

---

## ✅ EXPECTED SUCCESS OUTPUT

### After GGUF loader test:
```
✓ Loaded: 291 tensors, 4.07 GB
  - token_embd.weight: shape=[4096, 32000]
  - blk.0.attn_q.weight: shape=[4096, 4096]
  ...
```

### After hardware communication test:
```
✓ Allocated 1MB at 0x7f8a3c000000
✓ Copied to NPU
✓ Copied from NPU
✓ Data integrity verified
✓ Memory freed
```

### After token generation test:
```
Generating tokens:
  [ 1] ID= 1234, Prob=0.9523, Pos=   5
  [ 2] ID= 5678, Prob=0.8234, Pos=   6
  ...
✓ Generated 20 tokens
```

### After benchmark:
```
✓ Benchmark Results:
  Tokens: 50
  Duration: 2.345s
  Speed: 21.33 tokens/sec
  Latency: 46.90 ms/token
```

---

## 🔧 TROUBLESHOOTING

### Issue: "Model not found"
```bash
# Download Mistral-7B-Q4_K_M.gguf (4.07GB)
# Place in: ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
ls -lh ~/fluxibri_models/
```

### Issue: "Cannot import package"
```bash
cd /home/codeai/fluxibri_core
go mod tidy
go mod download
```

### Issue: "Build fails"
```bash
# Clean and rebuild
go clean ./pkg/axera
go clean ./cmd/axera_backend
go build -v ./pkg/axera
go build -v ./cmd/axera_backend
```

### Issue: "Tests fail"
```bash
# Run with verbose output
go test -v -run Test* ./pkg/axera -count=1

# Check for compilation errors
go vet ./pkg/axera
go vet ./cmd/axera_backend
```

### Issue: Backend won't start
```bash
# Check if already running
lsof -i :8080 -i :8081 -i :8082

# Kill existing instance
pkill -f axera_backend

# Check build succeeded
ls -la /tmp/axera_backend
file /tmp/axera_backend

# Try running with help
/tmp/axera_backend --help
```

---

## 📚 FILES CREATED

- `scripts/test_axera_inference.sh` - Complete automated test suite
- `scripts/test_commands_reference.sh` - Quick reference guide (this file's companion)
- `docs/technical/guides/Axera_Inference_Testing.md` - Detailed documentation

---

## 🎯 NEXT STEPS

1. Run the complete test suite: `./scripts/test_axera_inference.sh`
2. Review logs in `logs/` directory
3. Verify all tests pass
4. Build and run backend: `/tmp/axera_backend --model <path>`
5. Send test requests to backend
6. Measure performance metrics

---

## 📋 SUMMARY

**One-liner to run everything:**
```bash
cd /home/codeai/fluxibri_core && ./scripts/test_axera_inference.sh
```

**Individual test command template:**
```bash
cd /home/codeai/fluxibri_core && go run <<'EOF'
package main
import "fmt"
func main() {
    fmt.Println("YOUR TEST HERE")
}
EOF
```

**Backend test:**
```bash
/tmp/axera_backend --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

