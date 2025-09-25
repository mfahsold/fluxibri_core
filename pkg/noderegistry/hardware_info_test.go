// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHardwareInfo(t *testing.T) {
	dir := t.TempDir()
	reg := NewWithHardware(filepath.Join(dir, "nodes.yaml"), filepath.Join(dir, "hardware.yaml"))
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	data := []byte(`{"cores":4}`)
	if !reg.SetHardwareInfo("n1", data) {
		t.Fatalf("expected true when setting info")
	}
	got, ok := reg.GetHardwareInfo("n1")
	if !ok {
		t.Fatalf("expected info for n1")
	}
	if string(got) != string(data) {
		t.Fatalf("unexpected info: %s", string(got))
	}

	if reg.SetHardwareInfo("missing", []byte("x")) {
		t.Fatalf("expected false for missing node")
	}
	if _, ok := reg.GetHardwareInfo("missing"); ok {
		t.Fatalf("expected no info for missing node")
	}
}

func TestSetHardwareInfoNoChange(t *testing.T) {
	dir := t.TempDir()
	nodes := filepath.Join(dir, "nodes.yaml")
	hw := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodes, hw)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	data := []byte(`{"cores":4}`)
	if !reg.SetHardwareInfo("n1", data) {
		t.Fatalf("expected true on first set")
	}
	info, err := os.Stat(hw)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	mtime := info.ModTime()
	if reg.SetHardwareInfo("n1", data) {
		t.Fatalf("expected false when data unchanged")
	}
	info2, err := os.Stat(hw)
	if err != nil {
		t.Fatalf("stat2: %v", err)
	}
	if !info2.ModTime().Equal(mtime) {
		t.Fatalf("hardware file should not change")
	}
}

func TestHardwareInfoPersistence(t *testing.T) {
	dir := t.TempDir()
	nodes := filepath.Join(dir, "nodes.yaml")
	hw := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodes, hw)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	data := []byte(`{"cores":4}`)
	if !reg.SetHardwareInfo("n1", data) {
		t.Fatalf("expected true when setting info")
	}
	reg.Close()

	reg2 := NewWithHardware(nodes, hw)
	got, ok := reg2.GetHardwareInfo("n1")
	if !ok || string(got) != string(data) {
		t.Fatalf("unexpected info after reload: %s", string(got))
	}
}

func TestHardwareInfoDeletePersistence(t *testing.T) {
	dir := t.TempDir()
	nodes := filepath.Join(dir, "nodes.yaml")
	hw := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodes, hw)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", NodeOptions{}); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if !reg.SetHardwareInfo("n1", []byte(`{"cores":4}`)) {
		t.Fatalf("expected true when setting info")
	}
	reg.Close()

	reg2 := NewWithHardware(nodes, hw)
	if _, ok := reg2.GetHardwareInfo("n1"); !ok {
		t.Fatalf("expected info before deletion")
	}
	if err := reg2.Delete("n1"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	reg2.Close()

	reg3 := NewWithHardware(nodes, hw)
	if _, ok := reg3.GetHardwareInfo("n1"); ok {
		t.Fatalf("expected no info after reload")
	}
}
