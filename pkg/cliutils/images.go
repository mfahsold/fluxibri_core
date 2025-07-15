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
	img := strings.TrimSpace(os.Getenv("LLAMA_SERVER_IMAGE"))
	if img == "" {
		if _, err := exec.LookPath("nvidia-smi"); err == nil {
			img = llamaServerCUDA
		} else {
			img = llamaServerCPU
			return img, fmt.Sprintf("\u25B6 nvidia-smi not found \u2013 using %s", img)
		}
	}
	return img, fmt.Sprintf("\u25B6 Using LLAMA_SERVER_IMAGE=%s", img)
}
