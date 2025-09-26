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
)

func TestSmokeRedisStartScript(t *testing.T) {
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
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	conf := filepath.Join(tmp, "redis.conf")
	data, err := os.ReadFile(filepath.Join(repoRoot, "redis.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, data, 0o644); err != nil {
		t.Fatal(err)
	}

	name := "redis-test-" + strings.ReplaceAll(t.Name(), "/", "-")
	port, err := portutil.GetFreePort()
	if err != nil {
		t.Fatalf("get free port: %v", err)
	}
	env := append(os.Environ(),
		"REDIS_CONF="+conf,
		"REDIS_CONTAINER_NAME="+name,
	)

	cmd := exec.Command(testhelpers.EnsureTool(t, "bash"), "scripts/start_redis_stack.sh", fmt.Sprintf("%d", port))
	cmd.Dir = repoRoot
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("start_redis_stack.sh: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })

	wait := exec.Command(testhelpers.EnsureTool(t, "bash"), "scripts/wait_for_redis.sh")
	wait.Dir = repoRoot
	wait.Env = env
	if out, err := wait.CombinedOutput(); err != nil {
		t.Fatalf("wait_for_redis.sh: %v\n%s", err, out)
	}

	ping := exec.Command("docker", "exec", name, "redis-cli", "ping")
	out, err := ping.CombinedOutput()
	if err != nil {
		t.Fatalf("redis ping: %v\n%s", err, out)
	}
	s := strings.TrimSpace(string(out))
	if s != "PONG" && !strings.Contains(s, "NOAUTH") {
		t.Fatalf("unexpected ping output: %s", out)
	}
}
