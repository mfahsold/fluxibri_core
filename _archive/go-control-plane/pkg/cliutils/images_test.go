// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cliutils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelectLlamaImageFallback(t *testing.T) {
	os.Unsetenv("LLAMA_SERVER_IMAGE")
	dir := t.TempDir()
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir)
	defer os.Setenv("PATH", oldPath)

	img, _ := SelectLlamaImage()
	if img != llamaServerCPU {
		t.Fatalf("expected %s, got %s", llamaServerCPU, img)
	}
}

func TestSelectLlamaImageEnv(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("LLAMA_SERVER_IMAGE", "custom")
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir)
	defer func() {
		os.Setenv("PATH", oldPath)
		os.Unsetenv("LLAMA_SERVER_IMAGE")
	}()

	img, _ := SelectLlamaImage()
	if img != "custom" {
		t.Fatalf("expected custom, got %s", img)
	}
}

func TestSelectLlamaImageNvidia(t *testing.T) {
	os.Unsetenv("LLAMA_SERVER_IMAGE")
	dir := t.TempDir()
	stub := filepath.Join(dir, "nvidia-smi")
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0"), 0755)
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	img, _ := SelectLlamaImage()
	if img != llamaServerCUDA {
		t.Fatalf("expected %s, got %s", llamaServerCUDA, img)
	}
}
