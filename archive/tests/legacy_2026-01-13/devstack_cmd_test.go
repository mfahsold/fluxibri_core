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

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestFluxibriDevstackDryRun(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Devstack Dry Run Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	// RequireLlamaLib(t) // Commented out - llama library archived
	repoRoot := config.RepoRoot()
	testutil.AssertTrue(t, repoRoot != "", "repository root must resolve")
	var err error
	logger.Metric("repo_root", repoRoot, "path")

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	err = os.Mkdir(binDir, 0o755)
	testutil.AssertNoError(t, err, "creating bin directory")
	logger.Metric("bin_dir", binDir, "path")

	logFile := filepath.Join(tmp, "bash.log")
	logger.Metric("log_file", logFile, "path")

	stub := func(name, content string) {
		err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755)
		testutil.AssertNoError(t, err, "creating stub for "+name)
	}

	stub("bash", "#!/bin/sh\necho \"$@\" >> \""+logFile+"\"\nexit 0\n")
	realGo, err := exec.LookPath(config.GoBinary())
	testutil.AssertNoError(t, err, "finding go binary")
	realGCC, err := exec.LookPath("gcc")
	testutil.AssertNoError(t, err, "finding gcc binary")
	realLD, err := exec.LookPath("ld")
	testutil.AssertNoError(t, err, "finding ld binary")
	stub("go", "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo go version go1.25.1 linux/amd64; exit 0; fi\nexec "+realGo+" \"$@\"\n")
	stub("gcc", "#!/bin/sh\nexec "+realGCC+" \"$@\"\n")
	stub("ld", "#!/bin/sh\nexec "+realLD+" \"$@\"\n")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}
	logger.Metric("tools_stubbed", fmt.Sprintf("%v", tools), "list")

	model := filepath.Join(tmp, "model.gguf")
	err = os.WriteFile(model, []byte("x"), 0o644)
	testutil.AssertNoError(t, err, "creating model file")
	logger.Success("Test environment setup complete")

	logger.SectionEnd("Devstack Dry Run Setup")

	logger.SectionStart("Devstack Dry Run Execution")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "devstack", "--dry-run", "--rebuild-binding")
	cmd.Dir = repoRoot
	cleanup := testhelpers.WithPath(t, binDir)
	defer cleanup()
	cmd.Env = append(os.Environ(),
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
		"CGO_ENABLED=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("devstack output:\n%s", string(out))
	}
	testutil.AssertNoError(t, err, "running devstack dry run")
	logger.Metric("command_output", string(out), "text")

	testutil.AssertTrue(t, strings.Contains(string(out), "dry run complete"), "dry run completed successfully")

	data, err := os.ReadFile(logFile)
	testutil.AssertNoError(t, err, "reading bash log")
	logData := string(data)
	logger.Metric("bash_log", logData, "text")
	if !strings.Contains(logData, "scripts/setup_llama_cpp.sh") {
		t.Logf("bash log:\n%s", logData)
	}

	testutil.AssertTrue(t, strings.Contains(logData, "scripts/setup_llama_cpp.sh"), "setup_llama_cpp.sh was invoked")
	logger.Success("Devstack dry run executed successfully")

	logger.SectionEnd("Devstack Dry Run Execution")
}

func TestFluxibriDevstackModelCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Devstack Model Cache Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	// RequireLlamaLib(t) // Commented out - llama library archived
	repoRoot := config.RepoRoot()
	testutil.AssertTrue(t, repoRoot != "", "repository root must resolve")
	var err error
	logger.Metric("repo_root", repoRoot, "path")

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	err = os.Mkdir(binDir, 0o755)
	testutil.AssertNoError(t, err, "creating bin directory")
	logger.Metric("bin_dir", binDir, "path")

	bashLog := filepath.Join(tmp, "bash.log")
	mountLog := filepath.Join(tmp, "mount.log")
	logger.Metric("bash_log", bashLog, "path")
	logger.Metric("mount_log", mountLog, "path")

	stub := func(name, content string) {
		err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755)
		testutil.AssertNoError(t, err, "creating stub for "+name)
	}

	stub("bash", fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\n", bashLog))
	stub("mount", fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %s\ntouch \"$2/.mounted\"\n", mountLog))
	stub("mountpoint", "#!/bin/sh\nif [ \"$1\" = \"-q\" ]; then shift; fi\n[ -f \"$1/.mounted\" ]\n")
	stub("sudo", "#!/bin/sh\nshift\n$@")
	tools := []string{"git", "cmake", "make", "g++", "curl", "git-lfs", "pkg-config", "docker", "ffmpeg"}
	for _, tname := range tools {
		stub(tname, "#!/bin/sh\nexit 0\n")
	}
	realGo2, err := exec.LookPath(config.GoBinary())
	testutil.AssertNoError(t, err, "finding go binary")
	realGCC2, err := exec.LookPath("gcc")
	testutil.AssertNoError(t, err, "finding gcc binary")
	realLD2, err := exec.LookPath("ld")
	testutil.AssertNoError(t, err, "finding ld binary")
	stub("go", "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo go version go1.25.1 linux/amd64; exit 0; fi\nexec "+realGo2+" \"$@\"\n")
	stub("gcc", "#!/bin/sh\nexec "+realGCC2+" \"$@\"\n")
	stub("ld", "#!/bin/sh\nexec "+realLD2+" \"$@\"\n")

	cleanup := testhelpers.WithPath(t, binDir)
	defer cleanup()

	model := filepath.Join(tmp, "model.gguf")
	err = os.WriteFile(model, []byte("x"), 0o644)
	testutil.AssertNoError(t, err, "creating model file")

	cacheDir := filepath.Join(tmp, "cache")
	err = os.Mkdir(cacheDir, 0o755)
	testutil.AssertNoError(t, err, "creating cache directory")

	os.Setenv("MODEL_CACHE_SERVER", filepath.Join(tmp, "remote"))
	os.Setenv("MODEL_CACHE", cacheDir)
	defer os.Unsetenv("MODEL_CACHE_SERVER")
	defer os.Unsetenv("MODEL_CACHE")
	logger.SectionEnd("Devstack Model Cache Setup")

	logger.SectionStart("Devstack Model Cache Execution")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "devstack", "--dry-run")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"SMALL_MODEL_PATH="+model,
		"BIG_MODEL_PATH=",
		"CGO_ENABLED=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("devstack output:\n%s", string(out))
	}
	testutil.AssertNoError(t, err, "running devstack command")

	data, err := os.ReadFile(bashLog)
	testutil.AssertNoError(t, err, "reading bash log")
	testutil.AssertTrue(t, strings.Contains(string(data), "scripts/mount_model_cache.sh"), "mount script should be invoked")

	_, err = os.Stat(filepath.Join(cacheDir, ".mounted"))
	testutil.AssertNoError(t, err, "cache should be mounted")
	logger.Success("Model cache devstack test completed successfully")
	logger.SectionEnd("Devstack Model Cache Execution")
}
