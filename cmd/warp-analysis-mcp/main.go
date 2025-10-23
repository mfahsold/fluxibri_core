// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpanalysis"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	// Initialize configuration
	if err := config.LoadAll(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Initialize logging
	if err := logging.Init(viper.GetString("LOG_LEVEL")); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	logger := logging.Logger

	logger.Info("Starting Warp-Core Analysis MCP Server",
		zap.String("version", viper.GetString("APP_VERSION")),
	)

	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize analysis service
	_, err := warpanalysis.NewAnalysisService(ctx, logger)
	if err != nil {
		logger.Fatal("Failed to initialize analysis service", zap.Error(err))
	}

	// Start gRPC server
	grpcPort := viper.GetInt("WARP_ANALYSIS_GRPC_PORT")
	if grpcPort == 0 {
		grpcPort = 9095
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", grpcPort))
	if err != nil {
		logger.Fatal("Failed to listen on gRPC port", zap.Int("port", grpcPort), zap.Error(err))
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(loggingInterceptor(logger)),
	)

	// Register services
	// Note: RegisterAnalysisServer would be generated from analysis.proto
	// For now, using a stub implementation
	reflection.Register(grpcServer)

	// Register health check
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("warpanalysis.Analysis", grpc_health_v1.HealthCheckResponse_SERVING)

	// Start metrics server on separate port
	metricsPort := viper.GetInt("WARP_ANALYSIS_METRICS_PORT")
	if metricsPort == 0 {
		metricsPort = 9096
	}
	go startMetricsServer(logger, metricsPort)

	logger.Info("gRPC server listening", zap.Int("port", grpcPort))

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		logger.Info("Received signal, shutting down", zap.Stringer("signal", sig))
		grpcServer.GracefulStop()
		healthServer.Shutdown()
		cancel()
	}()

	// Start serving
	if err := grpcServer.Serve(listener); err != nil {
		logger.Fatal("gRPC server error", zap.Error(err))
	}

	logger.Info("Warp-Core Analysis MCP Server stopped")
}

func loggingInterceptor(logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		logger.Debug("gRPC request", zap.String("method", info.FullMethod))
		resp, err := handler(ctx, req)
		if err != nil {
			logger.Error("gRPC error", zap.String("method", info.FullMethod), zap.Error(err))
		}
		return resp, err
	}
}

func startMetricsServer(logger *zap.Logger, port int) {
	// Placeholder for metrics server (Prometheus handler)
	// Will be implemented in Phase 2
	logger.Info("Metrics server would listen on port", zap.Int("port", port))
}
