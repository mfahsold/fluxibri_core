// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestLoadMissingFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Testing Missing File Load")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	nodes := reg.List()
	testutil.AssertEqual(t, 0, len(nodes), "expected empty list for missing file")
	logger.Success("Missing file correctly returns empty registry")
	logger.SectionEnd("Testing Missing File Load")
}

func TestRegisterAndPersist(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Register Node")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{Tier: "Micro", Models: []string{"gemma", "gemma"}, WarmCache: true})
	testutil.AssertNoError(t, err, "should register node successfully")
	logger.Success("Node registered successfully")
	logger.SectionEnd("Register Node")

	logger.SectionStart("Persist and Reload")
	reg2 := New(path)
	defer reg2.Close()
	nodes := reg2.List()
	testutil.AssertEqual(t, 1, len(nodes), "should have one node after reload")
	node := nodes[0]
	testutil.AssertEqual(t, "n1", node.Name, "node name should match")
	testutil.AssertEqual(t, "192.168.0.2", node.IP, "node IP should match")
	testutil.AssertEqual(t, "AA:BB:CC:DD:EE:FF", node.MAC, "node MAC should match")
	testutil.AssertEqual(t, "micro", node.Tier, "node tier should be normalized to lowercase")
	testutil.AssertEqual(t, []string{"gemma"}, node.Models, "node models should be deduplicated")
	testutil.AssertTrue(t, node.WarmCache, "node warm cache should be true")
	logger.Success("Node persisted and reloaded correctly")
	logger.SectionEnd("Persist and Reload")
}

func TestValidation(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Testing Invalid IP Validation")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	err := reg.Register("bad", "999.1.1.1", "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertError(t, err, "should reject invalid IP address")
	logger.Success("Invalid IP correctly rejected")
	logger.SectionEnd("Testing Invalid IP Validation")

	logger.SectionStart("Testing Invalid MAC Validation")
	err = reg.Register("bad2", "192.168.0.2", "invalid", NodeOptions{})
	testutil.AssertError(t, err, "should reject invalid MAC address")
	logger.Success("Invalid MAC correctly rejected")
	logger.SectionEnd("Testing Invalid MAC Validation")
}

func TestLoadInvalidYAML(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Creating Invalid YAML File")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	contents := []byte(`good:
  ip: 192.168.0.2
  mac: AA:BB:CC:DD:EE:FF
bad_ip:
  ip: 999.1.1.1
  mac: 00:11:22:33:44:55
bad_mac:
  ip: 192.168.0.3
  mac: invalid
junk: some text
bad_obj:
  ip: 192.168.0.4
  nonsense: 123  # no MAC field
`)
	err := os.WriteFile(path, contents, 0644)
	testutil.AssertNoError(t, err, "should write test YAML file")
	logger.Success("Invalid YAML file created")
	logger.SectionEnd("Creating Invalid YAML File")

	logger.SectionStart("Loading and Validating Registry")
	reg := New(path)
	nodes := reg.List()
	testutil.AssertEqual(t, 2, len(nodes), "should load only valid nodes")
	
	names := make(map[string]bool)
	for _, n := range nodes {
		names[n.Name] = true
	}
	testutil.AssertTrue(t, names["good"], "should include valid 'good' node")
	testutil.AssertTrue(t, names["bad_obj"], "should include valid 'bad_obj' node")
	logger.Success("Registry loaded with 2 valid nodes: good, bad_obj")
	logger.SectionEnd("Loading and Validating Registry")
}

func TestMalformedYAML(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Creating Malformed YAML")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	err := os.WriteFile(path, []byte("foo: [\nbar: baz\n"), 0644)
	testutil.AssertNoError(t, err, "should write malformed YAML file")
	logger.Success("Malformed YAML file created")
	logger.SectionEnd("Creating Malformed YAML")

	logger.SectionStart("Loading Malformed YAML")
	reg := New(path)
	nodes := reg.List()
	testutil.AssertEqual(t, 0, len(nodes), "should return empty registry for malformed YAML")
	logger.Success("Malformed YAML correctly handled with empty registry")
	logger.SectionEnd("Loading Malformed YAML")
}

func TestHeartbeat(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Register Node for Heartbeat Test")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertNoError(t, err, "should register node for heartbeat test")
	logger.Success("Node registered for heartbeat testing")
	logger.SectionEnd("Register Node for Heartbeat Test")

	logger.SectionStart("Test Heartbeat Update")
	nodes := reg.List()
	old := nodes[0].LastSeen
	time.Sleep(10 * time.Millisecond)
	updated := reg.UpdateHeartbeat("n1")
	testutil.AssertTrue(t, updated, "heartbeat update should succeed")
	
	newNodes := reg.List()
	newTime := newNodes[0].LastSeen
	testutil.AssertTrue(t, newTime > old, "timestamp should be updated after heartbeat")
	logger.Success("Heartbeat timestamp updated correctly")
	logger.SectionEnd("Test Heartbeat Update")

	logger.SectionStart("Test Missing Node Heartbeat")
	missingUpdated := reg.UpdateHeartbeat("missing")
	testutil.AssertFalse(t, missingUpdated, "heartbeat for missing node should fail")
	logger.Success("Missing node heartbeat correctly rejected")
	logger.SectionEnd("Test Missing Node Heartbeat")
}

func TestActiveSince(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Register Test Nodes")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	
	err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertNoError(t, err, "should register n1")
	
	err = reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", NodeOptions{})
	testutil.AssertNoError(t, err, "should register n2")
	logger.Success("Test nodes registered")
	logger.SectionEnd("Register Test Nodes")

	logger.SectionStart("Update Heartbeat and Test Active Filter")
	time.Sleep(20 * time.Millisecond)
	reg.UpdateHeartbeat("n2")
	active := reg.ActiveSince(10 * time.Millisecond)
	testutil.AssertEqual(t, 1, len(active), "should have one active node")
	testutil.AssertEqual(t, "n2", active[0].Name, "active node should be n2")
	logger.Success("Active node filtering works correctly")
	logger.SectionEnd("Update Heartbeat and Test Active Filter")
}

func TestLoadLogsInvalidIP(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Logging for Invalid IP Test")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml := []byte("bad:\n  ip: 999.1.1.1\n  mac: 00:11:22:33:44:55\n")
	err := os.WriteFile(path, yaml, 0o644)
	testutil.AssertNoError(t, err, "should write invalid IP YAML")
	
	err = logging.Init("debug")
	testutil.AssertNoError(t, err, "should initialize logging")
	
	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "timestamp"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel)
	old := logging.Logger
	logging.Logger = zap.New(core)
	defer func() {
		logging.Logger = old
	}()
	defer logging.Logger.Sync()
	logger.Success("Logging setup completed")
	logger.SectionEnd("Setup Logging for Invalid IP Test")

	logger.SectionStart("Load Registry and Check Logs")
	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	reg.load()

	logOutput := buf.String()
	testutil.AssertTrue(t, strings.Contains(logOutput, path), "log should contain file path")
	testutil.AssertTrue(t, strings.Contains(logOutput, "invalid IP address"), "log should contain invalid IP error")
	logger.Success("Invalid IP correctly logged")
	logger.SectionEnd("Load Registry and Check Logs")
}

func TestLoadLogsInvalidMAC(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Logging for Invalid MAC Test")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml := []byte("bad:\n  ip: 192.168.0.2\n  mac: invalid\n")
	err := os.WriteFile(path, yaml, 0o644)
	testutil.AssertNoError(t, err, "should write invalid MAC YAML")
	
	err = logging.Init("debug")
	testutil.AssertNoError(t, err, "should initialize logging")
	
	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "timestamp"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel)
	old := logging.Logger
	logging.Logger = zap.New(core)
	defer func() {
		logging.Logger = old
	}()
	defer logging.Logger.Sync()
	logger.Success("Logging setup completed")
	logger.SectionEnd("Setup Logging for Invalid MAC Test")

	logger.SectionStart("Load Registry and Check Logs")
	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	reg.load()

	logOutput := buf.String()
	testutil.AssertTrue(t, strings.Contains(logOutput, path), "log should contain file path")
	testutil.AssertTrue(t, strings.Contains(logOutput, "invalid MAC address"), "log should contain invalid MAC error")
	logger.Success("Invalid MAC correctly logged")
	logger.SectionEnd("Load Registry and Check Logs")
}

func TestWatcherReload(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry with Watcher")
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hwPath := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodesPath, hwPath)
	defer reg.Close()

	err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertNoError(t, err, "should register n1")
	
	list := reg.List()
	testutil.AssertEqual(t, 1, len(list), "should have one node initially")
	testutil.AssertEqual(t, "n1", list[0].Name, "initial node should be n1")
	logger.Success("Registry initialized with n1")
	logger.SectionEnd("Setup Registry with Watcher")

	logger.SectionStart("Test Node File Reload")
	data := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\nn2:\n  ip: 192.168.0.3\n  mac: 00:11:22:33:44:55\n")
	err = os.WriteFile(nodesPath, data, 0644)
	testutil.AssertNoError(t, err, "should write updated nodes file")

	// Wait for reload
	for i := 0; i < 10; i++ {
		if len(reg.List()) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	list = reg.List()
	testutil.AssertEqual(t, 2, len(list), "should reload and have 2 nodes")
	logger.Success("Node file reload detected and processed")
	logger.SectionEnd("Test Node File Reload")

	logger.SectionStart("Test Hardware File Reload")
	hwData := []byte("n2:\n  cores: 8\n  memory_gb: 16\n  has_gpu: false\n")
	err = os.WriteFile(hwPath, hwData, 0644)
	testutil.AssertNoError(t, err, "should write hardware file")

	// Wait for hardware reload
	for i := 0; i < 10; i++ {
		if _, ok := reg.GetHardwareInfo("n2"); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	info, ok := reg.GetHardwareInfo("n2")
	testutil.AssertTrue(t, ok, "should have hardware info for n2")
	testutil.AssertTrue(t, strings.Contains(string(info), "\"cores\":8"), "hardware info should contain core count")
	logger.Success("Hardware file reload detected and processed")
	logger.SectionEnd("Test Hardware File Reload")
}

func TestRegisterDuplicate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Registry for Duplicate Tests")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()

	err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertNoError(t, err, "should register n1 successfully")
	logger.Success("Initial node registered")
	logger.SectionEnd("Setup Registry for Duplicate Tests")

	logger.SectionStart("Test Duplicate IP Rejection")
	err = reg.Register("n2", "192.168.0.2", "00:11:22:33:44:55", NodeOptions{})
	testutil.AssertError(t, err, "should reject duplicate IP address")
	logger.Success("Duplicate IP correctly rejected")
	logger.SectionEnd("Test Duplicate IP Rejection")

	logger.SectionStart("Test Duplicate MAC Rejection")
	err = reg.Register("n3", "192.168.0.3", "aa:bb:cc:dd:ee:ff", NodeOptions{})
	testutil.AssertError(t, err, "should reject duplicate MAC address")
	logger.Success("Duplicate MAC correctly rejected")
	logger.SectionEnd("Test Duplicate MAC Rejection")
}

func TestRegisterIPv6(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Register IPv6 Node")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()

	ip := "2001:db8::1"
	err := reg.Register("n1", ip, "AA:BB:CC:DD:EE:FF", NodeOptions{})
	testutil.AssertNoError(t, err, "should register IPv6 node successfully")
	logger.Success("IPv6 node registered")
	logger.SectionEnd("Register IPv6 Node")

	logger.SectionStart("Verify IPv6 Node")
	nodes := reg.List()
	testutil.AssertEqual(t, 1, len(nodes), "should have one IPv6 node")
	testutil.AssertEqual(t, ip, nodes[0].IP, "IPv6 address should be preserved")
	logger.Success("IPv6 node verified correctly")
	logger.SectionEnd("Verify IPv6 Node")
}

func TestLoadRemovesMissingNodes(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Initial Registry")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml1 := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\nn2:\n  ip: 192.168.0.3\n  mac: 00:11:22:33:44:55\n")
	err := os.WriteFile(path, yaml1, 0o644)
	testutil.AssertNoError(t, err, "should write initial YAML")
	
	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry), hwInfo: make(map[string][]byte)}
	reg.load()
	testutil.AssertEqual(t, 2, len(reg.List()), "should load 2 initial nodes")
	reg.hwInfo["n2"] = []byte("info")
	logger.Success("Initial registry loaded with 2 nodes")
	logger.SectionEnd("Setup Initial Registry")

	logger.SectionStart("Reload with Missing Node")
	yaml2 := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	err = os.WriteFile(path, yaml2, 0o644)
	testutil.AssertNoError(t, err, "should write updated YAML")
	
	reg.load()
	nodes := reg.List()
	testutil.AssertEqual(t, 1, len(nodes), "should have only 1 node after reload")
	testutil.AssertEqual(t, "n1", nodes[0].Name, "remaining node should be n1")
	testutil.AssertFalse(t, reg.hwInfo["n2"] != nil, "hardware info for n2 should be removed")
	logger.Success("Missing node correctly removed from registry")
	logger.SectionEnd("Reload with Missing Node")
}
