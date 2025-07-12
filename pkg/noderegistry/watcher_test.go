package noderegistry

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/logging"
)

func TestWatcherReflectsFileChanges(t *testing.T) {
	logging.TestLogger(t)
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
	wait := time.Now().Add(2 * time.Second)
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

	wait = time.Now().Add(2 * time.Second)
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
