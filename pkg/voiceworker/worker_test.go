package voiceworker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/llm_local/pkg/voice"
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

	pipe := &testPipeline{result: voice.Result{Transcript: "hello world"}}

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
	case <-time.After(time.Second):
		t.Fatal("worker did not become ready")
	}

	job := voice.Job{JobID: "voice-1", AudioPath: "sample.wav"}
	payload, _ := json.Marshal(job)
	if err := rdb.XAdd(context.Background(), &redis.XAddArgs{
		Stream: "jobs.voice",
		Values: map[string]any{"data": string(payload)},
	}).Err(); err != nil {
		t.Fatalf("XAdd: %v", err)
	}
	var (
		msgs []redis.XMessage
		err  error
	)
	deadlineProbe := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadlineProbe) {
		msgs, err = rdb.XRange(context.Background(), "jobs.voice", "-", "+").Result()
		if err == nil && len(msgs) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("XRange: %v", err)
	}
	if len(msgs) == 0 {
		t.Fatal("expected at least one stream entry after XAdd")
	}
	if _, ok := msgs[0].Values["data"].(string); !ok {
		t.Fatalf("unexpected type %T for stream data", msgs[0].Values["data"])
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n, err := rdb.LLen(context.Background(), "result:voice-1").Result()
		if err == nil && n > 0 {
			cancel()
			err := <-done
			if err != context.Canceled && err != nil {
				t.Fatalf("Run finished with error: %v", err)
			}
			res, err := rdb.LPop(context.Background(), "result:voice-1").Result()
			if err != nil {
				t.Fatalf("LPop: %v", err)
			}
			var out map[string]any
			if json.Unmarshal([]byte(res), &out) != nil {
				t.Fatalf("invalid JSON in result: %s", res)
			}
			if out["output"] != "hello world" {
				t.Fatalf("unexpected output %v", out)
			}
			if pipe.calls != 1 {
				t.Fatalf("expected pipeline to be called once, got %d", pipe.calls)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != context.Canceled && err != nil {
		t.Fatalf("Run finished with error: %v", err)
	}
	t.Fatalf("timed out waiting for result (pipeline calls=%d)", pipe.calls)
}
