// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo

package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"testing"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	viper "github.com/spf13/viper"
)

func TestCheckModelPathEmpty(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	called := false
	simpleworker.Fatalf = func(string, ...interface{}) { called = true }
	defer func() { simpleworker.Fatalf = log.Fatalf }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opt := simpleworker.Options{Name: "worker_micro", ModelEnv: "BAD_ENV"}
	_ = simpleworker.Run(ctx, opt, nil) // expects Fatalf
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

type stubService struct{}

func (stubService) Generate(context.Context, string, llmservice.GenerateOptions, func(string) bool) error {
	return nil
}
func (stubService) Embed(string) ([]float64, error)          { return nil, nil }
func (stubService) Close() error                             { return nil }
func (stubService) GetLastMetrics() *llmservice.TokenMetrics { return nil }

func init() {
	viper.AutomaticEnv()
	if os.Getenv("MICRO_MODEL_PATH") == "" {
		_ = os.Setenv("MICRO_MODEL_PATH", "dummy")
	}
	if os.Getenv("NO_DOTENV") == "" {
		_ = os.Setenv("NO_DOTENV", "1")
	}
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Setenv("PROM_PORT", "0")
	os.Setenv("MICRO_MODEL_PATH", "dummy")
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()
	opt := simpleworker.Options{
		Name:         "worker_micro",
		ModelEnv:     "MICRO_MODEL_PATH",
		AltModelEnv:  "",
		QueueEnv:     "JOB_QUEUE_MICRO",
		DefaultQueue: "jobs.micro",
	}
	if err := simpleworker.Run(ctx, opt, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}

func TestRunERequiresTLS(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("NO_DOTENV", "1")
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_micro"}
	err := RunE()
	if err == nil {
		t.Fatal("expected tls error")
	}
}
