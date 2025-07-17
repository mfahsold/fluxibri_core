package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSkipAfterLoadEnv(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=fromfile\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	t.Setenv("REDIS_HOST", "")
	if err := LoadEnv(); err != nil {
		t.Fatalf("loadenv: %v", err)
	}
	t.Setenv("REDIS_HOST", "custom")
	Load()
	if os.Getenv("REDIS_HOST") != "custom" {
		t.Fatalf("env overwritten: %s", os.Getenv("REDIS_HOST"))
	}
}
