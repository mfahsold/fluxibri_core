package main

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"

	llama "github.com/go-skynet/go-llama.cpp"
	"github.com/mfahsold/llm_local/pkg/simpleworker"
)

func TestCheckModelPathEmpty(t *testing.T) {
	called := false
	simpleworker.Fatalf = func(string, ...interface{}) { called = true }
	defer func() { simpleworker.Fatalf = log.Fatalf }()
	opt := simpleworker.Options{Name: "worker_small", ModelEnv: "BAD_ENV"}
	_ = simpleworker.Run(context.Background(), opt)
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	os.Setenv("SMALL_MODEL_PATH", "dummy")
	simpleworker.LlamaNew = func(string, ...llama.ModelOption) (*llama.LLama, error) { return &llama.LLama{}, nil }
	defer func() { simpleworker.LlamaNew = llama.New }()
	opt := simpleworker.Options{
		Name:         "worker_small",
		ModelEnv:     "SMALL_MODEL_PATH",
		QueueEnv:     "JOB_QUEUE_SMALL",
		DefaultQueue: "jobs.small",
	}
	if err := simpleworker.Run(ctx, opt); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}
