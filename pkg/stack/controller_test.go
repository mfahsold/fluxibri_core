package stack

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubBackend struct {
	startCalled  bool
	stopCalled   bool
	statusCalled bool
	logsCalled   bool
	startErr     error
	stopErr      error
	statusErr    error
	logsErr      error
	statusResp   *StackStatus
	logsChannel  chan string
}

func (s *stubBackend) Start(ctx context.Context, opts StartOptions) error {
	s.startCalled = true
	return s.startErr
}

func (s *stubBackend) Stop(ctx context.Context) error {
	s.stopCalled = true
	return s.stopErr
}

func (s *stubBackend) Status(ctx context.Context) (*StackStatus, error) {
	s.statusCalled = true
	if s.statusErr != nil {
		return nil, s.statusErr
	}
	if s.statusResp != nil {
		return s.statusResp, nil
	}
	return &StackStatus{Mode: ModeCompose}, nil
}

func (s *stubBackend) Logs(ctx context.Context, service string, follow bool) (<-chan string, func(), error) {
	s.logsCalled = true
	if s.logsErr != nil {
		return nil, func() {}, s.logsErr
	}
	ch := s.logsChannel
	if ch == nil {
		ch = make(chan string)
		close(ch)
	}
	return ch, func() {}, nil
}

func TestNewControllerUnsupportedMode(t *testing.T) {
	if _, err := New(ModeKubernetes); !errors.Is(err, ErrUnsupportedMode) {
		t.Fatalf("expected ErrUnsupportedMode, got %v", err)
	}
}

func TestControllerStartStopStatusLogsCompose(t *testing.T) {
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	if err := ctrl.Start(context.Background(), StartOptions{}); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if !backend.startCalled {
		t.Fatalf("compose backend start not called")
	}

	if err := ctrl.Stop(context.Background()); !errors.Is(err, ErrNotImplemented) {
		// Stop currently propagates backend error; ensure stub invoked.
		if err != nil {
			t.Fatalf("Stop returned unexpected error: %v", err)
		}
	}
	if !backend.stopCalled {
		t.Fatalf("compose backend stop not called")
	}

	backend.statusResp = &StackStatus{Mode: ModeCompose, Total: 1, Healthy: 1}
	status, err := ctrl.Status(context.Background())
	if err != nil {
		t.Fatalf("Status returned error: %v", err)
	}
	if !backend.statusCalled {
		t.Fatalf("compose backend status not called")
	}
	if status.Healthy != 1 {
		t.Fatalf("expected healthy=1, got %d", status.Healthy)
	}

	logs, cancel, err := ctrl.Logs(context.Background(), "orchestrator", true)
	defer cancel()
	if backend.logsErr != nil && !errors.Is(err, backend.logsErr) {
		t.Fatalf("expected logs error, got %v", err)
	}
	if !backend.logsCalled {
		t.Fatalf("compose backend logs not called")
	}
	if logs == nil {
		t.Fatalf("expected logs channel")
	}
}

func TestControllerRestart(t *testing.T) {
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if err := ctrl.Restart(context.Background(), StartOptions{}); err != nil {
		t.Fatalf("Restart returned error: %v", err)
	}
	if !backend.stopCalled || !backend.startCalled {
		t.Fatalf("restart did not call stop and start")
	}
}

func TestControllerModeMismatch(t *testing.T) {
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	err = ctrl.Start(context.Background(), StartOptions{Mode: ModeBareMetal})
	if !errors.Is(err, ErrModeMismatch) {
		t.Fatalf("expected ErrModeMismatch, got %v", err)
	}
}

func TestStackStatusValues(t *testing.T) {
	status := StackStatus{
		Services: []ServiceStatus{{Name: "orchestrator", Status: "running", Uptime: time.Minute}},
		Mode:     ModeCompose,
		Healthy:  1,
		Total:    1,
	}
	if status.Services[0].Name != "orchestrator" {
		t.Fatalf("unexpected service name %q", status.Services[0].Name)
	}
}
