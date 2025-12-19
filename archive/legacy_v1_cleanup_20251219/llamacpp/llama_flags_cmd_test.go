// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestLlamaFlagsCommand(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Llama Flags Command Setup")
	RequireLlamaEnv(t)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("unable to resolve repository root")
	}
	repoRoot := filepath.Dir(filepath.Dir(file))
	logger.Metric("repo_root", repoRoot, "path")

	cmdPath := filepath.Join(repoRoot, "cmd", "llama_flags")
	logger.Metric("cmd_path", cmdPath, "path")

	logger.SectionEnd("Llama Flags Command Setup")

	logger.SectionStart("Llama Flags Command Execution")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", cmdPath)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "running llama_flags command")
	logger.Metric("command_output", string(out), "text")

	s := string(out)
	testutil.AssertTrue(t, strings.Contains(s, "CGO_CFLAGS"), "output contains CGO_CFLAGS")
	testutil.AssertTrue(t, strings.Contains(s, "CGO_LDFLAGS"), "output contains CGO_LDFLAGS")
	logger.Success("Llama flags command executed successfully with expected output")

	logger.SectionEnd("Llama Flags Command Execution")
}
