//go:build axera_npu

package axera

import (
	"errors"
	"strings"
	"testing"
)

// requireEngineController attempts to create an EngineController and skips tests when
// the Axera NPU is unavailable on the host (common on developer workstations).
func requireEngineController(t *testing.T) *EngineController {
	t.Helper()

	ec, err := NewEngineController()
	if err != nil {
		if isHardwareUnavailable(err) {
			t.Skipf("Axera hardware unavailable: %v", err)
		}
		t.Fatalf("NewEngineController failed: %v", err)
	}

	return ec
}

// isHardwareUnavailable detects error messages that indicate missing Axera drivers
// or kernel modules so tests can skip gracefully instead of failing the suite.
func isHardwareUnavailable(err error) bool {
	var axErr *AxeraError
	if !errors.As(err, &axErr) {
		return false
	}

	msg := strings.ToLower(axErr.Message)
	switch {
	case strings.Contains(msg, "ax_sys_init failed"),
		strings.Contains(msg, "axcl_sys_init"),
		strings.Contains(msg, "npu init failed"),
		strings.Contains(msg, "device not found"),
		strings.Contains(msg, "ax_engine_init failed"),
		strings.Contains(msg, "no such file or directory"):
		return true
	}

	return false
}

// TestEngineControllerInit verifies NPU engine initialization
func TestEngineControllerInit(t *testing.T) {
	ec := requireEngineController(t)
	defer ec.Shutdown()

	// Verify engine is initialized
	if ec.engine == nil {
		t.Error("engine is nil after initialization")
	}

	// Verify status is OK
	status, err := ec.GetStatus()
	if err != nil {
		t.Errorf("GetStatus failed: %v", err)
	}
	if status != 0 {
		t.Errorf("engine status is %d, expected 0", status)
	}
}

// TestNPUMemoryAllocation verifies memory operations on NPU
func TestNPUMemoryAllocation(t *testing.T) {
	ec := requireEngineController(t)
	defer ec.Shutdown()

	// Allocate NPU memory
	size := int64(1024 * 1024) // 1MB
	addr, err := ec.AllocateNPUMemory(size)
	if err != nil {
		t.Fatalf("AllocateNPUMemory failed: %v", err)
	}

	if addr == 0 {
		t.Error("AllocateNPUMemory returned zero address")
	}

	// Verify last error message indicates successful allocation
	errMsg := ec.GetLastError()
	if errMsg == "" || errMsg == "engine is nil" {
		t.Errorf("GetLastError returned empty or invalid: %s", errMsg)
	}

	// Free memory
	err = ec.FreeNPUMemory(addr)
	if err != nil {
		t.Errorf("FreeNPUMemory failed: %v", err)
	}
}

// TestDataTransferToNPU verifies host to NPU memory copy
func TestDataTransferToNPU(t *testing.T) {
	ec := requireEngineController(t)
	defer ec.Shutdown()

	// Allocate NPU memory
	size := int64(256)
	addr, err := ec.AllocateNPUMemory(size)
	if err != nil {
		t.Fatalf("AllocateNPUMemory failed: %v", err)
	}

	// Create test data
	testData := make([]byte, 256)
	for i := range testData {
		testData[i] = byte(i % 256)
	}

	// Copy data to NPU
	err = ec.CopyToNPU(addr, testData)
	if err != nil {
		t.Fatalf("CopyToNPU failed: %v", err)
	}

	// Cleanup
	ec.FreeNPUMemory(addr)
}

// TestDataTransferFromNPU verifies NPU to host memory copy
func TestDataTransferFromNPU(t *testing.T) {
	ec := requireEngineController(t)
	defer ec.Shutdown()

	// Allocate NPU memory
	size := int64(256)
	addr, err := ec.AllocateNPUMemory(size)
	if err != nil {
		t.Fatalf("AllocateNPUMemory failed: %v", err)
	}

	// Create test data and copy to NPU
	testData := make([]byte, 256)
	for i := range testData {
		testData[i] = byte((i * 7) % 256) // Distinctive pattern
	}
	err = ec.CopyToNPU(addr, testData)
	if err != nil {
		t.Fatalf("CopyToNPU failed: %v", err)
	}

	// Copy back from NPU
	readData := make([]byte, 256)
	err = ec.CopyFromNPU(readData, addr)
	if err != nil {
		t.Fatalf("CopyFromNPU failed: %v", err)
	}

	// Verify data matches
	for i := range testData {
		if readData[i] != testData[i] {
			t.Errorf("Data mismatch at index %d: expected %d, got %d", i, testData[i], readData[i])
		}
	}

	// Cleanup
	ec.FreeNPUMemory(addr)
}

// TestErrorHandling verifies error propagation from NPU
func TestErrorHandling(t *testing.T) {
	ec := requireEngineController(t)
	defer ec.Shutdown()

	var err error

	// Test invalid operations
	_, err = ec.AllocateNPUMemory(-1)
	if err == nil {
		t.Error("AllocateNPUMemory with negative size should fail")
	}

	// Verify error is AxeraError type
	var axeraErr *AxeraError
	if !errors.As(err, &axeraErr) {
		t.Errorf("expected AxeraError, got %T", err)
	}
}

// TestShutdown verifies proper resource cleanup
func TestShutdown(t *testing.T) {
	ec := requireEngineController(t)

	// Shutdown should succeed
	err := ec.Shutdown()
	if err != nil {
		t.Errorf("Shutdown failed: %v", err)
	}

	// Engine should be nil after shutdown
	if ec.engine != nil {
		t.Error("engine is not nil after shutdown")
	}
}

// TestGGUFLoaderWithEngineController demonstrates full integration
func TestGGUFLoaderWithEngineController(t *testing.T) {
	// Test model path (check multiple locations)
	modelPaths := []string{
		"/models/mistral-7b-instruct-v0.1.Q4_K_M.gguf",
		"/home/codeai/fluxibri_core/devstack-test-5yaL/model.gguf",
		"./devstack-test-5yaL/model.gguf",
	}

	var loader *GGUFLoader
	for _, path := range modelPaths {
		l := NewGGUFLoader(path)
		if l != nil {
			// Try to load it
			if err := l.Load(); err == nil {
				loader = l
				break
			}
		}
	}

	if loader == nil {
		t.Skip("No GGUF test model found, skipping integration test")
	}

	// Initialize engine
	ec := requireEngineController(t)
	defer ec.Shutdown()

	var err error

	// Validate model
	err = loader.ValidateModel()
	if err != nil {
		t.Fatalf("GGUF ValidateModel failed: %v", err)
	}

	// Get tensor count
	tensorCount := loader.TensorCount()
	if tensorCount == 0 {
		t.Error("GGUF has no tensors")
	}

	// Allocate memory for embedding
	embeddingSize := int64(4096) // Typical embedding size
	addr, err := ec.AllocateNPUMemory(embeddingSize)
	if err != nil {
		t.Fatalf("AllocateNPUMemory failed: %v", err)
	}
	defer ec.FreeNPUMemory(addr)

	// Verify integration succeeded
	status, err := ec.GetStatus()
	if err != nil || status != 0 {
		t.Fatalf("Engine status error: %v (status=%d)", err, status)
	}

	t.Logf("✅ Integration test passed: GGUF loaded (%d tensors), NPU allocated (%d bytes)", tensorCount, embeddingSize)
}
