// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

func main() {
	var (
		configPath = flag.String("config", "", "Path to configuration file")
		port       = flag.Int("port", 5001, "Port to listen on")
		debug      = flag.Bool("debug", false, "Enable debug logging")
	)
	flag.Parse()

	// Initialize logging
	logLevel := "info"
	if *debug {
		logLevel = "debug"
	}
	if err := logging.Init(logLevel); err != nil {
		panic(err)
	}

	logging.Logger.Info("Starting Latent Reasoner service")

	// Load configuration
	if *configPath != "" {
		viper.SetConfigFile(*configPath)
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
		viper.AddConfigPath("./config")
		viper.AddConfigPath("/etc/fluxibri")
	}

	if err := viper.ReadInConfig(); err != nil {
		logging.Logger.Sugar().Warnf("No config file found, using environment variables: %v", err)
	}

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start the latent reasoner service
	logging.Logger.Sugar().Infow("Latent Reasoner service starting",
		"port", *port,
		"debug", *debug,
	)

	// For now, just run a simple HTTP server or gRPC server
	// This is a placeholder implementation
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				logging.Logger.Debug("Latent Reasoner service is running")
			}
		}
	}()

	// Wait for shutdown signal
	sig := <-sigChan
	logging.Logger.Sugar().Infow("Received signal, shutting down",
		"signal", sig,
	)

	// Graceful shutdown
	cancel()
	time.Sleep(2 * time.Second)

	logging.Logger.Info("Latent Reasoner service stopped")
}
