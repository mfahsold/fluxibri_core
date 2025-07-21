package tests

import (
	"os"
	"os/exec"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/testhelpers"
)

func TestCheckLlamaEnvCmd(t *testing.T) {
	RequireLlamaEnv(t)
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/check_llama_env")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
}
