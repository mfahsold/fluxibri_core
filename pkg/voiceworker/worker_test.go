// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voiceworker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type testPipeline struct {
	result voice.Result
	err    error
	calls  int
}

func (p *testPipeline) Process(ctx context.Context, job voice.Job) (voice.Result, error) {
	p.calls++
	return p.result, p.err
}

func TestRunProcessesJob(t *testing.T) {
	testutil.SkipIfProfile(t, "pure")
	testhelpers.LoadConfig(t)
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Redis")
	mr := miniredis.RunT(t)
	defer mr.Close()
	hostPort := strings.Split(mr.Addr(), ":")

	t.Setenv("REDIS_HOST", hostPort[0])
	t.Setenv("REDIS_PORT", hostPort[1])
	t.Setenv("VOICE_QUEUE", "jobs.voice")
	t.Setenv("VOICE_CONSUMER", "voice-test")

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() {
		_ = rdb.Close()
	}()
	logger.SectionEnd("Setup Redis")

	logger.SectionStart("Initialize Pipeline")
	pipe := &testPipeline{result: voice.Result{Transcript: "hello world"}}
	logger.SectionEnd("Initialize Pipeline")

	logger.SectionStart("Start Worker")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ready := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		err := Run(ctx, Options{
			Name:         "worker_voice",
			QueueEnv:     "VOICE_QUEUE",
			DefaultQueue: "jobs.voice",
			PipelineFactory: func() (Pipeline, error) {
				return pipe, nil
			},
		}, ready)
		done <- err
	}()

	select {
	case <-ready:
		logger.Success("Worker became ready")
	case <-time.After(time.Second):
		testutil.AssertTrue(t, false, "worker became ready within timeout")
	}
	logger.SectionEnd("Start Worker")

	logger.SectionStart("Submit Job")
	job := voice.Job{JobID: "voice-1", AudioPath: "sample.wav"}
	payload, _ := json.Marshal(job)
	msgID, err := rdb.XAdd(context.Background(), &redis.XAddArgs{
		Stream: "jobs.voice",
		Values: map[string]any{"data": string(payload)},
	}).Result()
	testutil.AssertNoError(t, err, "XAdd job to stream")
	testutil.AssertTrue(t, msgID != "", "XAdd returned valid message ID")
	logger.SectionEnd("Submit Job")

	logger.SectionStart("Wait for Result")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n, err := rdb.LLen(context.Background(), "result:voice-1").Result()
		if err == nil && n > 0 {
			cancel()
			err := <-done
			testutil.AssertTrue(t, err == context.Canceled || err == nil, "worker finished cleanly")

			res, err := rdb.LPop(context.Background(), "result:voice-1").Result()
			testutil.AssertNoError(t, err, "LPop result")

			var out map[string]any
			testutil.AssertNoError(t, json.Unmarshal([]byte(res), &out), "result is valid JSON")

			testutil.AssertEqual(t, "hello world", out["output"], "transcript output")
			testutil.AssertEqual(t, 1, pipe.calls, "pipeline call count")

			logger.Success("Job processed successfully")
			logger.SectionEnd("Wait for Result")
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != context.Canceled && err != nil {
		testutil.AssertNoError(t, err, "worker finished without error")
	}
	testutil.AssertTrue(t, false, "result received within timeout (pipeline calls=%d)", pipe.calls)
}
