package tests

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLlamaFlagsCommand(t *testing.T) {
	RequireLlamaEnv(t)
	out, err := exec.Command("go", "run", "../cmd/llama_flags").CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	s := string(out)
	if !strings.Contains(s, "CGO_CFLAGS") || !strings.Contains(s, "CGO_LDFLAGS") {
		t.Fatalf("unexpected output: %s", s)
	}
}
