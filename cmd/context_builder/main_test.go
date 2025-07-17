package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndexSearch(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world"), 0o644)
	cfg := config{docsDir: dir, indexPath: filepath.Join(dir, "idx.json")}
	idx, err := buildIndex(cfg)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	var loaded Index
	if err := loaded.Load(cfg.indexPath); err != nil {
		t.Fatalf("load: %v", err)
	}
	res := loaded.Search("hello", 1)
	if len(res) != 1 || res[0] == "" {
		t.Fatalf("unexpected result %v", res)
	}
}

func TestRunEOneshot(t *testing.T) {
	dir := t.TempDir()
	defer os.Unsetenv("CTX_DOC_DIR")
	defer os.Unsetenv("CTX_PERSIST_PATH")
	defer os.Unsetenv("CTX_ONESHOT")
	os.Setenv("CTX_DOC_DIR", dir)
	os.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	os.Setenv("CTX_ONESHOT", "1")

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("foo"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	if err := RunE(); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "idx.json")); err != nil {
		t.Fatalf("index not created: %v", err)
	}
}
