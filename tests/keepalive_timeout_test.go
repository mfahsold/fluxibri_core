//go:build smoke

package tests

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/simpleworker"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// TestKeepaliveTimeout verifies that connections drop after the ping timeout.
func TestSmokeKeepaliveTimeout(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer func() {
		if cleanup != nil {
			cleanup()
		}
	}()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("GRPC_KEEPALIVE_TIME_SEC", "1")
	t.Setenv("GRPC_KEEPALIVE_TIMEOUT_SEC", "1")

	t.Setenv("NO_DOTENV", "1")
	config.Load()

	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go func() {
		opt := simpleworker.Options{
			Name:         "worker_keepalive",
			ModelEnv:     "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_MICRO",
			DefaultQueue: "jobs.micro",
		}
		if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.Dial(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: time.Second, Timeout: time.Second, PermitWithoutStream: true}))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// wait for connection to become ready
	ctxReady, cancelReady := context.WithTimeout(context.Background(), 5*time.Second)
	for conn.GetState() != connectivity.Ready {
		if !conn.WaitForStateChange(ctxReady, conn.GetState()) {
			cancelReady()
			t.Fatalf("connection not ready: %v", ctxReady.Err())
		}
	}
	cancelReady()

	// stop orchestrator without waiting for graceful close
	cleanup()
	cleanup = nil

	ctxChange, cancelChange := context.WithTimeout(context.Background(), 3*time.Second)
	if !conn.WaitForStateChange(ctxChange, connectivity.Ready) {
		cancelChange()
		t.Fatalf("connection state unchanged: %v", conn.GetState())
	}
	cancelChange()
	st := conn.GetState()
	if st != connectivity.TransientFailure && st != connectivity.Shutdown {
		t.Fatalf("unexpected state %v", st)
	}
}
