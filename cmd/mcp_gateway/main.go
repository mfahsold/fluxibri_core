// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/mcp"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultPort            = "8200"
	defaultOrchestratorAddr = "orchestrator:9091"
)

func main() {
	// Initialize logging
	if err := logging.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logging: %v\n", err)
		os.Exit(1)
	}
	defer logging.Sync()

	logger := logging.Logger.Sugar().With("component", "mcp-gateway")

	// Load configuration
	config.InitDefault()
	cfg := config.Get()

	// Get port from environment or use default
	port := os.Getenv("MCP_GATEWAY_PORT")
	if port == "" {
		port = defaultPort
	}

	// Get orchestrator address
	orchestratorAddr := cfg.GetOrchestratorAddr()
	if orchestratorAddr == "" {
		orchestratorAddr = defaultOrchestratorAddr
	}

	logger.Infow("Starting MCP Gateway Service",
		"port", port,
		"orchestrator_addr", orchestratorAddr,
	)

	// Connect to orchestrator
	conn, err := grpc.NewClient(orchestratorAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		logger.Fatalw("Failed to connect to orchestrator", "error", err)
	}
	defer conn.Close()

	orchestratorClient := pb.NewOrchestratorServiceClient(conn)

	// Create MCP server
	mcpServer, err := mcp.NewServer(&mcp.ServerConfig{
		Name:              "fluxibri-mcp",
		Version:           "1.0.0",
		OrchestratorAddr:  orchestratorAddr,
		EnableWebResearch: true,
		EnableRAG:         false,
	}, orchestratorClient)
	if err != nil {
		logger.Fatalw("Failed to create MCP server", "error", err)
	}

	// Create HTTP gateway
	gateway := NewGateway(mcpServer, logger)

	// Setup HTTP server
	httpServer := &http.Server{
		Addr:         ":" + port,
		Handler:      gateway,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in background
	go func() {
		logger.Infow("🚀 MCP Gateway listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalw("HTTP server error", "error", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down MCP Gateway...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Errorw("HTTP server shutdown error", "error", err)
	}

	logger.Info("MCP Gateway stopped")
}

// Gateway bridges HTTP/OpenAPI to MCP
type Gateway struct {
	mcpServer *mcp.Server
	logger    *zap.SugaredLogger
	mux       *http.ServeMux
}

// NewGateway creates a new MCP-to-OpenAPI gateway
func NewGateway(mcpServer *mcp.Server, logger *zap.SugaredLogger) *Gateway {
	g := &Gateway{
		mcpServer: mcpServer,
		logger:    logger,
		mux:       http.NewServeMux(),
	}

	// Register routes
	g.mux.HandleFunc("/health", g.handleHealth)
	g.mux.HandleFunc("/openapi.json", g.handleOpenAPISchema)
	g.mux.HandleFunc("/tools", g.handleListTools)
	g.mux.HandleFunc("/tools/webresearch_search", g.handleWebResearchSearch)

	return g
}

// ServeHTTP implements http.Handler
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Add CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	g.mux.ServeHTTP(w, r)
}

// handleHealth returns service health status
func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "healthy",
		"service": "mcp-gateway",
		"timestamp": time.Now().Unix(),
	})
}

// handleListTools returns available MCP tools
func (g *Gateway) handleListTools(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	tools := []map[string]interface{}{
		{
			"name":        "webresearch_search",
			"description": "Search the web using SearxNG",
			"endpoint":    "/tools/webresearch_search",
			"method":      "POST",
		},
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"tools": tools,
	})
}

// handleWebResearchSearch executes web search tool
func (g *Gateway) handleWebResearchSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var input struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
		Language   string `json:"language,omitempty"`
		Country    string `json:"country,omitempty"`
		Freshness  string `json:"freshness,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		g.logger.Warnw("Failed to decode request", "error", err)
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	g.logger.Infow("🔍 Web search request",
		"query", input.Query,
		"max_results", input.MaxResults,
	)

	// TODO: Actually invoke the MCP tool via the server
	// For now, return a mock response to demonstrate the structure

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "success",
		"query":  input.Query,
		"results": []map[string]interface{}{
			{
				"url":     "https://example.com",
				"title":   "Example Result",
				"snippet": "This is a placeholder result",
			},
		},
		"message": "MCP tool execution completed (placeholder)",
	})
}

// handleOpenAPISchema returns the OpenAPI specification for Open WebUI
func (g *Gateway) handleOpenAPISchema(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	schema := map[string]interface{}{
		"openapi": "3.0.0",
		"info": map[string]interface{}{
			"title":       "Fluxibri MCP Tools",
			"description": "Model Context Protocol tools exposed via OpenAPI for Open WebUI",
			"version":     "1.0.0",
		},
		"servers": []map[string]interface{}{
			{"url": "http://localhost:8200"},
		},
		"paths": map[string]interface{}{
			"/tools/webresearch_search": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Search the web",
					"description": "Search the web using SearxNG and return ranked results",
					"operationId": "webresearch_search",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"required": []string{"query"},
									"properties": map[string]interface{}{
										"query": map[string]interface{}{
											"type":        "string",
											"description": "Search query",
										},
										"max_results": map[string]interface{}{
											"type":        "integer",
											"description": "Maximum results (default: 5, max: 20)",
											"default":     5,
											"minimum":     1,
											"maximum":     20,
										},
										"language": map[string]interface{}{
											"type":        "string",
											"description": "Language code (e.g., 'en', 'de')",
											"default":     "en",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Search results",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"query": map[string]interface{}{
												"type": "string",
											},
											"count": map[string]interface{}{
												"type": "integer",
											},
											"results": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"url":     map[string]string{"type": "string"},
														"title":   map[string]string{"type": "string"},
														"snippet": map[string]string{"type": "string"},
														"source":  map[string]string{"type": "string"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	json.NewEncoder(w).Encode(schema)
}
