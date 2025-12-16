
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func setupRegistry(t *testing.T) *noderegistry.NodeRegistry {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := noderegistry.New(path)
	reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{})
	reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{})
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	t.Cleanup(func() { _ = reg.Close() })
	return reg
}

func TestSelectNodeMatch(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
		"n2": {Cores: 8, MemoryGB: 16},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Select Node")
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 4, MinMemoryGB: 8})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "n2", node, "selected node")
	logger.Success("Node selection works correctly")
	logger.SectionEnd("Select Node")
}

func TestSelectNodeNone(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Attempt Node Selection")
	_, err := SelectNode(reg, hw, JobRequirements{MinCores: 4})
	testutil.AssertError(t, err, "expected error when no suitable node available")
	logger.Success("Error handling works correctly for insufficient resources")
	logger.SectionEnd("Attempt Node Selection")
}

func TestSelectNodeGPU(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 4, MemoryGB: 8, HasGPU: true},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: false},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Select GPU Node")
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 2, RequiresGPU: true})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "n1", node, "selected GPU node")
	logger.Success("GPU node selection works correctly")
	logger.SectionEnd("Select GPU Node")
}

func TestSelectNodeGPUMissing(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 4, MemoryGB: 8, HasGPU: false},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Attempt GPU Node Selection")
	_, err := SelectNode(reg, hw, JobRequirements{RequiresGPU: true})
	testutil.AssertError(t, err, "expected error when GPU required but not available")
	logger.Success("GPU requirement validation works correctly")
	logger.SectionEnd("Attempt GPU Node Selection")
}

func TestSelectNodeNoHardware(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry")
	reg := setupRegistry(t)
	logger.SectionEnd("Setup Registry")

	logger.SectionStart("Attempt Node Selection Without Hardware Info")
	_, err := SelectNode(reg, nil, JobRequirements{MinCores: 1})
	testutil.AssertError(t, err, "expected error with no hardware info")
	logger.Success("Hardware info validation works correctly")
	logger.SectionEnd("Attempt Node Selection Without Hardware Info")
}

func TestSelectNodeMissingHardwareSkips(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Select Node with Partial Hardware Info")
	node, err := SelectNode(reg, hw, JobRequirements{})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "n1", node, "selected node with available hardware info")
	logger.Success("Partial hardware info handling works correctly")
	logger.SectionEnd("Select Node with Partial Hardware Info")
}

func TestSelectNodePrefersCpuNodeForCpuJobs(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 16, MemoryGB: 32, HasGPU: false},
		"n2": {Cores: 20, MemoryGB: 64, HasGPU: true},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Select Node for CPU Job")
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 8, MinMemoryGB: 16})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "n1", node, "selected CPU node for CPU workload")
	logger.Success("CPU node preference for CPU jobs works correctly")
	logger.SectionEnd("Select Node for CPU Job")
}

func TestSelectNodeRewardsFreshHeartbeats(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry and Hardware")
	reg := setupRegistry(t)
	hw := map[string]HardwareInfo{
		"n1": {Cores: 8, MemoryGB: 16},
		"n2": {Cores: 8, MemoryGB: 16},
	}
	logger.SectionEnd("Setup Registry and Hardware")

	logger.SectionStart("Update Heartbeat and Select Node")
	time.Sleep(150 * time.Millisecond)
	reg.UpdateHeartbeat("n2")
	node, err := SelectNode(reg, hw, JobRequirements{MinCores: 4, MinMemoryGB: 8})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "n2", node, "selected fresher node")
	logger.Success("Heartbeat freshness preference works correctly")
	logger.SectionEnd("Update Heartbeat and Select Node")
}

func TestSelectNodeTierPriority(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry")
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer reg.Close()
	testutil.AssertNoError(t, reg.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:01", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}), "register micro node")
	testutil.AssertNoError(t, reg.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:02", noderegistry.NodeOptions{Tier: "big", WarmCache: true}), "register big node")
	reg.UpdateHeartbeat("micro")
	reg.UpdateHeartbeat("big")
	logger.SectionEnd("Setup Registry")

	logger.SectionStart("Setup Hardware Info")
	hw := map[string]HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 16, MemoryGB: 64, HasGPU: true},
	}
	logger.SectionEnd("Setup Hardware Info")

	logger.SectionStart("Select Node by Tier Priority")
	node, err := SelectNode(reg, hw, JobRequirements{AllowedTiers: []string{"big", "micro"}})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "big", node, "selected higher priority tier")
	logger.Success("Tier priority selection works correctly")
	logger.SectionEnd("Select Node by Tier Priority")
}

func TestSelectNodeWarmCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry")
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer reg.Close()
	testutil.AssertNoError(t, reg.Register("cold", "192.168.1.4", "AA:BB:CC:DD:EE:03", noderegistry.NodeOptions{Tier: "micro"}), "register cold node")
	testutil.AssertNoError(t, reg.Register("warm", "192.168.1.5", "AA:BB:CC:DD:EE:04", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}), "register warm node")
	reg.UpdateHeartbeat("cold")
	reg.UpdateHeartbeat("warm")
	logger.SectionEnd("Setup Registry")

	logger.SectionStart("Setup Hardware Info")
	hw := map[string]HardwareInfo{
		"cold": {Cores: 4, MemoryGB: 8},
		"warm": {Cores: 4, MemoryGB: 8},
	}
	logger.SectionEnd("Setup Hardware Info")

	logger.SectionStart("Select Node with Warm Cache Requirement")
	node, err := SelectNode(reg, hw, JobRequirements{RequireWarmCache: true})
	testutil.AssertNoError(t, err, "SelectNode operation")
	testutil.AssertEqual(t, "warm", node, "selected warm cache node")
	logger.Success("Warm cache requirement selection works correctly")
	logger.SectionEnd("Select Node with Warm Cache Requirement")
}
