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
)

func TestSmokeDevstackRoundTrip(t *testing.T) {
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

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, "worker_cli", queue); err != nil {
		t.Fatalf("register worker: %v", err)
	}
	if err := waitForWorkers(addr, "worker_cli"); err != nil {
		t.Fatalf("worker not registered: %v", err)
	}
	if err := waitForQueueGroup(queue, "wrk-cli", 10*time.Second); err != nil {
		t.Fatalf("queue group not ready: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(queue, "", "ok", 10*time.Second)
	}()

	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "prompt", "hi")
	cmd.Env = os.Environ()
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		<-done
		t.Fatalf("prompt: %v\n%s", err, out)
	}
	if err := <-done; err != nil {
		t.Fatalf("complete job: %v", err)
	}
	if !bytes.Contains(out, []byte("ok")) {
		t.Fatalf("unexpected output: %s", out)
	}
}
