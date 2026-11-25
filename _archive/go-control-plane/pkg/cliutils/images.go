// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cliutils

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

const (
	llamaServerCPU  = "ghcr.io/ggml-org/llama.cpp:server"
	llamaServerCUDA = "ghcr.io/ggml-org/llama.cpp:server-cuda"
)

// SelectLlamaImage chooses the llama-server image based on the presence of
// `nvidia-smi` and the LLAMA_SERVER_IMAGE environment variable. It returns the
// selected image and a short status message.
func SelectLlamaImage() (string, string) {
	// Use GetStringWithFallback with GetEnvDirect fallback to support both
	// Viper config (when loaded) and direct env access (in tests/minimal contexts)
	if img := strings.TrimSpace(config.GetStringWithFallback("LLAMA_SERVER_IMAGE", config.GetEnvDirect("LLAMA_SERVER_IMAGE"))); img != "" {
		return img, fmt.Sprintf("▶ Using LLAMA_SERVER_IMAGE=%s", img)
	}
	if hasNvidiaSMI() {
		return llamaServerCUDA, fmt.Sprintf("▶ Using default CUDA image %s", llamaServerCUDA)
	}
	return llamaServerCPU, fmt.Sprintf("▶ nvidia-smi not found – using %s", llamaServerCPU)
}

func hasNvidiaSMI() bool {
	_, err := exec.LookPath("nvidia-smi")
	return err == nil
}
