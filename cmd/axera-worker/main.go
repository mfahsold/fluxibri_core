package main

import (
	"context"
	"fmt"
	"net"
	"os/signal"
	"syscall"

	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	worker "github.com/mfahsold/fluxibri_core/pkg/simpleworker"
)

// axeraWorker implements the worker.Worker interface
type axeraWorker struct {
	worker.UnimplementedWorkerServer
	pm *processManager
}

// Process handles the inference request
func (w *axeraWorker) Process(ctx context.Context, req *worker.InferenceRequest) (*worker.InferenceResult, error) {
	logging.Infof("Received inference request for model: %s", req.Model)
	// This is a placeholder. The actual implementation will call the axera-npu process.
	return &worker.InferenceResult{
		Response: "Hello from axera-worker",
	}, nil
}

func main() {
	if err := run(); err != nil {
		logging.Fatalf("Failed to run axera-worker: %v", err)
	}
}

func run() error {
	config.Init()
	logging.Init(viper.GetString("LOG_LEVEL"))
	logging.Infof("Starting axera-worker")

	// Setup signal handling for graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Initialize the process manager
	pm, err := newProcessManager(ctx, "axera-npu-binary", "--model", "some-model")
	if err != nil {
		return fmt.Errorf("could not create process manager: %w", err)
	}
	go func() {
		if err := pm.run(); err != nil {
			logging.Errorf("axera-npu process failed: %v", err)
			stop() // Trigger shutdown if the process fails
		}
	}()

	// Start the gRPC server
	port := viper.GetInt("AXERA_WORKER_PORT")
	if port == 0 {
		port = 9002 // default port
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	s := grpc.NewServer()
	worker.RegisterWorkerServer(s, &axeraWorker{pm: pm})
	reflection.Register(s)

	// Register health check service
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(s, healthServer)
	healthServer.SetServingStatus("axera-worker", grpc_health_v1.HealthCheckResponse_SERVING)

	go func() {
		logging.Infof("gRPC server listening on :%d", port)
		if err := s.Serve(lis); err != nil {
			logging.Fatalf("Failed to serve: %v", err)
		}
	}()

	// Wait for shutdown signal
	<-ctx.Done()

	logging.Infof("Shutting down gRPC server...")
	s.GracefulStop()
	logging.Infof("gRPC server stopped.")

	return nil
}
