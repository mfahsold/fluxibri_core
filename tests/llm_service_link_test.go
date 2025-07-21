package tests

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/mfahsold/llm_local/pkg/config"
)

func TestLLMServiceLinks(t *testing.T) {
	RequireLlamaEnv(t)
	cmd := exec.Command(config.GoBinary(), "test", "-c", "./pkg/llm_service")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	if bytes.Contains(out, []byte("undefined")) && strings.Contains(string(out), "ggml") {
		t.Fatalf("linker unresolved ggml symbols:\n%s", out)
	}
}
