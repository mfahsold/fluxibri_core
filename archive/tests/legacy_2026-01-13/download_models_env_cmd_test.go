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

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestDownloadModelsEnvPermission(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Download Models Permission Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	// RequireLlamaLib(t) // Commented out - llama library archived
	testhelpers.UnsetAliases(t)

	repoRoot, err := filepath.Abs("..")
	testutil.AssertNoError(t, err, "getting repository root")
	logger.Metric("repo_root", repoRoot, "path")

	tmp := t.TempDir()
	err = os.Chmod(tmp, 0o777)
	testutil.AssertNoError(t, err, "setting temp directory permissions")

	gocache := filepath.Join(tmp, "gocache")
	err = os.Mkdir(gocache, 0o777)
	testutil.AssertNoError(t, err, "creating gocache directory")

	cache := filepath.Join(tmp, "cache")
	err = os.Mkdir(cache, 0o555)
	testutil.AssertNoError(t, err, "creating cache directory with read-only permissions")

	src := filepath.Join(tmp, "src.gguf")
	err = os.WriteFile(src, []byte("x"), 0o644)
	testutil.AssertNoError(t, err, "creating source model file")

	logger.Success("Test environment setup complete")

	logger.SectionEnd("Download Models Permission Setup")

	logger.SectionStart("Download Models Permission Test")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/download_models_env", "--no-dotenv", "--download")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"SMALL_MODEL_REPO=file://"+src,
		"MODEL_CACHE="+cache,
		"GOCACHE="+gocache,
		"CGO_ENABLED=1",
	)
	// Note: syscall.Credential is Unix-specific, removing for cross-platform compatibility
	out, err := cmd.CombinedOutput()
	testutil.AssertError(t, err, "expected command to fail due to permissions")
	logger.Metric("command_output", string(out), "text")

	testutil.AssertTrue(t, strings.Contains(string(out), "permission denied: set MODEL_CACHE to a writable directory"), "correct permission denied message")
	logger.Success("Permission check working correctly")

	logger.SectionEnd("Download Models Permission Test")
}
