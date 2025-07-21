package tests

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestLlamaFlagsCommand(t *testing.T) {
	RequireLlamaEnv(t)
	cmd := exec.Command(config.GoBinary(), "run", "../cmd/llama_flags")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	s := string(out)
	if !strings.Contains(s, "CGO_CFLAGS") || !strings.Contains(s, "CGO_LDFLAGS") {
		t.Fatalf("unexpected output: %s", s)
	}
}
