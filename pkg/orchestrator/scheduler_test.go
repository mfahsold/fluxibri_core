package orchestrator

import (
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
)

func setupRegistry(t *testing.T) *noderegistry.NodeRegistry {
	t.Helper()
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")
	reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55")
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	return reg
}

func TestSelectWorkerPerformance(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, hw, "performance")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectWorkerEco(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectWorkerNoCPU(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectWorkerBalanced(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, hw, "balanced")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectWorkerPerformanceNoGPU(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
	}
	_, err := SelectWorker(reg, hw, "performance")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestSelectWorkerLeastLoaded(t *testing.T) {
	reg := setupRegistry(t)
	reg.IncActive("n1")
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 2, MemoryGB: 4, HasGPU: false},
	}
	node, err := SelectWorker(reg, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2 due to lower load, got %s", node)
	}
}
