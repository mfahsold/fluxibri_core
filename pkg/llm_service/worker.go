package llm_service

import "strings"

type workRequest struct {
	prompt string
	done   chan string
}

type Worker struct {
	svc    Service
	reqCh  chan workRequest
	quitCh chan struct{}
	done   chan struct{}
}

func NewWorker(svc Service) *Worker {
	return &Worker{
		svc:    svc,
		reqCh:  make(chan workRequest),
		quitCh: make(chan struct{}),
		done:   make(chan struct{}),
	}
}

func (w *Worker) Start() {
	go func() {
		defer close(w.done)
		for {
			select {
			case r := <-w.reqCh:
				var sb strings.Builder
				_ = w.svc.Generate(r.prompt, 0, func(tok string) bool {
					sb.WriteString(tok)
					return true
				})
				r.done <- sb.String()
			case <-w.quitCh:
				return
			}
		}
	}()
}

func (w *Worker) Stop() {
	close(w.quitCh)
}

// Wait blocks until the worker goroutine exits.
func (w *Worker) Wait() {
	<-w.done
}

func (w *Worker) Submit(prompt string) string {
	ch := make(chan string, 1)
	w.reqCh <- workRequest{prompt: prompt, done: ch}
	return <-ch
}
