package tests

import (
	"os/exec"
	"testing"
)

func TestCheckLlamaEnvCmd(t *testing.T) {
	RequireLlamaEnv(t)
	out, err := exec.Command("go", "run", "./cmd/check_llama_env").CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
}
