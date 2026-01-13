// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/redis/go-redis/v9"
)

func TestSmokeStartupShutdown(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	if err := exec.Command(testhelpers.EnsureTool(t, "docker"), "info").Run(); err != nil {
		t.Skip("docker daemon not running")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })

	suite := NewIntegrationTestSuite(t)
	defer func() {
		if err := suite.Teardown(); err != nil {
			t.Logf("suite teardown: %v", err)
		}
	}()

	suite.Env.Setenv("MICRO_MODEL_PATH", "dummy")
	suite.Env.Setenv("PROM_PORT", "0")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	suite.WaitForServices(t)
	suite.RegisterTestWorker(t, "worker_micro", config.JobQueueMicro())
	if err := waitForWorkers(suite.OrchAddr, "worker_micro"); err != nil {
		testutil.AssertNoError(t, err, "worker not registered")
	}
	if err := waitForQueueGroup(suite.RedisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		testutil.AssertNoError(t, err, "queue group not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Test Request")
	client := suite.GetOrchestratorClient(t)

	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(suite.RedisAddr, config.JobQueueMicro(), "wrk-micro", "ok", 10*time.Second)
	}()
	ctxCall, cancelCall := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelCall()
	resp, err := client.Generate(ctxCall, NewQueryBuilder().WithPrompt("hi").Build())
	if err != nil {
		logQueueDepths(t, suite.RedisAddr, "jobs.micro", "jobs.small")
		if perr := <-done; perr != nil {
			t.Logf("complete job error: %v", perr)
		}
		testutil.AssertNoError(t, err, "generate request")
	}
	if perr := <-done; perr != nil {
		testutil.AssertNoError(t, perr, "complete job")
	}
	testutil.AssertEqual(t, "ok", resp.GetOutputText(), "response output text")
	logger.Success("Smoke startup test completed successfully")
	logger.SectionEnd("Execute Test Request")
}

func logQueueDepths(t *testing.T, redisAddr string, queues ...string) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, q := range queues {
		if q == "" {
			continue
		}
		n, err := rdb.XLen(ctx, q).Result()
		if err != nil {
			t.Logf("queue %s len error: %v", q, err)
			continue
		}
		t.Logf("queue %s len=%d", q, n)
		if groups, err := rdb.XInfoGroups(ctx, q).Result(); err == nil {
			for _, g := range groups {
				t.Logf("queue %s group=%s pending=%d consumers=%d", q, g.Name, g.Pending, g.Consumers)
			}
		}
		if msgs, err := rdb.XRange(ctx, q, "-", "+").Result(); err == nil && len(msgs) > 0 {
			if data, ok := msgs[0].Values["data"].(string); ok {
				t.Logf("queue %s first-msg=%s", q, data)
			}
		}
	}
}
