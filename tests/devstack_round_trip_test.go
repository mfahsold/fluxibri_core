// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSmokeDevstackRoundTrip(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
	if os.Getenv("RUN_DEVSTACK_TESTS") == "" {
		t.Skip("devstack tests disabled")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	redisAddr := net.JoinHostPort(os.Getenv("REDIS_HOST"), os.Getenv("REDIS_PORT"))
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutil.AssertNoError(t, err, "wait for orchestrator to be ready")
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, redisAddr, "worker_cli", queue); err != nil {
		testutil.AssertNoError(t, err, "register test worker")
	}
	if err := waitForWorkers(addr, "worker_cli"); err != nil {
		testutil.AssertNoError(t, err, "wait for worker to be registered")
	}
	if err := waitForQueueGroup(redisAddr, queue, "wrk-cli", 10*time.Second); err != nil {
		testutil.AssertNoError(t, err, "wait for queue group to be ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Round Trip Test")
	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(redisAddr, queue, "", "ok", 10*time.Second)
	}()

	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "prompt", "hi")
	cmd.Env = os.Environ()
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "execute fluxibri prompt command, output: %s", string(out))

	if err := <-done; err != nil {
		testutil.AssertNoError(t, err, "complete job processing")
	}
	testutil.AssertTrue(t, bytes.Contains(out, []byte("ok")), "command output should contain 'ok', got: %s", string(out))
	logger.Success("Devstack round trip test completed successfully")
	logger.SectionEnd("Execute Round Trip Test")
}
