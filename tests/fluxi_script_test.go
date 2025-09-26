// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/cliutils"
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
