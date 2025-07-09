package tests

import (
	"os/exec"
	"strings"
	"testing"
)

func TestSelectLlamaImageFallback(t *testing.T) {
	script := "$(sed -n '158,166p' scripts/fluxi.sh); select_llama_image >/dev/null; echo -n $LLAMA_SERVER_IMAGE"
	cmd := exec.Command("bash", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	if got != "ghcr.io/ggml-org/llama.cpp:server" {
		t.Errorf("unexpected image %q", got)
	}
}
