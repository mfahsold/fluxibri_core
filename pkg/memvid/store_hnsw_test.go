//go:build memvid_hnsw

package memvid

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func init() {
	p, err := filepath.Abs(filepath.Join("..", "..", "testbin", "ffmpeg-dummy"))
	if err == nil {
		_ = os.Setenv("FFMPEG_PATH", p)
	}
	config.Load()
}

// TestHNSWSearchWorks verifies that the approximate index returns results
// even when the query contains no exact keyword match.
func TestHNSWSearchWorks(t *testing.T) {
	ff := os.Getenv("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		t.Skipf("%s not available", ff)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo.txt"), []byte("foo"), 0o644); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bar.txt"), []byte("bar"), 0o644); err != nil {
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
	res := s2.Search("baz", 1)
	if len(res) == 0 || res[0] != "bar" {
		t.Fatalf("expected bar via hnsw, got %v", res)
	}
}
