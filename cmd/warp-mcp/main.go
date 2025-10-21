// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package main provides the Warp-Core MCP (Model Context Protocol) server.
//
// This server exposes Warp-Core's vector retrieval, embedding analysis, and
// context validation capabilities to Claude Desktop and other MCP clients.
//
// # Architecture
//
// The Warp MCP server implements the Model Context Protocol specification,
// providing three primary interfaces:
//   - Tools: Interactive operations (search, analyze, validate)
//   - Resources: Data access (metrics, store stats, configuration)
//   - Prompts: Pre-configured workflows (RAG optimization, energy tuning)
//
// # Integration
//
// This server wraps existing Fluxibri Core packages:
//   - pkg/warpstore: Vector storage and retrieval with SIMD/GPU acceleration
//   - pkg/embedding: Multi-backend embedding computation
//   - pkg/retriever: Document retrieval with multi-backend fallback
//   - pkg/orchestrator: Inference backend coordination
//
// # Configuration
//
// Configuration follows Fluxibri's hierarchical env-var system:
//   - WARP_STORE_PATH: Vector store location (default: $WARP_PATH/store)
//   - EMBED_GRPC_ADDR: Embedding service gRPC endpoint
//   - MCP_STDIO_MODE: Use stdio transport (default for Claude Desktop)
//   - MCP_SERVER_PORT: HTTP/SSE transport port (optional)
//
// # Usage
//
// For Claude Desktop (stdio transport):
//
//	warp-mcp
//
// For HTTP/SSE transport:
//
//	warp-mcp --port 8080
//
// # MCP Capabilities
//
// Tools:
//   - warp_search: Vector similarity search with context hints
//   - warp_analyze: Deep analysis of vector space and index structure
//   - warp_validate: Context quality validation and freshness checks
//   - warp_embed: Text-to-vector embedding computation
//   - warp_metrics: Real-time performance and energy telemetry
//
// Resources:
//   - warp://stats: Store statistics and configuration
//   - warp://energy: Energy profile and Honey Badger signals
//   - warp://index: Y-index and PCA component details
//
// Prompts:
//   - optimize-retrieval: Tune search parameters for recall/latency
//   - diagnose-context: Analyze context quality and suggest improvements
//   - energy-tuning: Configure energy-aware inference settings
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpmcp"
)

var (
	port       = flag.Int("port", 0, "HTTP/SSE transport port (0 = stdio mode for Claude Desktop)")
	storePath  = flag.String("store", "", "Warp-Core store path (default: from config)")
	configFile = flag.String("config", "", "Configuration file path (default: from env)")
	version    = flag.Bool("version", false, "Print version and exit")
)

func main() {
	flag.Parse()

	if *version {
		fmt.Printf("warp-mcp version %s\n", getVersion())
		os.Exit(0)
	}

	// Initialize logging
	if err := logging.InitLogger(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logging.Logger.Sync()

	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		logging.Logger.Sugar().Fatalf("Configuration error: %v", err)
	}

	// Override store path if specified
	if *storePath != "" {
		cfg.WarpStorePath = *storePath
	}

	logging.Logger.Sugar().Infof("Starting Warp-Core MCP server")
	logging.Logger.Sugar().Infof("Store path: %s", cfg.WarpStorePath)
	logging.Logger.Sugar().Infof("Transport: %s", getTransportMode())

	// Create server instance
	server, err := warpmcp.NewServer(cfg)
	if err != nil {
		logging.Logger.Sugar().Fatalf("Failed to create MCP server: %v", err)
	}
	defer server.Close()

	// Setup signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start server in appropriate mode
	errChan := make(chan error, 1)
	go func() {
		if *port > 0 {
			errChan <- server.ListenHTTP(ctx, *port)
		} else {
			errChan <- server.ListenStdio(ctx)
		}
	}()

	// Wait for shutdown signal or error
	select {
	case <-sigChan:
		logging.Logger.Sugar().Info("Received shutdown signal")
		cancel()
	case err := <-errChan:
		if err != nil {
			logging.Logger.Sugar().Errorf("Server error: %v", err)
			os.Exit(1)
		}
	}

	logging.Logger.Sugar().Info("Warp-Core MCP server stopped")
}

func loadConfig() (*warpmcp.Config, error) {
	// Load Fluxibri core configuration
	fluxCfg, err := config.LoadStructured()
	if err != nil {
		return nil, fmt.Errorf("failed to load Fluxibri config: %w", err)
	}

	// Build MCP-specific configuration
	cfg := &warpmcp.Config{
		WarpStorePath:    config.WarpMetadataPath(),
		EmbedGRPCAddr:    fluxCfg.Embed.GRPCAddr,
		EmbedEndpoint:    fluxCfg.Embed.Endpoint,
		EmbedInsecure:    fluxCfg.Embed.Insecure,
		EnableTelemetry:  true,
		EnableValidation: true,
	}

	// Override from flags if provided
	if *storePath != "" {
		cfg.WarpStorePath = *storePath
	}

	return cfg, nil
}

func getTransportMode() string {
	if *port > 0 {
		return fmt.Sprintf("HTTP/SSE (port %d)", *port)
	}
	return "stdio (Claude Desktop)"
}

func getVersion() string {
	// Version information - populated by build system
	type versionInfo struct {
		Version   string `json:"version"`
		Commit    string `json:"commit"`
		BuildDate string `json:"build_date"`
	}

	info := versionInfo{
		Version:   "0.1.0",
		Commit:    "dev",
		BuildDate: "dev",
	}

	data, _ := json.Marshal(info)
	return string(data)
}
