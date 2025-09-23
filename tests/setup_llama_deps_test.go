// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupLlamaCppMissingDeps(t *testing.T) {
	t.Skip("needs full bash environment")
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	os.Mkdir(binDir, 0o755)

	// stub tools except cmake
	stub := func(name string) {
		os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	}
	for _, n := range []string{"git", "make", "g++", "pkg-config"} {
		stub(n)
	}

	src := filepath.Join(tmp, "llama.cpp")
	os.MkdirAll(filepath.Join(src, ".git"), 0o755)
	os.MkdirAll(filepath.Join(src, "ggml", "include"), 0o755)
	os.WriteFile(filepath.Join(src, "ggml", "include", "ggml.h"), []byte(""), 0o644)

	cmd := exec.Command("/bin/bash", filepath.Join(repoRoot, "scripts", "setup_llama_cpp.sh"), "--dry-run", "--local-src", src)
	cmd.Env = append(os.Environ(), "PATH="+binDir)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected failure, got success: %s", out)
	}
	if !strings.Contains(string(out), "fluxibri install --yes") {
		t.Fatalf("missing install hint: %s", out)
	}
}
