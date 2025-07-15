package cliutils

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	llamaServerCPU  = "ghcr.io/ggml-org/llama.cpp:server"
	llamaServerCUDA = "ghcr.io/ggml-org/llama.cpp:server-cuda"
)

// SelectLlamaImage chooses the llama-server image based on the presence of
// `nvidia-smi` and the LLAMA_SERVER_IMAGE environment variable. It returns the
// selected image and a short status message.
func SelectLlamaImage() (string, string) {
	if img := strings.TrimSpace(os.Getenv("LLAMA_SERVER_IMAGE")); img != "" {
		return img, fmt.Sprintf("\u25B6 Using LLAMA_SERVER_IMAGE=%s", img)
	}
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return llamaServerCPU, fmt.Sprintf("\u25B6 nvidia-smi not found \u2013 using %s", llamaServerCPU)
	}
	return llamaServerCUDA, fmt.Sprintf("\u25B6 Using LLAMA_SERVER_IMAGE=%s", llamaServerCUDA)
}
