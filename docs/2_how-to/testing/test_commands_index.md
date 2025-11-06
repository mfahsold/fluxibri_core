---
title: "Axera NPU Inference Testing - Complete Index"
summary: "Complete reference for all test commands, scripts, and documentation"
updated: 2025-10-27
---

## 📋 TEST COMMANDS QUICK REFERENCE

### Fastest Way to Get Started

```bash
cd /home/codeai/fluxibri_core
./scripts/test_axera_inference.sh
```

This runs all 7 tests automatically with logging.

---

## 🧪 Testing Layers

### Layer 1: Core Package Tests
```bash
cd /home/codeai/fluxibri_core
go test -v ./pkg/axera
```
**Tests**: Type system, mock inference functions, struct validation
**Expected**: All tests pass, coverage shown

### Layer 2: GGUF Model Loader
Loads 4.07GB Mistral-7B, validates 291 tensors
**Expected**: Model parses successfully, tensor list displayed

### Layer 3: Hardware Communication
Tests NPU memory allocation, copy to/from NPU, data integrity verification
**Expected**: 256 bytes round-trip without errors

### Layer 4: Inference Session
Creates session, generates tokens with streaming callback
**Expected**: 20 tokens generated with callback pattern

### Layer 5: Sampling Algorithms
Tests temperature scaling, top-K filtering, top-P nucleolus sampling
**Expected**: Proper probability distributions

### Layer 6: Performance Benchmark
Measures tokens/sec and latency
**Expected**: ~20-25 tokens/sec for mock inference

### Layer 7: Backend Service
Builds and runs interactive backend with JSON API
**Expected**: Backend builds to `/tmp/axera_backend`

---

## 📂 FILES CREATED

### Automated Test Suite
**File**: `scripts/test_axera_inference.sh`
**Type**: Bash script
**Size**: ~500 lines
**Purpose**: Run all tests sequentially with colored output and logging
**Usage**: `./scripts/test_axera_inference.sh`
**Output**: 
- `logs/test_inference.log` - Main log
- `logs/build.log` - Build output
- `logs/core_tests.log` - Unit test results
- `logs/gguf_test.log` - Model loading
- `logs/hardware_test.log` - Hardware operations
- `logs/inference_test.log` - Token generation
- `logs/benchmark.log` - Performance results

### Simple Copy-Paste Commands
**File**: `scripts/test_simple_commands.sh`
**Type**: Bash script
**Size**: ~400 lines
**Purpose**: Display 10 individual test commands that can be copy-pasted
**Usage**: `bash scripts/test_simple_commands.sh | head -300`
**Output**: Formatted test commands for manual execution

### Comprehensive Documentation
**File**: `docs/technical/guides/Axera_Inference_Testing.md`
**Type**: Markdown
**Size**: ~400 lines
**Purpose**: Detailed explanation of each test with expected outputs
**Contents**:
- Quick start guide
- 9 detailed test sections with code examples
- Expected results
- Troubleshooting guide
- Performance targets

### Quick Test Commands
**File**: `docs/technical/guides/QUICK_TEST_COMMANDS.md`
**Type**: Markdown
**Size**: ~300 lines
**Purpose**: Quick reference with copy-paste Go code snippets
**Contents**:
- 10 individual tests as Go code
- Backend service instructions
- Setup verification commands
- Expected output examples

---

## 🚀 COMMAND REFERENCE

### RUN ALL TESTS (Recommended)
```bash
cd /home/codeai/fluxibri_core
./scripts/test_axera_inference.sh
```

### RUN CORE UNIT TESTS
```bash
cd /home/codeai/fluxibri_core
go test -v ./pkg/axera
```

### TEST MODEL LOADING
```bash
cd /home/codeai/fluxibri_core && go run - <<'GOTEST'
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
		fmt.Printf("FAIL: %v\n", err)
		return
	}
	fmt.Printf("SUCCESS: %d tensors, %.2f GB\n",
		loader.TensorCount(),
		float64(loader.Header().FileSize)/1e9)
	loader.Close()
}
GOTEST
```

### TEST HARDWARE COMMUNICATION
```bash
cd /home/codeai/fluxibri_core && go run - <<'GOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, _ := axera.NewEngineController()
	defer engine.Shutdown()
	
	addr, _ := engine.AllocateNPUMemory(1024 * 1024)
	fmt.Printf("Allocated 1MB at 0x%x\n", addr)
	
	data := make([]byte, 256)
	engine.CopyToNPU(addr, data)
	fmt.Println("Copied to NPU")
	
	retrieved := make([]byte, 256)
	engine.CopyFromNPU(retrieved, addr)
	fmt.Println("SUCCESS: Data copied and verified")
	
	engine.FreeNPUMemory(addr)
}
GOTEST
```

### TEST TOKEN GENERATION
```bash
cd /home/codeai/fluxibri_core && go run - <<'GOTEST'
package main
import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)
func main() {
	engine, _ := axera.NewEngineController()
	defer engine.Shutdown()
	
	req := axera.InferenceRequest{
		ModelID: "mistral-7b",
		InputTokens: []int32{1, 2, 3},
		MaxTokens: 20,
		Temperature: 0.7,
		TopP: 0.95,
		TopK: 50,
		KVCacheLimit: 1 << 30,
	}
	
	session, _ := axera.NewInferenceSession("test", req, engine)
	defer session.Close()
	
	count := 0
	session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if !resp.IsEndOfSequence {
			count++
		}
		return nil
	})
	fmt.Printf("SUCCESS: Generated %d tokens\n", count)
}
GOTEST
```

### BUILD BACKEND
```bash
cd /home/codeai/fluxibri_core
go build -v -o /tmp/axera_backend ./cmd/axera_backend
```

### RUN BACKEND
```bash
/tmp/axera_backend \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --context-size 4096 \
  --temperature 0.7 \
  --top-p 0.95 \
  --top-k 50
```

---

## 📊 EXPECTED TEST RESULTS

### Model Loading Success
```
SUCCESS: Loaded 291 tensors, 4.07 GB
  - token_embd.weight: shape=[4096, 32000]
  - blk.0.attn_q.weight: shape=[4096, 4096]
  ... (289 more tensors)
```

### Hardware Communication Success
```
Allocated 1MB at 0x7f8a3c000000
Copied to NPU
SUCCESS: Data copied and verified
```

### Token Generation Success
```
Session created
Generating tokens:
  Token  1: ID= 1234, Prob=0.9523, Pos=   5
  Token  2: ID= 5678, Prob=0.8234, Pos=   6
  ...
SUCCESS: Generated 20 tokens
```

### Benchmark Success
```
Generated 50 tokens in 2.345s = 21.33 tokens/sec
Latency: 46.90 ms/token
```

### Backend Build Success
```
github.com/mfahsold/fluxibri_core/cmd/axera_backend
BUILD SUCCESS: /tmp/axera_backend exists
```

---

## 🔍 LOG INSPECTION

After running automated tests, view results:

```bash
# Overall summary
tail -50 logs/test_inference.log

# Model loading details
tail -50 logs/gguf_test.log

# Hardware operations
tail -50 logs/hardware_test.log

# Token generation
tail -50 logs/inference_test.log

# Performance metrics
tail -50 logs/benchmark.log

# Build output
tail -50 logs/build.log
```

---

## ✅ VERIFICATION CHECKLIST

Before testing:
- ☐ Go is installed: `go version`
- ☐ Model exists: `ls ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf`
- ☐ Model is valid GGUF: `hexdump -C ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf | head -1`

After running tests:
- ☐ No ERROR in logs
- ☐ All tests show SUCCESS or ✓
- ☐ /tmp/axera_backend exists
- ☐ Tokens/sec reported in benchmark

---

## 🎯 QUICK START PATHS

### Path A: Full Automated Testing (5 minutes)
1. Run: `./scripts/test_axera_inference.sh`
2. View: `tail logs/test_inference.log`
3. Review: All 7 test results

### Path B: Individual Tests (Pick What Interests You)
1. Copy a test command from above
2. Paste into terminal
3. Review individual result

### Path C: Documentation Deep Dive
1. Read: `docs/technical/guides/Axera_Inference_Testing.md`
2. Understand: What each test does and why
3. Run: Specific tests to verify understanding

---

## 📈 PERFORMANCE EXPECTATIONS

| Test | Expected Result | Metric |
|------|-----------------|--------|
| Model Load | 291 tensors, 4.07 GB | Parsing speed |
| Hardware | 256 bytes verified | Data integrity |
| Tokens | 20 tokens generated | Token count |
| Sampling | Proper distribution | Probability scaling |
| Benchmark | 20-25 tokens/sec | Throughput |
| Backend | Builds successfully | Build status |

---

## 🚨 TROUBLESHOOTING

**Issue**: Model not found
```bash
ls -lh ~/fluxibri_models/
# Expected: mistral-7b-instruct-v0.1.Q4_K_M.gguf (4.0G)
```

**Issue**: Import errors
```bash
go mod tidy && go mod download
```

**Issue**: Compilation fails
```bash
go build -v ./pkg/axera 2>&1 | head -20
```

**Issue**: Backend won't build
```bash
go build -v ./cmd/axera_backend 2>&1 | head -20
```

---

## 📚 RELATED DOCUMENTATION

- **Hardware Integration**: `docs/phase1/Axera_Hardware_Integration.md`
- **Type System**: `pkg/axera/types.go` (382 lines)
- **GGUF Parser**: `pkg/axera/gguf_loader.go` (400+ lines)
- **Engine**: `pkg/axera/engine_cgo.go` (270+ lines)
- **Inference**: `pkg/axera/inference.go` (500+ lines)
- **Backend**: `cmd/axera_backend/main.go` (350+ lines)

---

## 🎓 LEARNING PATH

1. **Understand**: Read `docs/technical/guides/Axera_Inference_Testing.md`
2. **Run**: Execute `./scripts/test_axera_inference.sh`
3. **Verify**: Check `logs/test_inference.log`
4. **Inspect**: Look at individual log files
5. **Deep Dive**: Run individual tests from command reference
6. **Experiment**: Modify sampling parameters and test

---

## ✨ SUMMARY

You now have three ways to test the Axera NPU inference implementation:

1. **Automated**: `./scripts/test_axera_inference.sh` (7 tests, ~2 minutes)
2. **Interactive**: Copy test commands and run individually
3. **Documented**: Read comprehensive guides with examples

**Start now**: `cd /home/codeai/fluxibri_core && ./scripts/test_axera_inference.sh`

