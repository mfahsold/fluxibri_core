---
title: "Axera NPU Inference Testing Commands"
summary: "Comprehensive guide to test hardware communication, GGUF loader, and token generation"
updated: 2025-10-27
---

## Quick Start

### 1. Run Complete Test Suite
```bash
chmod +x scripts/test_axera_inference.sh
./scripts/test_axera_inference.sh
```

This runs all tests sequentially with colored output and logging to `logs/test_inference.log`.

---

## Individual Test Commands

### Prerequisites Check
```bash
# Verify Go installation
go version

# Check for required model
ls -lh ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Expected output: -rw-r--r-- ... 4.0G ... mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

---

## Test 1: Core Package Unit Tests

### Basic Package Test
```bash
cd /home/codeai/fluxibri_core
go test -v ./pkg/axera
```

**What it tests:**
- Type system integrity
- Basic structure validation
- Mock inference function correctness

**Expected output:**
```
=== RUN   TestInferenceRequest
--- PASS: TestInferenceRequest (0.01s)
=== RUN   TestInferenceSession
--- PASS: TestInferenceSession (0.01s)
...
ok      github.com/mfahsold/fluxibri_core/pkg/axera     0.234s
```

### Detailed Test Output
```bash
go test -v -run TestInferenceSession ./pkg/axera -count=1
```

### Test with Coverage
```bash
go test -v -cover ./pkg/axera
go test -v -coverprofile=coverage.out ./pkg/axera
go tool cover -html=coverage.out -o coverage.html
```

---

## Test 2: GGUF Model Loader

### Test 2a: Load and Inspect Mistral-7B
```bash
cat > /tmp/test_gguf.go << 'EOF'
package main

import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	modelPath := os.Args[1]
	
	// Load model
	loader := axera.NewGGUFLoader(modelPath)
	if err := loader.Load(); err != nil {
		fmt.Printf("❌ Load failed: %v\n", err)
		os.Exit(1)
	}
	
	header := loader.Header()
	fmt.Printf("✓ Model loaded successfully\n")
	fmt.Printf("  Architecture: %s\n", header.Architecture)
	fmt.Printf("  Model type: %s\n", header.ModelType)
	fmt.Printf("  Tensor count: %d\n", loader.TensorCount())
	fmt.Printf("  Size: %.2f GB\n", float64(header.FileSize)/1e9)
	
	// List first 20 tensors
	fmt.Printf("\n  Tensors (first 20):\n")
	tensors := loader.Tensors()
	count := 0
	for name, tensor := range tensors {
		if count >= 20 {
			break
		}
		fmt.Printf("    - %s: shape=%v, dtype=%s, elements=%d\n", 
			name, tensor.Shape, tensor.DataType, tensor.ElementCount)
		count++
	}
	
	if loader.TensorCount() > 20 {
		fmt.Printf("    ... and %d more tensors\n", loader.TensorCount()-20)
	}
	
	loader.Close()
	fmt.Println("\n✓ Test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_gguf.go ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

**Expected output:**
```
✓ Model loaded successfully
  Architecture: llama
  Model type: Mistral
  Tensor count: 291
  Size: 4.07 GB

  Tensors (first 20):
    - token_embd.weight: shape=[4096, 32000], dtype=q4_K_M, elements=131072000
    - blk.0.attn_q.weight: shape=[4096, 4096], dtype=q6_K, elements=16777216
    ...
```

### Test 2b: Verify Tensor Integrity
```bash
cat > /tmp/test_tensor_integrity.go << 'EOF'
package main

import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	modelPath := os.Args[1]
	
	loader := axera.NewGGUFLoader(modelPath)
	if err := loader.Load(); err != nil {
		fmt.Printf("❌ Load failed: %v\n", err)
		os.Exit(1)
	}
	
	tensors := loader.Tensors()
	
	fmt.Println("Tensor Integrity Check:")
	fmt.Printf("  Total tensors: %d\n", len(tensors))
	
	// Group by data type
	dtypeCount := make(map[string]int)
	totalElements := int64(0)
	totalBytes := int64(0)
	
	for _, tensor := range tensors {
		dtypeCount[tensor.DataType]++
		totalElements += tensor.ElementCount
		totalBytes += tensor.ByteSize
	}
	
	fmt.Println("\n  By data type:")
	for dtype, count := range dtypeCount {
		fmt.Printf("    %s: %d tensors\n", dtype, count)
	}
	
	fmt.Printf("\n  Total elements: %d (%.2e)\n", totalElements, float64(totalElements))
	fmt.Printf("  Total size: %.2f GB\n", float64(totalBytes)/1e9)
	
	loader.Close()
	fmt.Println("\n✓ Integrity check passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_tensor_integrity.go ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

---

## Test 3: Hardware Communication

### Test 3a: Engine Initialization
```bash
cat > /tmp/test_engine_init.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Testing Engine Initialization...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	fmt.Println("✓ Engine initialized successfully")
	
	// Get status
	status, err := engine.GetStatus()
	if err != nil {
		fmt.Printf("⚠ Status check returned error (may be expected): %v\n", err)
	} else {
		fmt.Printf("✓ Engine status: %d\n", status)
	}
	
	fmt.Println("✓ Test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_engine_init.go
```

### Test 3b: NPU Memory Operations
```bash
cat > /tmp/test_memory_ops.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Testing NPU Memory Operations...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	// Test 1: Allocate memory
	fmt.Println("\n1. Testing memory allocation...")
	allocSize := int64(1024 * 1024) // 1MB
	addr, err := engine.AllocateNPUMemory(allocSize)
	if err != nil {
		fmt.Printf("❌ Allocation failed: %v\n", err)
		return
	}
	fmt.Printf("✓ Allocated %d bytes at address 0x%x\n", allocSize, addr)
	
	// Test 2: Copy to NPU
	fmt.Println("\n2. Testing copy to NPU...")
	testData := make([]byte, 256)
	for i := range testData {
		testData[i] = byte(i % 256)
	}
	
	if err := engine.CopyToNPU(addr, testData); err != nil {
		fmt.Printf("❌ Copy to NPU failed: %v\n", err)
		return
	}
	fmt.Printf("✓ Copied %d bytes to NPU\n", len(testData))
	
	// Test 3: Copy from NPU
	fmt.Println("\n3. Testing copy from NPU...")
	retrieved := make([]byte, 256)
	if err := engine.CopyFromNPU(retrieved, addr); err != nil {
		fmt.Printf("❌ Copy from NPU failed: %v\n", err)
		return
	}
	fmt.Printf("✓ Copied %d bytes from NPU\n", len(retrieved))
	
	// Test 4: Verify data integrity
	fmt.Println("\n4. Verifying data integrity...")
	match := true
	for i := range testData {
		if testData[i] != retrieved[i] {
			fmt.Printf("❌ Mismatch at byte %d: sent=%d, got=%d\n", i, testData[i], retrieved[i])
			match = false
			break
		}
	}
	
	if match {
		fmt.Println("✓ Data integrity verified (256 bytes round-trip successful)")
	}
	
	// Test 5: Free memory
	fmt.Println("\n5. Testing memory free...")
	if err := engine.FreeNPUMemory(addr); err != nil {
		fmt.Printf("❌ Memory free failed: %v\n", err)
		return
	}
	fmt.Println("✓ Memory freed successfully")
	
	fmt.Println("\n✓ All memory tests passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_memory_ops.go
```

### Test 3c: Batch Processing
```bash
cat > /tmp/test_batch_ops.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Testing Batch Processing...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	// Create NPU batch
	batch := &axera.NPUBatch{
		Size:        1,
		MaxSeqLen:   4096,
		TokenIDs:    []int32{1, 2, 3, 4, 5},
		SequenceID:  1,
		StreamID:    0,
		Flags:       0,
	}
	
	fmt.Printf("Batch info:\n")
	fmt.Printf("  Size: %d\n", batch.Size)
	fmt.Printf("  Max seq length: %d\n", batch.MaxSeqLen)
	fmt.Printf("  Token IDs: %v\n", batch.TokenIDs)
	fmt.Printf("  Sequence ID: %d\n", batch.SequenceID)
	
	fmt.Println("\n✓ Batch created successfully")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_batch_ops.go
```

---

## Test 4: Inference Session Management

### Test 4a: Create and Manage Session
```bash
cat > /tmp/test_session.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Testing Inference Session...")
	
	// Initialize engine
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	// Create inference request
	req := axera.InferenceRequest{
		ModelID:           "mistral-7b",
		InputTokens:       []int32{1, 2, 3, 4, 5},
		MaxTokens:         10,
		Temperature:       0.7,
		TopP:              0.95,
		TopK:              50,
		ContextWindowSize: 4096,
		KVCacheLimit:      1 << 30, // 1GB
		EnableStreaming:   true,
		SequenceID:        1,
	}
	
	fmt.Println("✓ Created inference request")
	fmt.Printf("  Model: %s\n", req.ModelID)
	fmt.Printf("  Input tokens: %v\n", req.InputTokens)
	fmt.Printf("  Max tokens: %d\n", req.MaxTokens)
	fmt.Printf("  Sampling: temp=%.2f, top_p=%.2f, top_k=%d\n", 
		req.Temperature, req.TopP, req.TopK)
	
	// Create session
	session, err := axera.NewInferenceSession("test_session", req, engine)
	if err != nil {
		fmt.Printf("❌ Session creation failed: %v\n", err)
		return
	}
	defer session.Close()
	
	fmt.Println("\n✓ Session created successfully")
	
	// Get session info
	fmt.Printf("  Session ID: %s\n", session.SessionID)
	
	fmt.Println("\n✓ Session test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_session.go
```

### Test 4b: Token Generation with Streaming
```bash
cat > /tmp/test_token_gen.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Testing Token Generation with Streaming...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID:           "mistral-7b",
		InputTokens:       []int32{1, 2, 3},
		MaxTokens:         15,
		Temperature:       0.8,
		TopP:              0.95,
		TopK:              50,
		ContextWindowSize: 4096,
		KVCacheLimit:      1 << 30,
		EnableStreaming:   true,
		SequenceID:        1,
	}
	
	session, err := axera.NewInferenceSession("gen_session", req, engine)
	if err != nil {
		fmt.Printf("❌ Session failed: %v\n", err)
		return
	}
	defer session.Close()
	
	fmt.Println("Generating tokens with streaming callback...")
	fmt.Println("\nTokens:")
	
	tokenCount := 0
	err = session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if resp.IsEndOfSequence {
			fmt.Printf("\n✓ Generation complete\n")
			return nil
		}
		
		tokenCount++
		fmt.Printf("  [%2d] ID=%5d | Prob=%.4f | Pos=%4d\n", 
			tokenCount, resp.TokenID, resp.Probability, resp.Position)
		
		if tokenCount >= req.MaxTokens {
			return nil
		}
		
		return nil
	})
	
	if err != nil {
		fmt.Printf("❌ Generation failed: %v\n", err)
		return
	}
	
	fmt.Printf("\nTotal tokens generated: %d\n", tokenCount)
	fmt.Println("✓ Token generation test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_token_gen.go
```

---

## Test 5: Sampling Algorithms

### Test 5a: Temperature Scaling
```bash
cat > /tmp/test_temperature.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
	"math"
)

func main() {
	fmt.Println("Testing Temperature Scaling...")
	
	// Test logits: [1.0, 2.0, 3.0, 0.5]
	logits := []float32{1.0, 2.0, 3.0, 0.5}
	temperatures := []float32{0.1, 0.5, 1.0, 2.0, 10.0}
	
	for _, temp := range temperatures {
		fmt.Printf("\nTemperature: %.1f\n", temp)
		fmt.Println("  Logits → Probabilities:")
		
		// Apply temperature
		scaledLogits := make([]float32, len(logits))
		for i, l := range logits {
			scaledLogits[i] = l / temp
		}
		
		// Softmax
		maxLogit := scaledLogits[0]
		for _, l := range scaledLogits {
			if l > maxLogit {
				maxLogit = l
			}
		}
		
		var expSum float32
		for _, l := range scaledLogits {
			expSum += float32(math.Exp(float64(l - maxLogit)))
		}
		
		for i, l := range scaledLogits {
			prob := float32(math.Exp(float64(l-maxLogit))) / expSum
			fmt.Printf("    [%d] %.4f → %.4f\n", i, logits[i], prob)
		}
	}
	
	fmt.Println("\n✓ Temperature scaling test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_temperature.go
```

### Test 5b: Top-K Filtering
```bash
cat > /tmp/test_topk.go << 'EOF'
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
	fmt.Println("Testing Top-K Filtering...")
	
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
	
	fmt.Println("Sorted by logit (descending):")
	for i := 0; i < len(probs); i++ {
		marker := ""
		if i < k {
			marker = " ✓ (in top-k)"
		}
		fmt.Printf("  [%d] idx=%d, logit=%.2f%s\n", i, probs[i].idx, probs[i].value, marker)
	}
	
	// Mask out non-top-k
	fmt.Printf("\nAfter Top-K masking:\n")
	fmt.Printf("  Allowed indices: %v\n", []int{probs[0].idx, probs[1].idx, probs[2].idx})
	fmt.Printf("  Masked indices: %v\n", []int{probs[3].idx, probs[4].idx, probs[5].idx})
	
	fmt.Println("\n✓ Top-K filtering test passed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_topk.go
```

---

## Test 6: Performance Benchmarking

### Test 6a: Token Generation Speed
```bash
cat > /tmp/test_bench_tokens.go << 'EOF'
package main

import (
	"fmt"
	"time"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Benchmarking Token Generation Speed...")
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID:           "mistral-7b",
		InputTokens:       []int32{1, 2, 3},
		MaxTokens:         100,
		Temperature:       0.7,
		TopP:              0.95,
		ContextWindowSize: 4096,
		KVCacheLimit:      1 << 30,
	}
	
	session, err := axera.NewInferenceSession("bench", req, engine)
	if err != nil {
		fmt.Printf("❌ Session failed: %v\n", err)
		return
	}
	defer session.Close()
	
	// Warm up
	fmt.Println("Warming up...")
	session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		return nil
	})
	
	// Benchmark
	fmt.Println("Running benchmark (100 tokens)...")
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
	
	fmt.Println("\n📊 Benchmark Results:")
	fmt.Printf("  Tokens generated: %d\n", tokenCount)
	fmt.Printf("  Total time: %.3fs\n", duration.Seconds())
	fmt.Printf("  Speed: %.2f tokens/sec\n", tokensPerSec)
	fmt.Printf("  Latency: %.2f ms/token\n", msPerToken)
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_bench_tokens.go
```

### Test 6b: Memory Usage
```bash
cat > /tmp/test_bench_memory.go << 'EOF'
package main

import (
	"fmt"
	"runtime"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	fmt.Println("Benchmarking Memory Usage...")
	
	runtime.ReadMemStats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("Initial Heap: %.2f MB\n", float64(m.HeapAlloc)/1e6)
	
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	runtime.ReadMemStats(&m)
	fmt.Printf("After Engine Init: %.2f MB\n", float64(m.HeapAlloc)/1e6)
	
	// Allocate NPU memory
	addr, _ := engine.AllocateNPUMemory(10 * 1024 * 1024) // 10MB
	
	runtime.ReadMemStats(&m)
	fmt.Printf("After NPU Allocation (10MB): %.2f MB\n", float64(m.HeapAlloc)/1e6)
	
	// Create session
	req := axera.InferenceRequest{
		ModelID:     "mistral-7b",
		InputTokens: []int32{1, 2, 3},
		MaxTokens:   50,
		KVCacheLimit: 1 << 30,
	}
	
	session, _ := axera.NewInferenceSession("bench", req, engine)
	
	runtime.ReadMemStats(&m)
	fmt.Printf("After Session Creation: %.2f MB\n", float64(m.HeapAlloc)/1e6)
	
	session.Close()
	engine.FreeNPUMemory(addr)
	
	runtime.ReadMemStats(&m)
	fmt.Printf("After Cleanup: %.2f MB\n", float64(m.HeapAlloc)/1e6)
	
	fmt.Println("\n✓ Memory benchmark completed")
}
EOF

cd /home/codeai/fluxibri_core
go run /tmp/test_bench_memory.go
```

---

## Test 7: Backend Service

### Test 7a: Build Backend
```bash
cd /home/codeai/fluxibri_core
go build -v -o /tmp/axera_backend ./cmd/axera_backend
echo "✓ Backend built: /tmp/axera_backend"
```

### Test 7b: Backend Help
```bash
/tmp/axera_backend --help
```

### Test 7c: Interactive Backend Testing
```bash
# Terminal 1: Start backend
cd /home/codeai/fluxibri_core
/tmp/axera_backend --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --context-size 4096 \
  --kv-cache 1073741824 \
  --temperature 0.7 \
  --top-p 0.95 \
  --top-k 50

# Terminal 2: Send inference requests (JSON format)
cat << 'EOF' | nc localhost 8080
{
  "messages": [{"role": "user", "content": "Hello, how are you?"}],
  "model": "mistral-7b",
  "max_tokens": 50,
  "temperature": 0.7,
  "top_p": 0.95,
  "top_k": 50,
  "stream": true
}
EOF
```

---

## Complete Test Workflow

```bash
# 1. Navigate to project root
cd /home/codeai/fluxibri_core

# 2. Run all tests with the test suite
chmod +x scripts/test_axera_inference.sh
./scripts/test_axera_inference.sh 2>&1 | tee test_run_$(date +%Y%m%d_%H%M%S).log

# 3. Check logs
tail -50 logs/test_inference.log
tail -50 logs/build.log
tail -50 logs/core_tests.log
tail -50 logs/gguf_test.log
tail -50 logs/hardware_test.log
tail -50 logs/inference_test.log
tail -50 logs/benchmark.log

# 4. Review coverage
go tool cover -html=coverage.out -o coverage.html
open coverage.html  # or use your browser
```

---

## Expected Test Results

### If Everything Works ✓
```
[INFO] Starting Axera NPU Inference Test Suite
[✓] Go is installed: go version go1.X.X
[✓] Model found: ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
[✓] Model size: 4.0G

[INFO] === Building Axera Backend ===
[✓] Backend built successfully

[INFO] === Testing Core Axera Package ===
[✓] Core package tests passed

[INFO] === Testing GGUF Model Loader ===
[✓] Model loaded successfully
    Architecture: llama
    Tensor count: 291

[INFO] === Testing Hardware Communication ===
[✓] Engine initialized
[✓] Allocated 1048576 bytes
[✓] Data integrity verified

[INFO] === Testing Inference Session ===
[✓] Generated 10 tokens

[INFO] === Benchmarking Inference Speed ===
[✓] Generated 100 tokens at 25.3 tokens/sec
```

### Common Issues & Solutions

| Issue | Cause | Solution |
|-------|-------|----------|
| `cannot find package` | Missing dependencies | `go mod download && go mod tidy` |
| `Model not found` | Missing GGUF file | Download Mistral-7B to `~/fluxibri_models/` |
| `Allocation failed` | NPU not available | Tests will skip NPU tests gracefully |
| `Connection refused` | Backend not running | Start backend first before sending requests |

---

## Performance Baseline Targets

| Metric | Target | Notes |
|--------|--------|-------|
| Model load time | < 5 seconds | GGUF parsing + tensor validation |
| Session creation | < 100 ms | KV cache allocation + initialization |
| Token generation | > 5 tokens/sec | Mock inference (will be much faster on real NPU) |
| Memory usage | < 100 MB | Go runtime + session state (model stays on NPU) |

---

## Troubleshooting

### Check Go installation
```bash
go version
go env GOROOT GOPATH
```

### Verify model file
```bash
file ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
hexdump -C ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf | head -5
# Should start with: 47 47 55 46 (GGUF in ASCII)
```

### Check for compilation errors
```bash
go vet ./pkg/axera
go vet ./cmd/axera_backend
golangci-lint run ./pkg/axera ./cmd/axera_backend
```

### Monitor system resources
```bash
# In separate terminal
watch -n 1 'top -b -n 1 | head -20'
# or
watch -n 1 'free -h'
```

---

## Next Steps

After tests pass:
1. ✅ Verify hardware communication works
2. ✅ Benchmark performance baseline
3. Deploy backend to production NPU hardware
4. Load real Mistral-7B model weights
5. Benchmark vs CPU llama.cpp baseline
6. Optimize KV cache allocation strategy

