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
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestWatcherReflectsFileChanges(t *testing.T) {
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hardwarePath := filepath.Join(dir, "hardware.yaml")

	// create initial empty files
	if err := os.WriteFile(nodesPath, []byte("{}"), 0644); err != nil {
		t.Fatalf("write nodes file: %v", err)
	}
	if err := os.WriteFile(hardwarePath, []byte("{}"), 0644); err != nil {
		t.Fatalf("write hardware file: %v", err)
	}

	reg := NewWithHardware(nodesPath, hardwarePath)
	defer reg.Close()

	// update nodes file
	nodesData := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	if err := os.WriteFile(nodesPath, nodesData, 0644); err != nil {
		t.Fatalf("rewrite nodes file: %v", err)
	}

	// wait until list reflects update
	wait := time.Now().Add(500 * time.Millisecond)
	for {
		list := reg.List()
		if len(list) == 1 && list[0].Name == "n1" {
			break
		}
		if time.Now().After(wait) {
			t.Fatalf("timeout waiting for nodes update, got %v", list)
		}
		time.Sleep(20 * time.Millisecond)
	}

	hwData := []byte("n1:\n  cores: 4\n  memory_gb: 8\n")
	if err := os.WriteFile(hardwarePath, hwData, 0644); err != nil {
		t.Fatalf("rewrite hardware file: %v", err)
	}

	wait = time.Now().Add(500 * time.Millisecond)
	for {
		info := reg.ListHardwareInfo()
		if data, ok := info["n1"]; ok && len(data) > 0 {
			break
		}
		if time.Now().After(wait) {
			t.Fatalf("timeout waiting for hardware update, got %v", info)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWatcherRenameDebounced(t *testing.T) {
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hardwarePath := filepath.Join(dir, "hardware.yaml")

	initial := []byte("n1:\n  ip: 192.168.0.2\n  mac: AA:BB:CC:DD:EE:FF\n")
	if err := os.WriteFile(nodesPath, initial, 0644); err != nil {
		t.Fatalf("write nodes file: %v", err)
	}
	if err := os.WriteFile(hardwarePath, []byte("{}"), 0644); err != nil {
		t.Fatalf("write hardware file: %v", err)
	}

	var buf bytes.Buffer
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = ""
	logger := zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(&buf), zap.DebugLevel))
	old := logging.Logger
	logging.Logger = logger
	defer func() { logging.Logger = old }()

	reg := NewWithHardware(nodesPath, hardwarePath)
	defer reg.Close()

	// allow watcher to start
	time.Sleep(50 * time.Millisecond)

	renamed := nodesPath + ".tmp"
	if err := os.Rename(nodesPath, renamed); err != nil {
		t.Fatalf("rename away: %v", err)
	}
	if err := os.Rename(renamed, nodesPath); err != nil {
		t.Fatalf("rename back: %v", err)
	}

	// wait for a possible reload
	time.Sleep(300 * time.Millisecond)

	if bytes.Count(buf.Bytes(), []byte("reloading nodes from")) != 1 {
		t.Fatalf("expected 1 reload, got %d; logs: %s", bytes.Count(buf.Bytes(), []byte("reloading nodes from")), buf.String())
	}
}
