package tests

import (
	"os/exec"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestCheckLlamaEnvCmd(t *testing.T) {
	RequireLlamaEnv(t)
	out, err := exec.Command(config.GoBinary(), "run", "./cmd/check_llama_env").CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
}
