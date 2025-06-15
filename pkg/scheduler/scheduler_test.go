package scheduler

import (
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
)

func setupRegistry(t *testing.T) *noderegistry.NodeRegistry {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := noderegistry.New(path)
	reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")
	reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55")
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	return reg
}

func TestSelectNodeMatch(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
		"n2": {Cores: 8, MemoryGB: 16},
	}
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 4, MinMemoryGB: 8})
	if err != nil {
		t.Fatalf("SelectNode error: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectNodeNone(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
	}
	if _, err := SelectNode(reg, hw, JobRequirements{MinCores: 4}); err == nil {
		t.Fatalf("expected error")
	}
}
