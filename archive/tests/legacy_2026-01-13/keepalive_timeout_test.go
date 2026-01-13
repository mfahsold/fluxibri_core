// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	testutils "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// TestKeepaliveTimeout verifies that connections drop after the ping timeout.
func TestSmokeKeepaliveTimeout(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Test Setup")
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer func() {
		if cleanup != nil {
			cleanup()
		}
	}()

	host, port, _ := net.SplitHostPort(addr)
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("GRPC_KEEPALIVE_TIME_SEC", "1")
	t.Setenv("GRPC_KEEPALIVE_TIMEOUT_SEC", "1")
	redisAddr := testutils.RedisAddrFromEnv()

	t.Setenv("NO_DOTENV", "1")
	config.Load()
	logger.SectionEnd("Test Setup")

	logger.SectionStart("Service Startup")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutil.AssertNoError(t, err, "wait for orchestrator to be ready")
	}
	if err := ensureTestWorker(addr, redisAddr, "worker_keepalive", config.JobQueueMicro()); err != nil {
		testutil.AssertNoError(t, err, "register test worker")
	}
	if err := waitForWorkers(addr, "worker_keepalive"); err != nil {
		testutil.AssertNoError(t, err, "wait for worker to be registered")
	}
	logger.SectionEnd("Service Startup")

	logger.SectionStart("Connection Establishment")
	conn, err := grpc.Dial(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: time.Second, Timeout: time.Second, PermitWithoutStream: true}))
	if err != nil {
		testutil.AssertNoError(t, err, "establish gRPC connection to orchestrator")
	}
	defer conn.Close()

	ctxReady, cancelReady := context.WithTimeout(context.Background(), 5*time.Second)
	for conn.GetState() != connectivity.Ready {
		if !conn.WaitForStateChange(ctxReady, conn.GetState()) {
			cancelReady()
			testutil.AssertNoError(t, ctxReady.Err(), "wait for connection to become ready")
		}
	}
	cancelReady()
	logger.SectionEnd("Connection Establishment")

	logger.SectionStart("Keepalive Timeout Test")
	cleanup()
	cleanup = nil

	ctxChange, cancelChange := context.WithTimeout(context.Background(), 3*time.Second)
	if !conn.WaitForStateChange(ctxChange, connectivity.Ready) {
		cancelChange()
		testutil.AssertNoError(t, fmt.Errorf("connection state unchanged: %v", conn.GetState()), "wait for connection state change after cleanup")
	}
	cancelChange()
	st := conn.GetState()
	testutil.AssertTrue(t, st == connectivity.TransientFailure || st == connectivity.Shutdown || st == connectivity.Idle, "connection should be in failed state after keepalive timeout, got: %v", st)
	logger.Success("Keepalive timeout test completed successfully")
	logger.SectionEnd("Keepalive Timeout Test")
}
