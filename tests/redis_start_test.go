// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/portutil"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	testutil "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSmokeRedisStartScript(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Redis Start Script Setup")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	if err := exec.Command(testhelpers.EnsureTool(t, "docker"), "info").Run(); err != nil {
		t.Skip("docker daemon not running")
	}

	// Remove default container if running so port 6379 is free
	_ = exec.Command("docker", "rm", "-f", "redis-stack").Run()
	// Also remove any leftover redis-test-* containers to avoid port collisions
	_ = exec.Command("bash", "-c", "docker ps -aq --filter name=^redis-test- | xargs -r docker rm -f").Run()

	repoRoot, err := filepath.Abs("..")
	testutil.AssertNoError(t, err, "getting repository root")
	logger.Metric("repo_root", repoRoot, "path")

	tmp := t.TempDir()
	conf := filepath.Join(tmp, "redis.conf")
	confCandidates := []string{
		filepath.Join(repoRoot, "redis.conf"),
		filepath.Join(repoRoot, "deploy", "configs", "redis.conf"),
	}
	var data []byte
	for _, candidate := range confCandidates {
		if b, readErr := os.ReadFile(candidate); readErr == nil {
			logger.Metric("redis_conf_source", candidate, "path")
			data = b
			break
		}
	}
	testutil.AssertTrue(t, len(data) > 0, "redis.conf not found in expected locations")
	err = os.WriteFile(conf, data, 0o644)
	testutil.AssertNoError(t, err, "writing redis config")

	name := "redis-test-" + strings.ReplaceAll(t.Name(), "/", "-")
	port, err := portutil.GetFreePort()
	testutil.AssertNoError(t, err, "getting free port")
	logger.Metric("redis_port", port, "port")
	logger.Metric("container_name", name, "name")

	env := append(os.Environ(),
		"REDIS_CONF="+conf,
		"REDIS_CONTAINER_NAME="+name,
	)
	logger.SectionEnd("Redis Start Script Setup")

	logger.SectionStart("Redis Start Script Execution")
	cmd := exec.Command(testhelpers.EnsureTool(t, "bash"), "scripts/start_redis_stack.sh", fmt.Sprintf("%d", port))
	cmd.Dir = repoRoot
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "starting redis stack")

	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })

	wait := exec.Command(testhelpers.EnsureTool(t, "bash"), "scripts/wait_for_redis.sh")
	wait.Dir = repoRoot
	wait.Env = env
	out, err = wait.CombinedOutput()
	testutil.AssertNoError(t, err, "waiting for redis")

	ping := exec.Command("docker", "exec", name, "redis-cli", "ping")
	out, err = ping.CombinedOutput()
	testutil.AssertNoError(t, err, "pinging redis")
	s := strings.TrimSpace(string(out))
	testutil.AssertTrue(t, s == "PONG" || strings.Contains(s, "NOAUTH"), "redis ping should return PONG or NOAUTH")
	logger.Success("Redis start script test completed successfully")
	logger.SectionEnd("Redis Start Script Execution")
}
