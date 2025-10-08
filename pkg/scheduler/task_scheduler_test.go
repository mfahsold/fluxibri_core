// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	promTestutil "github.com/prometheus/client_golang/prometheus/testutil"
)

func TestPriorityScheduler(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Priority Scheduler")
	ps := NewPriorityScheduler("test")
	ch := make(chan int, 2)
	ps.Schedule(Task{Name: "low", Action: func() error { ch <- 1; return nil }}, 2)
	ps.Schedule(Task{Name: "high", Action: func() error { ch <- 2; return nil }}, 1)
	logger.Metric("tasks_scheduled", 2, "count")
	testutil.TableRow(t, "Task Priorities", map[string]interface{}{
		"low_priority":  2,
		"high_priority": 1,
	})
	logger.SectionEnd("Setup Priority Scheduler")

	logger.SectionStart("Execute Tasks")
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
			break collect
		}
	}
	testutil.AssertEqual(t, len(got), 2, "should collect exactly 2 task results")
	logger.Metric("tasks_completed", len(got), "count")
	logger.SectionEnd("Execute Tasks")

	logger.SectionStart("Validate Execution Order")
	testutil.AssertEqual(t, got[0], 2, "first task should be high priority (value 2)")
	testutil.AssertEqual(t, got[1], 1, "second task should be low priority (value 1)")
	logger.Success("Tasks executed in priority order: high (2) then low (1)")
	logger.SectionEnd("Validate Execution Order")

	logger.SectionStart("Verify Prometheus Metrics")
	m := promTestutil.ToFloat64(metrics.TasksScheduled.WithLabelValues("test"))
	testutil.AssertEqual(t, m, 2.0, "tasks scheduled metric")
	logger.Metric("prometheus_tasks_scheduled", m, "count")
	logger.Success("Prometheus metrics correctly recorded")
	logger.SectionEnd("Verify Prometheus Metrics")
}
