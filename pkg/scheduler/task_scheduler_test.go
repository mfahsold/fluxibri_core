// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestPriorityScheduler(t *testing.T) {
    ps := NewPriorityScheduler("test")
    ch := make(chan int, 2)
    ps.Schedule(Task{Name: "low", Action: func() error { ch <- 1; return nil }}, 2)
    ps.Schedule(Task{Name: "high", Action: func() error { ch <- 2; return nil }}, 1)
    ps.Run()
    defer ps.Stop()

    // collect results with a short timeout to avoid races
    got := make([]int, 0, 2)
    deadline := time.After(200 * time.Millisecond)
collect:
    for len(got) < 2 {
        select {
        case v := <-ch:
            got = append(got, v)
        case <-deadline:
            t.Fatalf("timeout waiting for scheduled tasks, got %v", got)
            break collect
        }
    }
    if got[0] != 2 || got[1] != 1 {
        t.Fatalf("unexpected execution order %v", got)
    }

	m := testutil.ToFloat64(metrics.TasksScheduled.WithLabelValues("test"))
	if m != 2 {
		t.Fatalf("expected metric 2, got %v", m)
	}
}
