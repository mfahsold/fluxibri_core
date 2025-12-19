// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"strings"
)

type workRequest struct {
	prompt string
	done   chan string
}

type Worker struct {
	svc     Service
	reqCh   chan workRequest
	quitCh  chan struct{}
	done    chan struct{}
	readyCh chan struct{}
	started bool
}

func NewWorker(svc Service) *Worker {
	return &Worker{
		svc:     svc,
		reqCh:   make(chan workRequest),
		quitCh:  make(chan struct{}),
		done:    make(chan struct{}),
		readyCh: make(chan struct{}),
		started: false,
	}
}

func (w *Worker) Start() {
	if w.started {
		return
	}
	w.started = true
	go func() {
		defer close(w.done)
		close(w.readyCh)
		for {
			select {
			case r := <-w.reqCh:
				var sb strings.Builder
				_ = w.svc.Generate(context.Background(), r.prompt, GenerateOptions{}, func(tok string) bool {
					sb.WriteString(tok)
					return true
				})
				r.done <- sb.String()
			case <-w.quitCh:
				return
			}
		}
	}()
	<-w.readyCh
}

func (w *Worker) Stop() {
	select {
	case <-w.quitCh:
		// already closed
	default:
		close(w.quitCh)
	}
	w.Wait()
}

// Wait blocks until the worker goroutine exits.
func (w *Worker) Wait() {
	if !w.started {
		return
	}
	<-w.done
}

func (w *Worker) Submit(prompt string) string {
	ch := make(chan string, 1)
	w.reqCh <- workRequest{prompt: prompt, done: ch}
	return <-ch
}
