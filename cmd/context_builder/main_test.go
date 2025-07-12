package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/memvid"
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

func TestMemvidBuild(t *testing.T) {
	ff := os.Getenv("FFMPEG_BIN")
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		t.Skipf("%s not found", ff)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world"), 0o644)
	cfg := config{docsDir: dir, indexPath: filepath.Join(dir, "index.mp4")}
	if err := buildMemvid(cfg); err != nil {
		t.Fatalf("memvid build: %v", err)
	}
	store := memvid.NewStore(dir, cfg.indexPath)
	if err := store.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if res := store.Search("world", 1); len(res) != 1 {
		t.Fatalf("unexpected result %v", res)
	}
}
