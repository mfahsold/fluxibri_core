package tests

import (
	"os"
	"testing"

	"github.com/mfahsold/llm_local/pkg/cliutils"
)

func TestSelectLlamaImageFallback(t *testing.T) {
	os.Unsetenv("LLAMA_SERVER_IMAGE")
	dir := t.TempDir()
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir)
	defer os.Setenv("PATH", oldPath)

	img, _ := cliutils.SelectLlamaImage()
	if img != "ghcr.io/ggml-org/llama.cpp:server" {
		t.Errorf("unexpected image %q", img)
	}
}
