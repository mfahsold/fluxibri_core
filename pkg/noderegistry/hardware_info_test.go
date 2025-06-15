package noderegistry

import (
	"path/filepath"
	"testing"
)

func TestHardwareInfo(t *testing.T) {
	dir := t.TempDir()
	reg := New(filepath.Join(dir, "nodes.yaml"))
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	data := []byte("sample-info")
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
