// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"path/filepath"
	"testing"
	"time"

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
	t.Cleanup(func() { _ = reg.Close() })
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

func TestSelectNodeGPU(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 4, MemoryGB: 8, HasGPU: true},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: false},
	}
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 2, RequiresGPU: true})
	if err != nil {
		t.Fatalf("SelectNode error: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectNodeGPUMissing(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 4, MemoryGB: 8, HasGPU: false},
	}
	if _, err := SelectNode(reg, hw, JobRequirements{RequiresGPU: true}); err == nil {
		t.Fatalf("expected error when GPU missing")
	}
}

func TestSelectNodeNoHardware(t *testing.T) {
	reg := setupRegistry(t)
	if _, err := SelectNode(reg, nil, JobRequirements{MinCores: 1}); err == nil {
		t.Fatalf("expected error with no hardware info")
	}
}

func TestSelectNodeMissingHardwareSkips(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
	}
	node, err := SelectNode(reg, hw, JobRequirements{})
	if err != nil {
		t.Fatalf("SelectNode error: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectNodePrefersCpuNodeForCpuJobs(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 16, MemoryGB: 32, HasGPU: false},
		"n2": {Cores: 20, MemoryGB: 64, HasGPU: true},
	}
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 8, MinMemoryGB: 16})
	if err != nil {
		t.Fatalf("SelectNode error: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected CPU node n1 for CPU workload, got %s", node)
	}
}

func TestSelectNodeRewardsFreshHeartbeats(t *testing.T) {
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 8, MemoryGB: 16},
		"n2": {Cores: 8, MemoryGB: 16},
	}
	time.Sleep(150 * time.Millisecond)
	reg.UpdateHeartbeat("n2")
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 4, MinMemoryGB: 8})
	if err != nil {
		t.Fatalf("SelectNode error: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected fresher node n2, got %s", node)
	}
}
