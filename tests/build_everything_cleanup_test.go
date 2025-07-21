package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/llm_local/testhelpers"
)

func TestBuildEverythingCleanup(t *testing.T) {
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "docker.log")
	dockerPath := filepath.Join(tmpDir, "docker")
	if err := os.WriteFile(dockerPath, []byte("#!/usr/bin/env bash\necho \"$@\" >> \""+logFile+"\"\n"), 0o755); err != nil {
		t.Fatalf("write docker stub: %v", err)
	}

	script := `cleanup(){
  [[ ${REGISTRY_STARTED:-0} -eq 1 ]] && docker rm -f flux-registry >/dev/null || true
}
REGISTRY_STARTED=1
BUILDKITD_CONFIG=$(mktemp)
trap 'cleanup; rm -f "$BUILDKITD_CONFIG"' EXIT
echo $BUILDKITD_CONFIG
exit 1
`
	cmd := exec.Command(testhelpers.EnsureTool(t, "bash"), "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+tmpDir+":"+os.Getenv("PATH"))
	out, _ := cmd.CombinedOutput()
	conf := strings.TrimSpace(string(out))
	if _, err := os.Stat(conf); !os.IsNotExist(err) {
		t.Errorf("config file not removed: %v", err)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "rm -f flux-registry") {
		t.Errorf("cleanup not executed, log: %s", data)
	}
}
