// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestWaitForRedisTimeout(t *testing.T) {
	oldDocker := dockerCommand
	defer func() { dockerCommand = oldDocker }()

	dockerCommand = func(ctx context.Context, args ...string) *exec.Cmd {
		return exec.Command("bash", "-c", "echo starting")
	}
	start := time.Now()
	if err := waitForRedis(context.Background(), "redis-stack", time.Second, 200*time.Millisecond); err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) < time.Second {
		t.Fatalf("returned too soon: %v", time.Since(start))
	}
}

func TestWaitForRedisSuccess(t *testing.T) {
	oldDocker := dockerCommand
	defer func() { dockerCommand = oldDocker }()
	calls := 0
	dockerCommand = func(ctx context.Context, args ...string) *exec.Cmd {
		calls++
		if calls >= 3 {
			return exec.Command("bash", "-c", "echo healthy")
		}
		return exec.Command("bash", "-c", "echo starting")
	}
	if err := waitForRedis(context.Background(), "redis-stack", 2*time.Second, 100*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls < 3 {
		t.Fatalf("expected >=3 calls, got %d", calls)
	}
}
