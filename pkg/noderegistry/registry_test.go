// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if got := reg.List(); len(got) != 0 {
		t.Fatalf("expected empty list, got %v", got)
	}
}

func TestRegisterAndPersist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{Tier: "Micro", Models: []string{"gemma", "gemma"}, WarmCache: true}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	reg2 := New(path)
	defer reg2.Close()
	nodes := reg2.List()
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %v", nodes)
	}
	if nodes[0].Name != "n1" || nodes[0].IP != "192.168.0.2" || nodes[0].MAC != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("unexpected node %+v", nodes[0])
	}
	if nodes[0].Tier != "micro" {
		t.Fatalf("expected tier micro, got %q", nodes[0].Tier)
	}
	if !reflect.DeepEqual(nodes[0].Models, []string{"gemma"}) {
		t.Fatalf("unexpected models %v", nodes[0].Models)
	}
	if !nodes[0].WarmCache {
		t.Fatalf("expected warm cache true")
	}
}

func TestValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if err := reg.Register("bad", "999.1.1.1", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err == nil {
		t.Fatalf("expected error for invalid IP")
	}
	if err := reg.Register("bad2", "192.168.0.2", "invalid", NodeOptions{}); err == nil {
		t.Fatalf("expected error for invalid MAC")
	}
}

func TestLoadInvalidYAML(t *testing.T) {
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
	if err := os.WriteFile(path, contents, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	reg := New(path)
	nodes := reg.List()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 valid nodes, got %v", nodes)
	}
	names := map[string]bool{}
	for _, n := range nodes {
		names[n.Name] = true
	}
	if !names["good"] || !names["bad_obj"] {
		t.Fatalf("expected nodes 'good' and 'bad_obj', got %v", names)
	}
}

func TestMalformedYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	if err := os.WriteFile(path, []byte("foo: [\nbar: baz\n"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	reg := New(path)
	if len(reg.List()) != 0 {
		t.Fatalf("expected empty registry on malformed YAML")
	}
}

func TestHeartbeat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	nodes := reg.List()
	old := nodes[0].LastSeen
	time.Sleep(10 * time.Millisecond)
	if !reg.UpdateHeartbeat("n1") {
		t.Fatalf("heartbeat failed")
	}
	updated := reg.List()[0].LastSeen
	if updated <= old {
		t.Fatalf("timestamp not updated")
	}
	if reg.UpdateHeartbeat("missing") {
		t.Fatalf("expected false for missing node")
	}
}

func TestActiveSince(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	reg.UpdateHeartbeat("n2")
	active := reg.ActiveSince(10 * time.Millisecond)
	if len(active) != 1 || active[0].Name != "n2" {
		t.Fatalf("expected only n2 active, got %v", active)
	}
}

func TestLoadLogsInvalidIP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml := []byte("bad:\n  ip: 999.1.1.1\n  mac: 00:11:22:33:44:55\n")
	if err := os.WriteFile(path, yaml, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := logging.Init("debug"); err != nil {
		t.Fatalf("init logging: %v", err)
	}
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

	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	reg.load()

	if !strings.Contains(buf.String(), path) || !strings.Contains(buf.String(), "invalid IP address") {
		t.Fatalf("expected log entry for invalid IP, got %q", buf.String())
	}
}

func TestLoadLogsInvalidMAC(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml := []byte("bad:\n  ip: 192.168.0.2\n  mac: invalid\n")
	if err := os.WriteFile(path, yaml, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := logging.Init("debug"); err != nil {
		t.Fatalf("init logging: %v", err)
	}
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

	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry)}
	reg.load()

	if !strings.Contains(buf.String(), path) || !strings.Contains(buf.String(), "invalid MAC address") {
		t.Fatalf("expected log entry for invalid MAC, got %q", buf.String())
	}
}

func TestWatcherReload(t *testing.T) {
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hwPath := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodesPath, hwPath)
	defer reg.Close()

	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register n1 failed: %v", err)
	}
	list := reg.List()
	if len(list) != 1 || list[0].Name != "n1" {
		t.Fatalf("expected n1 in list, got %v", list)
	}

	data := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\nn2:\n  ip: 192.168.0.3\n  mac: 00:11:22:33:44:55\n")
	if err := os.WriteFile(nodesPath, data, 0644); err != nil {
		t.Fatalf("write nodes file: %v", err)
	}

	for i := 0; i < 10; i++ {
		if len(reg.List()) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	list = reg.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 nodes after reload, got %v", list)
	}

	hwData := []byte("n2:\n  cores: 8\n  memory_gb: 16\n  has_gpu: false\n")
	if err := os.WriteFile(hwPath, hwData, 0644); err != nil {
		t.Fatalf("write hardware file: %v", err)
	}

	for i := 0; i < 10; i++ {
		if _, ok := reg.GetHardwareInfo("n2"); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	info, ok := reg.GetHardwareInfo("n2")
	if !ok {
		t.Fatalf("expected hardware info for n2")
	}
	if !strings.Contains(string(info), "\"cores\":8") {
		t.Fatalf("unexpected hardware info: %s", string(info))
	}
}

func TestRegisterDuplicate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.2", "00:11:22:33:44:55", NodeOptions{}); err == nil {
		t.Fatal("expected duplicate IP error")
	}
	if err := reg.Register("n3", "192.168.0.3", "aa:bb:cc:dd:ee:ff", NodeOptions{}); err == nil {
		t.Fatal("expected duplicate MAC error")
	}
}

func TestRegisterIPv6(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()

	ip := "2001:db8::1"
	if err := reg.Register("n1", ip, "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register ipv6: %v", err)
	}

	nodes := reg.List()
	if len(nodes) != 1 || nodes[0].IP != ip {
		t.Fatalf("unexpected nodes %v", nodes)
	}
}

func TestLoadRemovesMissingNodes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	yaml1 := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\nn2:\n  ip: 192.168.0.3\n  mac: 00:11:22:33:44:55\n")
	if err := os.WriteFile(path, yaml1, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	reg := &NodeRegistry{path: path, nodes: make(map[string]*NodeEntry), hwInfo: make(map[string][]byte)}
	reg.load()
	if len(reg.List()) != 2 {
		t.Fatalf("expected 2 nodes, got %v", reg.List())
	}
	reg.hwInfo["n2"] = []byte("info")

	yaml2 := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	if err := os.WriteFile(path, yaml2, 0o644); err != nil {
		t.Fatalf("write file2: %v", err)
	}
	reg.load()
	nodes := reg.List()
	if len(nodes) != 1 || nodes[0].Name != "n1" {
		t.Fatalf("expected only n1 after reload, got %v", nodes)
	}
	if _, ok := reg.hwInfo["n2"]; ok {
		t.Fatalf("expected hardware entry for n2 removed")
	}
}
