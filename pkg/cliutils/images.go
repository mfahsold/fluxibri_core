// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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
	if hasNvidiaSMI() {
		return llamaServerCUDA, fmt.Sprintf("\u25B6 Using default CUDA image %s", llamaServerCUDA)
	}
	return llamaServerCPU, fmt.Sprintf("\u25B6 nvidia-smi not found \u2013 using %s", llamaServerCPU)
}

func hasNvidiaSMI() bool {
	_, err := exec.LookPath("nvidia-smi")
	return err == nil
}
