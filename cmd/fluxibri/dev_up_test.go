package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestDevUpLoadsEnv(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=1.2.3.4\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("REDIS_HOST")
	viper.Reset()
	t.Setenv("DEVUP_TEST", "init")

	runDevUp(false)

	if got := os.Getenv("REDIS_HOST"); got != "1.2.3.4" {
		t.Fatalf("env not loaded: %q", got)
	}
}
