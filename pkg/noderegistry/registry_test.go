package noderegistry

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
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
}

func TestValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	reg := New(path)
	defer reg.Close()
	if err := reg.Register("bad", "999.1.1.1", "AA:BB:CC:DD:EE:FF"); err == nil {
		t.Fatalf("expected error for invalid IP")
	}
	if err := reg.Register("bad2", "192.168.0.2", "invalid"); err == nil {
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
  nonsense: 123
`)
	if err := os.WriteFile(path, contents, 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	reg := New(path)
	nodes := reg.List()
	if len(nodes) != 1 {
		t.Fatalf("expected 1 valid node, got %v", nodes)
	}
	if nodes[0].Name != "good" {
		t.Fatalf("expected node 'good', got %+v", nodes[0])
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
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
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
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55"); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	reg.UpdateHeartbeat("n2")
	active := reg.ActiveSince(10 * time.Millisecond)
	if len(active) != 1 || active[0].Name != "n2" {
		t.Fatalf("expected only n2 active, got %v", active)
	}
}
