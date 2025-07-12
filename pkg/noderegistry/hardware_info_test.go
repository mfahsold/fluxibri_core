package noderegistry

import (
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/logging"
)

func TestHardwareInfo(t *testing.T) {
	logging.TestLogger(t)
	dir := t.TempDir()
	reg := NewWithHardware(filepath.Join(dir, "nodes.yaml"), filepath.Join(dir, "hardware.yaml"))
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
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

func TestHardwareInfoPersistence(t *testing.T) {
	logging.TestLogger(t)
	dir := t.TempDir()
	nodes := filepath.Join(dir, "nodes.yaml")
	hw := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodes, hw)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	data := []byte(`{"cores":4}`)
	if !reg.SetHardwareInfo("n1", data) {
		t.Fatalf("expected true when setting info")
	}
	reg.Close()

	reg2 := NewWithHardware(nodes, hw)
	defer reg2.Close()
	got, ok := reg2.GetHardwareInfo("n1")
	if !ok || string(got) != string(data) {
		t.Fatalf("unexpected info after reload: %s", string(got))
	}
}

func TestHardwareInfoDeletePersistence(t *testing.T) {
	logging.TestLogger(t)
	dir := t.TempDir()
	nodes := filepath.Join(dir, "nodes.yaml")
	hw := filepath.Join(dir, "hardware.yaml")
	reg := NewWithHardware(nodes, hw)
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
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
	reg3 := NewWithHardware(nodes, hw)
	defer reg3.Close()
	if _, ok := reg3.GetHardwareInfo("n1"); ok {
		t.Fatalf("expected no info after reload")
	}
}
