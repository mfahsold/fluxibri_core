package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

// axeraWorker implements the worker.Worker interface
type axeraWorker struct {
	orchestratorpb.UnimplementedWorkerServer
	pm *processManager
}

// Process handles the inference request
func (w *axeraWorker) Process(ctx context.Context, req *orchestratorpb.InferenceRequest) (*orchestratorpb.InferenceResult, error) {
	logging.Infof("Received inference request for model: %s, prompt length: %d", req.Model, len(req.Prompt))

	// Create NPU request from gRPC request
	npuReq := &NPURequest{
		Model:  req.Model,
		Prompt: req.Prompt,
	}

	// Send request to the NPU process
	npuRes, err := w.pm.SendRequest(ctx, npuReq)
	if err != nil {
		logging.Errorf("NPU process communication failed: %v", err)
		return nil, fmt.Errorf("NPU process failed: %w", err)
	}

	// Check for error in NPU response
	if npuRes.Error != "" {
		logging.Errorf("NPU returned error: %s", npuRes.Error)
		return nil, fmt.Errorf("NPU error: %s", npuRes.Error)
	}

	// Decode hex-encoded response
	responseBytes, err := hex.DecodeString(npuRes.OutputData)
	if err != nil {
		logging.Errorf("Failed to decode NPU response: %v", err)
		return nil, fmt.Errorf("failed to decode NPU response: %w", err)
	}

	responseText := string(responseBytes)
	logging.Infof("NPU inference complete: %d chars generated", len(responseText))

	// Return the response from the NPU process
	return &orchestratorpb.InferenceResult{
		Content: responseText,
	}, nil
}

func main() {
	if err := run(); err != nil {
		logging.Fatalf("Failed to run axera-worker: %v", err)
	}
}

func run() error {
	config.Load()
	logging.Init(viper.GetString("LOG_LEVEL"))
	logging.Infof("Starting axera-worker")

	// Setup signal handling for graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Determine path to the bundled Python helper script
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not determine executable path: %w", err)
	}
	scriptPath := filepath.Join(filepath.Dir(exePath), "npu_process.py")
	if _, err := os.Stat(scriptPath); err != nil {
		return fmt.Errorf("missing npu_process.py at %s: %w", scriptPath, err)
	}

	// Initialize the process manager for the Python NPU script
	pm, err := newProcessManager(ctx, "python3", scriptPath)
	if err != nil {
		return fmt.Errorf("could not create process manager: %w", err)
	}
	// The process manager now handles its own lifecycle with the context.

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
	orchestratorpb.RegisterWorkerServer(s, &axeraWorker{pm: pm})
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
