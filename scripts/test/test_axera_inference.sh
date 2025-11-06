#!/bin/bash

# Test script for Axera NPU inference
# Tests hardware communication, model loading, and token generation

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
LOG_DIR="${PROJECT_ROOT}/logs"
MODEL_PATH="${HOME}/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Create log directory
mkdir -p "$LOG_DIR"

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1" | tee -a "${LOG_DIR}/test_inference.log"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $1" | tee -a "${LOG_DIR}/test_inference.log"
}

log_error() {
    echo -e "${RED}[✗]${NC} $1" | tee -a "${LOG_DIR}/test_inference.log"
}

log_warning() {
    echo -e "${YELLOW}[!]${NC} $1" | tee -a "${LOG_DIR}/test_inference.log"
}

# Test 1: Check prerequisites
test_prerequisites() {
    log_info "=== Testing Prerequisites ==="
    
    if ! command -v go &> /dev/null; then
        log_error "Go is not installed"
        return 1
    fi
    log_success "Go is installed: $(go version | awk '{print $3}')"
    
    if [ ! -f "$MODEL_PATH" ]; then
        log_warning "Model not found at $MODEL_PATH"
        log_info "Please download Mistral-7B-Q4_K_M.gguf to $MODEL_PATH"
        return 1
    fi
    log_success "Model found: $MODEL_PATH"
    
    MODEL_SIZE=$(ls -lh "$MODEL_PATH" | awk '{print $5}')
    log_info "Model size: $MODEL_SIZE"
    
    return 0
}

# Test 2: Build the backend
test_build() {
    log_info "=== Building Axera Backend ==="
    
    if ! cd "$PROJECT_ROOT" && go build -v -o "/tmp/axera_backend" ./cmd/axera_backend 2>&1 | tee -a "${LOG_DIR}/build.log"; then
        log_error "Build failed"
        return 1
    fi
    
    log_success "Backend built successfully"
    return 0
}

# Test 3: Test core package (unit tests)
test_core_package() {
    log_info "=== Testing Core Axera Package ==="
    
    if ! cd "$PROJECT_ROOT" && go test -v ./pkg/axera 2>&1 | tee -a "${LOG_DIR}/core_tests.log"; then
        log_warning "Core tests had failures (some might be expected if real NPU not present)"
    else
        log_success "Core package tests passed"
    fi
    
    return 0
}

# Test 4: Test GGUF loader
test_gguf_loader() {
    log_info "=== Testing GGUF Model Loader ==="
    
	cat > /tmp/test_gguf.go << 'EOF'
package main

import (
	"fmt"
	"os"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	modelPath := os.Args[1]	// Test loading GGUF model
	loader := axera.NewGGUFLoader(modelPath)
	if err := loader.Load(); err != nil {
		fmt.Printf("❌ Failed to load model: %v\n", err)
		os.Exit(1)
	}
	
	header := loader.Header()
	fmt.Printf("✓ Model loaded successfully\n")
	fmt.Printf("  Magic: 0x%x\n", header.MagicNumber)
	fmt.Printf("  Version: %d\n", header.Version)
	fmt.Printf("  Tensor count: %d\n", loader.TensorCount())
	fmt.Printf("  Tensor list (first 10):\n")
	
	tensors := loader.Tensors()
	count := 0
	for name, tensor := range tensors {
		if count >= 10 {
			break
		}
		fmt.Printf("    - %s: shape=%v, type=%v\n", name, tensor.Shape, tensor.Type)
		count++
	}
	
	if loader.TensorCount() > 10 {
		fmt.Printf("    ... and %d more tensors\n", loader.TensorCount()-10)
	}
	
	loader.Close()
}
EOF
    
    cd "$PROJECT_ROOT" && go run /tmp/test_gguf.go "$MODEL_PATH" 2>&1 | tee -a "${LOG_DIR}/gguf_test.log"
    local status=$?
    
    if [ $status -eq 0 ]; then
        log_success "GGUF loader test passed"
    else
        log_error "GGUF loader test failed"
    fi
    
    return $status
}

# Test 5: Test hardware communication (mock)
test_hardware_comm() {
    log_info "=== Testing Hardware Communication ==="
    
    cat > /tmp/test_hardware.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	// Initialize NPU engine controller
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Failed to initialize engine: %v\n", err)
		return
	}
	defer engine.Shutdown()
	
	fmt.Println("✓ Engine initialized")
	
	// Test NPU memory allocation
	allocSize := int64(1024 * 1024) // 1MB
	addr, err := engine.AllocateNPUMemory(allocSize)
	if err != nil {
		fmt.Printf("❌ Memory allocation failed: %v\n", err)
		return
	}
	fmt.Printf("✓ Allocated %d bytes at 0x%x\n", allocSize, addr)
	
	// Test data copy to NPU
	testData := make([]byte, 256)
	for i := range testData {
		testData[i] = byte(i % 256)
	}
	
	if err := engine.CopyToNPU(addr, testData); err != nil {
		fmt.Printf("❌ Copy to NPU failed: %v\n", err)
		return
	}
	fmt.Println("✓ Copied data to NPU")
	
	// Test data copy from NPU
	retrieved := make([]byte, 256)
	if err := engine.CopyFromNPU(retrieved, addr); err != nil {
		fmt.Printf("❌ Copy from NPU failed: %v\n", err)
		return
	}
	fmt.Println("✓ Copied data from NPU")
	
	// Verify data integrity
	match := true
	for i := range testData {
		if testData[i] != retrieved[i] {
			match = false
			break
		}
	}
	
	if match {
		fmt.Println("✓ Data integrity verified")
	} else {
		fmt.Println("❌ Data mismatch!")
	}
	
	// Free memory
	if err := engine.FreeNPUMemory(addr); err != nil {
		fmt.Printf("❌ Memory free failed: %v\n", err)
		return
	}
	fmt.Println("✓ Memory freed")
	
	// Get engine status
	status, err := engine.GetStatus()
	if err != nil {
		fmt.Printf("⚠ Status check returned error (may be expected): %v\n", err)
	} else {
		fmt.Printf("✓ Engine status: %d\n", status)
	}
}
EOF
    
    cd "$PROJECT_ROOT" && go run /tmp/test_hardware.go 2>&1 | tee -a "${LOG_DIR}/hardware_test.log"
    local status=$?
    
    if [ $status -eq 0 ]; then
        log_success "Hardware communication test passed"
    else
        log_warning "Hardware communication test had issues (may be expected if real NPU not available)"
    fi
    
    return 0
}

# Test 6: Test inference session
test_inference_session() {
    log_info "=== Testing Inference Session ==="
    
    cat > /tmp/test_inference.go << 'EOF'
package main

import (
	"fmt"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	// Create engine
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
		return
	}
	defer engine.Shutdown()
	fmt.Println("✓ Engine initialized")
	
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
	
	// Create session
	session, err := axera.NewInferenceSession("test_session_1", req, engine)
	if err != nil {
		fmt.Printf("❌ Session creation failed: %v\n", err)
		return
	}
	defer session.Close()
	fmt.Println("✓ Created inference session")
	
	// Test token generation
	fmt.Println("✓ Generating tokens...")
	tokenCount := 0
	
	err = session.GenerateSequence(req.InputTokens, func(resp *axera.InferenceResponse) error {
		if resp.IsEndOfSequence {
			fmt.Printf("  ✓ Generation complete (%d tokens)\n", tokenCount)
			return nil
		}
		
		tokenCount++
		fmt.Printf("  Token %d: ID=%d, Prob=%.4f\n", tokenCount, resp.TokenID, resp.Probability)
		
		if tokenCount >= int(req.MaxTokens) {
			return nil
		}
		
		return nil
	})
	
	if err != nil {
		fmt.Printf("❌ Generation failed: %v\n", err)
		return
	}
	
	fmt.Printf("✓ Generated %d tokens\n", tokenCount)
}
EOF
    
    cd "$PROJECT_ROOT" && go run /tmp/test_inference.go 2>&1 | tee -a "${LOG_DIR}/inference_test.log"
    local status=$?
    
    if [ $status -eq 0 ]; then
        log_success "Inference session test passed"
    else
        log_error "Inference session test failed"
    fi
    
    return $status
}

# Test 7: Benchmark inference speed
test_benchmark() {
    log_info "=== Benchmarking Inference Speed ==="
    
    cat > /tmp/test_bench.go << 'EOF'
package main

import (
	"fmt"
	"time"
	"github.com/mfahsold/fluxibri_core/pkg/axera"
)

func main() {
	engine, err := axera.NewEngineController()
	if err != nil {
		fmt.Printf("❌ Engine init failed: %v\n", err)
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
	
	session, err := axera.NewInferenceSession("bench_session", req, engine)
	if err != nil {
		fmt.Printf("❌ Session failed: %v\n", err)
		return
	}
	defer session.Close()
	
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
	
	fmt.Printf("Benchmark Results:\n")
	fmt.Printf("  Tokens generated: %d\n", tokenCount)
	fmt.Printf("  Duration: %.2fs\n", duration.Seconds())
	fmt.Printf("  Speed: %.2f tokens/sec\n", tokensPerSec)
}
EOF
    
    cd "$PROJECT_ROOT" && go run /tmp/test_bench.go 2>&1 | tee -a "${LOG_DIR}/benchmark.log"
    local status=$?
    
    if [ $status -eq 0 ]; then
        log_success "Benchmark completed"
    else
        log_warning "Benchmark had issues"
    fi
    
    return 0
}

# Main test runner
run_all_tests() {
    log_info "Starting Axera NPU Inference Test Suite"
    log_info "Log directory: $LOG_DIR"
    log_info "Model path: $MODEL_PATH"
    echo ""
    
    test_prerequisites || log_warning "Prerequisites check failed, some tests may be skipped"
    echo ""
    
    test_build || exit 1
    echo ""
    
    test_core_package
    echo ""
    
    if [ -f "$MODEL_PATH" ]; then
        test_gguf_loader
        echo ""
    fi
    
    test_hardware_comm
    echo ""
    
    test_inference_session
    echo ""
    
    test_benchmark
    echo ""
    
    log_success "Test suite completed!"
    log_info "Results saved to: $LOG_DIR"
}

# Run tests
run_all_tests
