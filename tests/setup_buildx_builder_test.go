package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSetupBuildxBuilderEmptyCacheDir(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", "./cmd/fluxibri", "builder", "setup", "--dry-run")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CACHE_DIR=")
	if err := cmd.Run(); err == nil {
		t.Fatal("expected non-zero exit when CACHE_DIR is empty")
	}
}
