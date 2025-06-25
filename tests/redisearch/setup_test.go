package redisearch_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSetupRedisearchScript(t *testing.T) {
	t.Parallel()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repoRoot, "tests", "redisearch", "setup_test.sh")
	cmd := exec.Command("bash", script)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
}
