// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides configuration management for Fluxibri v2.0.
package config

import (
	"fmt"

	"github.com/spf13/viper"
)

// RegisterDefaults registers default configuration values for v2.0.
func RegisterDefaults() {
	// HTTP API Server
	viper.SetDefault("HTTP_PORT", 8080)
	viper.SetDefault("HTTP_ADDR", "0.0.0.0")
	viper.SetDefault("HTTP_READ_TIMEOUT", "30s")
	viper.SetDefault("HTTP_WRITE_TIMEOUT", "30s")

	// Orchestrator gRPC Connection
	viper.SetDefault("ORCHESTRATOR_GRPC_ADDR", "localhost:9000")
	viper.SetDefault("ORCHESTRATOR_GRPC_INSECURE", true)
	viper.SetDefault("ORCHESTRATOR_TIMEOUT", "5m")

	// TLS Configuration
	viper.SetDefault("TLS_ENABLED", false)
	viper.SetDefault("TLS_CERT_FILE", "certs/server.crt")
	viper.SetDefault("TLS_KEY_FILE", "certs/server.key")

	// Logging
	viper.SetDefault("LOG_LEVEL", "info")
	viper.SetDefault("LOG_FORMAT", "json")

	// API Configuration
	viper.SetDefault("API_VERSION", "v1")
	viper.SetDefault("API_CORS_ALLOWED_ORIGINS", "*")
}

// HTTPPort returns the HTTP server port.
func HTTPPort() int {
	return viper.GetInt("HTTP_PORT")
}

// HTTPAddr returns the HTTP server listening address.
func HTTPAddr() string {
	return viper.GetString("HTTP_ADDR")
}

// OrchestratorAddr returns the orchestrator gRPC address.
func OrchestratorAddr() string {
	return viper.GetString("ORCHESTRATOR_GRPC_ADDR")
}

// OrchestratorInsecure returns whether to use insecure gRPC connection.
func OrchestratorInsecure() bool {
	return viper.GetBool("ORCHESTRATOR_GRPC_INSECURE")
}

// TLSEnabled returns whether TLS is enabled.
func TLSEnabled() bool {
	return viper.GetBool("TLS_ENABLED")
}

// TLSCertFile returns the TLS certificate file path.
func TLSCertFile() string {
	return viper.GetString("TLS_CERT_FILE")
}

// TLSKeyFile returns the TLS key file path.
func TLSKeyFile() string {
	return viper.GetString("TLS_KEY_FILE")
}

// Validate checks that all required configuration is set.
func Validate() error {
	required := []string{
		"HTTP_PORT",
		"ORCHESTRATOR_GRPC_ADDR",
	}

	for _, key := range required {
		if !viper.IsSet(key) {
			return fmt.Errorf("required config missing: %s", key)
		}
	}

	return nil
}
