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
	var order []int
	ps.Schedule(Task{Name: "low", Action: func() error { order = append(order, 1); return nil }}, 2)
	ps.Schedule(Task{Name: "high", Action: func() error { order = append(order, 2); return nil }}, 1)
	ps.Run()
	defer ps.Stop()

	// give some time for execution
	time.Sleep(20 * time.Millisecond)

	if len(order) != 2 || order[0] != 2 || order[1] != 1 {
		t.Fatalf("unexpected execution order %v", order)
	}

	m := testutil.ToFloat64(metrics.TasksScheduled.WithLabelValues("test"))
	if m != 2 {
		t.Fatalf("expected metric 2, got %v", m)
	}
}
