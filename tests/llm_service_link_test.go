package tests

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestLLMServiceLinks(t *testing.T) {
	RequireLlamaEnv(t)
	cmd := exec.Command("go", "test", "-c", "./pkg/llm_service")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	if bytes.Contains(out, []byte("undefined")) && strings.Contains(string(out), "ggml") {
		t.Fatalf("linker unresolved ggml symbols:\n%s", out)
	}
}
