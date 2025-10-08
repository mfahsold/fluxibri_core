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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSetupLlamaCppMissingDeps(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Llama CPP Missing Deps Test")
	t.Skip("needs full bash environment")
	repoRoot, err := filepath.Abs("..")
	testutil.AssertNoError(t, err, "getting repository root")
	logger.Metric("repo_root", repoRoot, "path")

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	err = os.Mkdir(binDir, 0o755)
	testutil.AssertNoError(t, err, "creating bin directory")

	// stub tools except cmake
	stub := func(name string) {
		err := os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755)
		testutil.AssertNoError(t, err, "creating stub for "+name)
	}
	tools := []string{"git", "make", "g++", "pkg-config"}
	for _, n := range tools {
		stub(n)
	}
	logger.Metric("stubbed_tools", strings.Join(tools, ", "), "list")

	src := filepath.Join(tmp, "llama.cpp")
	err = os.MkdirAll(filepath.Join(src, ".git"), 0o755)
	testutil.AssertNoError(t, err, "creating git directory")
	err = os.MkdirAll(filepath.Join(src, "ggml", "include"), 0o755)
	testutil.AssertNoError(t, err, "creating ggml include directory")
	err = os.WriteFile(filepath.Join(src, "ggml", "include", "ggml.h"), []byte(""), 0o644)
	testutil.AssertNoError(t, err, "creating ggml.h header file")

	logger.Success("Test environment setup complete")

	logger.SectionEnd("Setup Llama CPP Missing Deps Test")

	logger.SectionStart("Setup Llama CPP Execution")
	cmd := exec.Command("/bin/bash", filepath.Join(repoRoot, "scripts", "setup_llama_cpp.sh"), "--dry-run", "--local-src", src)
	cmd.Env = append(os.Environ(), "PATH="+binDir)
	out, err := cmd.CombinedOutput()
	testutil.AssertError(t, err, "expected command to fail")
	logger.Metric("command_output", string(out), "text")

	testutil.AssertTrue(t, strings.Contains(string(out), "fluxibri install --yes"), "install hint present in output")
	logger.Success("Missing dependencies correctly detected")

	logger.SectionEnd("Setup Llama CPP Execution")
}
