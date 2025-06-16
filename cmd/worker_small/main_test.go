package main

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"

	llama "github.com/go-skynet/go-llama.cpp"
)

func TestCheckModelPathEmpty(t *testing.T) {
	called := false
	fatalf = func(format string, args ...interface{}) {
		called = true
	}
	defer func() { fatalf = log.Fatalf }()
	checkModelPath("")
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	os.Setenv("SMALL_MODEL_PATH", "dummy")
	llamaNew = func(string, ...llama.ModelOption) (*llama.LLama, error) {
		return &llama.LLama{}, nil
	}
	defer func() { llamaNew = llama.New }()
	if err := run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}
