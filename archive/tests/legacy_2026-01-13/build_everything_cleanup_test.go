// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestBuildEverythingCleanup(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "docker.log")
	dockerPath := filepath.Join(tmpDir, "docker")
	if err := os.WriteFile(dockerPath, []byte("#!/usr/bin/env bash\necho \"$@\" >> \""+logFile+"\"\n"), 0o755); err != nil {
		testutil.AssertNoError(t, err, "write docker stub script")
	}

	stub := func(name, content string) {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0o755); err != nil {
			testutil.AssertNoError(t, err, "stub %s tool", name)
		}
	}
	realMktemp := testhelpers.EnsureTool(t, "mktemp")
	realRm := testhelpers.EnsureTool(t, "rm")
	realBash := testhelpers.EnsureTool(t, "bash")
	stub("mktemp", fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realMktemp))
	stub("rm", fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realRm))
	stub("bash", fmt.Sprintf("#!/bin/sh\nexec %s \"$@\"\n", realBash))
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Execute Cleanup Test")
	script := `cleanup(){
  [[ ${REGISTRY_STARTED:-0} -eq 1 ]] && docker rm -f flux-registry >/dev/null || true
}
REGISTRY_STARTED=1
BUILDKITD_CONFIG=$(mktemp)
trap 'cleanup; rm -f "$BUILDKITD_CONFIG"' EXIT
echo $BUILDKITD_CONFIG
exit 1
`
	cmd := exec.Command(testhelpers.EnsureTool(t, "bash"), "-c", script)
	cleanup := testhelpers.WithPath(t, tmpDir)
	defer cleanup()
	cmd.Env = os.Environ()
	out, _ := cmd.CombinedOutput()
	conf := strings.TrimSpace(string(out))
	if _, err := os.Stat(conf); !os.IsNotExist(err) {
		testutil.AssertTrue(t, os.IsNotExist(err), "config file should be removed by cleanup, but stat error: %v", err)
	}
	data, err := os.ReadFile(logFile)
	testutil.AssertNoError(t, err, "read docker command log")

	testutil.AssertTrue(t, strings.Contains(string(data), "rm -f flux-registry"), "cleanup should execute docker rm command, log: %s", data)
	logger.Success("Build cleanup test completed successfully")
	logger.SectionEnd("Execute Cleanup Test")
}
