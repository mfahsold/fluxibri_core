package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevstackDryRun(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", filepath.Join(root, "cmd", "fluxibri"), "devstack", "--dry-run")
	cmd.Env = append(os.Environ(), "SKIP_MODEL_VERIFY=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("devstack dry-run: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "dry run complete") {
		t.Errorf("unexpected output: %s", out)
	}
}
