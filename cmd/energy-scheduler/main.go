// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/products/energy-scheduler/core/energy"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintf(os.Stderr, "init logger: %v\n", err)
		os.Exit(1)
	}
	defer logging.Shutdown()

	promURL := flag.String("prometheus-url", "http://prometheus-k8s.monitoring.svc.cluster.local:9090", "Prometheus URL for Kepler metrics")
	orchestratorAddr := flag.String("orchestrator-addr", "orchestrator.default.svc.cluster.local:50051", "Orchestrator gRPC address")
	flag.Parse()

	// Configure environment for InitGlobalTelemetry
	viper.Set("ENERGY_TELEMETRY_ENABLED", true)
	viper.Set("ENERGY_KEPLER_URL", *promURL)
	viper.Set("ENERGY_TELEMETRY_INTERVAL", 10*time.Second)

	logging.Logger.Sugar().Infof("Starting Energy Scheduler (Autonomous Steering)")
	logging.Logger.Sugar().Infof("Prometheus URL: %s", *promURL)
	logging.Logger.Sugar().Infof("Orchestrator Addr: %s", *orchestratorAddr)

	// Initialize Global Telemetry
	if err := energy.InitGlobalTelemetry(); err != nil {
		logging.Logger.Sugar().Fatalf("Failed to initialize telemetry: %v", err)
	}

	// Initialize Calculator
	calculator := energy.NewBudgetCalculator(nil)

	// Initialize Steering Controller
	steering := energy.NewSteeringController(energy.GlobalTelemetry, calculator)

	// Set Action Callback
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	steering.SetActionCallback(func(mode string) {
		logging.Logger.Sugar().Infof("Acting on steering advice: %s", mode)
		if err := callSetEnergyMode(ctx, *orchestratorAddr, mode); err != nil {
			logging.Logger.Sugar().Errorf("Failed to set energy mode: %v", err)
		}
	})

	// Start Steering Loop
	go steering.Start(ctx)

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logging.Logger.Sugar().Info("Shutting down Energy Scheduler")
}

func callSetEnergyMode(ctx context.Context, addr, mode string) error {
	conn, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("dial orchestrator: %w", err)
	}
	defer conn.Close()

	client := pb.NewOrchestratorClient(conn)
	_, err = client.SetEnergyMode(ctx, &pb.SetEnergyModeRequest{
		Mode: mode,
	})
	return err
}
