package memvid

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSearchFindsContent ensures that building and loading an MP4 index via
// ffmpeg preserves the text segments so a simple search returns the original
// snippet.
func TestSearchFindsContent(t *testing.T) {
	t.Parallel()
	ff := os.Getenv("FFMPEG_BIN")
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		t.Skipf("%s not available", ff)
	}
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world"), 0o644)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	s2 := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	res := s2.Search("hello", 1)
	if len(res) != 1 || !strings.Contains(res[0], "hello") {
		t.Fatalf("unexpected result: %v", res)
	}

	// multi-word query should still find the segment from the loaded index
	res = s2.Search("world hello", 1)
	if len(res) != 1 {
		t.Fatalf("multi-word query failed: %v", res)
	}
}

// TestLazyLoad decodes segments on demand when MEMVID_KEEP_TEXT=0.
func TestLazyLoad(t *testing.T) {
	t.Parallel()
	ff := os.Getenv("FFMPEG_BIN")
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		t.Skipf("%s not available", ff)
	}
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello lazy"), 0o644)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	os.Setenv("MEMVID_KEEP_TEXT", "0")
	s := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	s2 := NewStore(dir, filepath.Join(dir, "index.mp4"))
	if err := s2.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	res := s2.Search("lazy", 1)
	if len(res) != 1 || !strings.Contains(res[0], "lazy") {
		t.Fatalf("unexpected result: %v", res)
	}
}
