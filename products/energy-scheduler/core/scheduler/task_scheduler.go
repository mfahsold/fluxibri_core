
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"container/heap"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"
)

// Task represents a unit of work executed by the scheduler.
type Task struct {
	Name   string
	Action func() error
}

// Scheduler interface defines a simple priority scheduler.
type Scheduler interface {
	Schedule(task Task, priority int) error
	Run()
	Stop()
}

type scheduledTask struct {
	task     Task
	priority int
	index    int
}

type priorityQueue []*scheduledTask

func (pq priorityQueue) Len() int { return len(pq) }

func (pq priorityQueue) Less(i, j int) bool {
	return pq[i].priority < pq[j].priority
}

func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *priorityQueue) Push(x any) {
	n := len(*pq)
	item := x.(*scheduledTask)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *priorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[0 : n-1]
	return item
}

// PriorityScheduler executes tasks by priority.
type PriorityScheduler struct {
	mu     sync.Mutex
	cond   *sync.Cond
	pq     priorityQueue
	stopCh chan struct{}
	wg     sync.WaitGroup
	name   string
}

// NewPriorityScheduler returns a ready scheduler.
func NewPriorityScheduler(name string) *PriorityScheduler {
	ps := &PriorityScheduler{stopCh: make(chan struct{}), name: name}
	ps.cond = sync.NewCond(&ps.mu)
	return ps
}

// Schedule queues a task with the given priority.
func (ps *PriorityScheduler) Schedule(t Task, p int) error {
	ps.mu.Lock()
	heap.Push(&ps.pq, &scheduledTask{task: t, priority: p})
	ps.mu.Unlock()
	metrics.TasksScheduled.WithLabelValues(ps.name).Inc()
	ps.cond.Signal()
	return nil
}

// Run executes tasks until Stop is called.
func (ps *PriorityScheduler) Run() {
	ps.wg.Add(1)
	go ps.loop()
}

func (ps *PriorityScheduler) loop() {
	defer ps.wg.Done()
	for {
		ps.mu.Lock()
		for ps.pq.Len() == 0 {
			ps.cond.Wait()
			select {
			case <-ps.stopCh:
				ps.mu.Unlock()
				return
			default:
			}
		}
		st := heap.Pop(&ps.pq).(*scheduledTask)
		ps.mu.Unlock()

		logging.Logger.Sugar().Debugf("running task %s", st.task.Name)
		timer := prometheus.NewTimer(metrics.TaskDuration.WithLabelValues(ps.name))
		if err := st.task.Action(); err != nil {
			logging.Logger.Sugar().Errorf("task %s failed: %v", st.task.Name, err)
		}
		timer.ObserveDuration()
	}
}

// Stop signals the loop to exit and waits for completion.
func (ps *PriorityScheduler) Stop() {
	close(ps.stopCh)
	ps.cond.Broadcast()
	ps.wg.Wait()
}
