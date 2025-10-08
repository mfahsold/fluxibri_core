// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestWatcherReflectsFileChanges(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Environment")
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hardwarePath := filepath.Join(dir, "hardware.yaml")

	// create initial empty files
	testutil.AssertNoError(t, os.WriteFile(nodesPath, []byte("{}"), 0644), "write nodes file")
	testutil.AssertNoError(t, os.WriteFile(hardwarePath, []byte("{}"), 0644), "write hardware file")
	logger.Metric("nodes_file", nodesPath, "path")
	logger.Metric("hardware_file", hardwarePath, "path")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Initialize Registry with Watcher")
	reg := NewWithHardware(nodesPath, hardwarePath)
	defer reg.Close()
	logger.Success("Registry initialized with file watcher")
	logger.SectionEnd("Initialize Registry with Watcher")

	logger.SectionStart("Update Nodes File")
	// update nodes file
	nodesData := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	testutil.AssertNoError(t, os.WriteFile(nodesPath, nodesData, 0644), "rewrite nodes file")
	logger.Success("Nodes file updated with test data")
	logger.SectionEnd("Update Nodes File")

	logger.SectionStart("Wait for Nodes Update")
	// wait until list reflects update
	wait := time.Now().Add(500 * time.Millisecond)
	for {
		list := reg.List()
		if len(list) == 1 && list[0].Name == "n1" {
			logger.Success("Nodes list updated successfully")
			break
		}
		if time.Now().After(wait) {
			testutil.AssertTrue(t, false, "should receive nodes update within timeout")
		}
		time.Sleep(20 * time.Millisecond)
	}
	logger.SectionEnd("Wait for Nodes Update")

	logger.SectionStart("Update Hardware File")
	hwData := []byte("n1:\n  cores: 4\n  memory_gb: 8\n")
	testutil.AssertNoError(t, os.WriteFile(hardwarePath, hwData, 0644), "rewrite hardware file")
	logger.Success("Hardware file updated with test data")
	logger.SectionEnd("Update Hardware File")

	logger.SectionStart("Wait for Hardware Update")
	wait = time.Now().Add(500 * time.Millisecond)
	for {
		info := reg.ListHardwareInfo()
		if data, ok := info["n1"]; ok && len(data) > 0 {
			logger.Success("Hardware info updated successfully")
			break
		}
		if time.Now().After(wait) {
			testutil.AssertTrue(t, false, "should receive hardware update within timeout")
		}
		time.Sleep(20 * time.Millisecond)
	}
	logger.SectionEnd("Wait for Hardware Update")
}

func TestWatcherRenameDebounced(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Environment")
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hardwarePath := filepath.Join(dir, "hardware.yaml")

	initial := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	testutil.AssertNoError(t, os.WriteFile(nodesPath, initial, 0644), "write nodes file")
	testutil.AssertNoError(t, os.WriteFile(hardwarePath, []byte("{}"), 0644), "write hardware file")
	logger.Metric("nodes_file", nodesPath, "path")
	logger.Metric("hardware_file", hardwarePath, "path")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Setup Logger for Debounce Testing")
	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = ""
	loggerZap := zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel))
	old := logging.Logger
	logging.Logger = loggerZap
	defer func() { logging.Logger = old }()
	logger.Success("Logger configured for debounce testing")
	logger.SectionEnd("Setup Logger for Debounce Testing")

	logger.SectionStart("Initialize Registry")
	reg := NewWithHardware(nodesPath, hardwarePath)
	defer reg.Close()
	logger.Success("Registry initialized")
	logger.SectionEnd("Initialize Registry")

	logger.SectionStart("Test File Rename Debouncing")
	// allow watcher to start
	time.Sleep(50 * time.Millisecond)
	logger.Metric("watcher_startup_delay", 50, "ms")

	renamed := nodesPath + ".tmp"
	testutil.AssertNoError(t, os.Rename(nodesPath, renamed), "rename away")
	testutil.AssertNoError(t, os.Rename(renamed, nodesPath), "rename back")
	logger.Success("File rename operations completed")
	logger.SectionEnd("Test File Rename Debouncing")

	logger.SectionStart("Wait for Possible Reload")
	// wait for a possible reload
	time.Sleep(300 * time.Millisecond)
	logger.Metric("reload_wait_time", 300, "ms")
	logger.SectionEnd("Wait for Possible Reload")

	logger.SectionStart("Verify Debounce Behavior")
	reloadCount := bytes.Count(buf.Bytes(), []byte("reloading nodes from"))
	testutil.AssertEqual(t, 1, reloadCount, "expected exactly 1 reload due to debouncing")
	logger.Metric("reload_count", reloadCount, "count")
	logger.Success("Debounce behavior verified - only 1 reload occurred")
	logger.SectionEnd("Verify Debounce Behavior")
}
