package stack

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing unsupported mode creation")
	_, err := New(ModeKubernetes)
	testutil.AssertTrue(t, errors.Is(err, ErrUnsupportedMode), "expected ErrUnsupportedMode")
	logger.Success("Unsupported mode correctly rejected")
}

func TestControllerStartStopStatusLogsCompose(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Controller with Stub Backend")
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	testutil.AssertNoError(t, err, "create controller")
	logger.Metric("controller_mode", "compose", "string")
	logger.SectionEnd("Setup Controller with Stub Backend")

	logger.SectionStart("Test Start Operation")
	err = ctrl.Start(context.Background(), StartOptions{})
	testutil.AssertNoError(t, err, "start controller")
	testutil.AssertTrue(t, backend.startCalled, "backend start called")
	logger.Success("Controller started successfully")
	logger.SectionEnd("Test Start Operation")

	logger.SectionStart("Test Stop Operation")
	err = ctrl.Stop(context.Background())
	if !errors.Is(err, ErrNotImplemented) {
		testutil.AssertNoError(t, err, "stop controller")
	}
	testutil.AssertTrue(t, backend.stopCalled, "backend stop called")
	logger.Success("Controller stopped successfully")
	logger.SectionEnd("Test Stop Operation")

	logger.SectionStart("Test Status Operation")
	backend.statusResp = &StackStatus{Mode: ModeCompose, Total: 1, Healthy: 1}
	status, err := ctrl.Status(context.Background())
	testutil.AssertNoError(t, err, "get status")
	testutil.AssertTrue(t, backend.statusCalled, "backend status called")
	testutil.AssertEqual(t, 1, status.Healthy, "healthy services count")
	logger.Metric("healthy_services", status.Healthy, "count")
	logger.Metric("total_services", status.Total, "count")
	logger.Success("Status retrieved successfully")
	logger.SectionEnd("Test Status Operation")

	logger.SectionStart("Test Logs Operation")
	logs, cancel, err := ctrl.Logs(context.Background(), "orchestrator", true)
	defer cancel()
	if backend.logsErr != nil {
		testutil.AssertTrue(t, errors.Is(err, backend.logsErr), "expected logs error")
	} else {
		testutil.AssertNoError(t, err, "get logs")
	}
	testutil.AssertTrue(t, backend.logsCalled, "backend logs called")
	testutil.AssertNotNil(t, logs, "logs channel returned")
	logger.Success("Logs operation completed successfully")
	logger.SectionEnd("Test Logs Operation")
}

func TestControllerRestart(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Controller for Restart")
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	testutil.AssertNoError(t, err, "create controller")
	logger.SectionEnd("Setup Controller for Restart")

	logger.SectionStart("Execute Restart Operation")
	err = ctrl.Restart(context.Background(), StartOptions{})
	testutil.AssertNoError(t, err, "restart controller")
	testutil.AssertTrue(t, backend.stopCalled, "backend stop called during restart")
	testutil.AssertTrue(t, backend.startCalled, "backend start called during restart")
	logger.Success("Controller restarted successfully")
	logger.SectionEnd("Execute Restart Operation")
}

func TestControllerModeMismatch(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Controller with Mode Mismatch")
	backend := &stubBackend{}
	ctrl, err := New(ModeCompose, WithComposeBackend(backend))
	testutil.AssertNoError(t, err, "create controller")
	logger.SectionEnd("Setup Controller with Mode Mismatch")

	logger.SectionStart("Test Mode Mismatch Error")
	err = ctrl.Start(context.Background(), StartOptions{Mode: ModeBareMetal})
	testutil.AssertTrue(t, errors.Is(err, ErrModeMismatch), "expected ErrModeMismatch")
	logger.Success("Mode mismatch correctly detected")
	logger.SectionEnd("Test Mode Mismatch Error")
}

func TestStackStatusValues(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Create Stack Status")
	status := StackStatus{
		Services: []ServiceStatus{{Name: "orchestrator", Status: "running", Uptime: time.Minute}},
		Mode:     ModeCompose,
		Healthy:  1,
		Total:    1,
	}
	logger.Metric("services_count", len(status.Services), "count")
	logger.Metric("healthy_count", status.Healthy, "count")
	logger.Metric("total_count", status.Total, "count")
	logger.SectionEnd("Create Stack Status")

	logger.SectionStart("Validate Status Values")
	testutil.AssertEqual(t, "orchestrator", status.Services[0].Name, "service name")
	testutil.AssertEqual(t, "running", status.Services[0].Status, "service status")
	testutil.AssertEqual(t, time.Minute, status.Services[0].Uptime, "service uptime")
	logger.Success("Stack status values validated")
	logger.SectionEnd("Validate Status Values")
}
