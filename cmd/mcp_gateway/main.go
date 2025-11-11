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
	"strings"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/mcp"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/searxng"
	"go.uber.org/zap"
)

const (
	defaultPort             = "8200"
	defaultOrchestratorAddr = "orchestrator:9091"
	defaultMetricsPort      = "9606"
)

func main() {
	// Initialize logging
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logging: %v\n", err)
		os.Exit(1)
	}

	logger := logging.Logger.Sugar().With("component", "mcp-gateway")

	// Get port from environment or use default
	port := os.Getenv("MCP_GATEWAY_PORT")
	if port == "" {
		port = defaultPort
	}

	metricsPort := strings.TrimSpace(os.Getenv("PROM_PORT"))
	if metricsPort == "" {
		metricsPort = defaultMetricsPort
	}
	if addr, err := metrics.Start(":"+metricsPort, nil); err != nil {
		logger.Warnw("metrics exporter failed to start", "error", err)
	} else {
		logger.Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logger.Warnw("metrics exporter shutdown error", "error", stopErr)
			}
		}()
	}

	// Get orchestrator address (for future distributed execution)
	orchestratorAddr := os.Getenv("ORCHESTRATOR_HOST")
	if orchestratorAddr == "" {
		orchestratorAddr = defaultOrchestratorAddr
	}

	logger.Infow("Starting MCP Gateway Service",
		"port", port,
		"orchestrator_addr", orchestratorAddr,
	)

	// Create MCP server (orchestrator connection for distributed execution is future work)
	mcpServer, err := mcp.NewServer(&mcp.ServerConfig{
		Name:              "fluxibri-mcp",
		Version:           "1.0.0",
		OrchestratorAddr:  orchestratorAddr,
		EnableWebResearch: true,
		EnableRAG:         false,
	})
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
	mcpServer   *mcp.Server
	searxClient *searxng.Client
	logger      *zap.SugaredLogger
	mux         *http.ServeMux
}

// NewGateway creates a new MCP-to-OpenAPI gateway
func NewGateway(mcpServer *mcp.Server, logger *zap.SugaredLogger) *Gateway {
	// Initialize SearxNG client
	searxEndpoint := os.Getenv("SEARXNG_ENDPOINT")
	if searxEndpoint == "" {
		searxEndpoint = "http://searxng:8080/search"
	}

	searxClient := &searxng.Client{
		Endpoint:  searxEndpoint,
		APIKey:    os.Getenv("SEARXNG_API_KEY"),
		Fallbacks: strings.Split(os.Getenv("SEARXNG_FALLBACKS"), ","),
	}

	g := &Gateway{
		mcpServer:   mcpServer,
		searxClient: searxClient,
		logger:      logger,
		mux:         http.NewServeMux(),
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
		"status":    "healthy",
		"service":   "mcp-gateway",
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

	// Validate input
	if strings.TrimSpace(input.Query) == "" {
		http.Error(w, "query cannot be empty", http.StatusBadRequest)
		return
	}

	// Set defaults
	maxResults := input.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}
	if maxResults > 20 {
		maxResults = 20
	}

	lang := input.Language
	if lang == "" {
		lang = "en"
	}

	g.logger.Infow("🔍 Web search request",
		"query", input.Query,
		"max_results", maxResults,
		"language", lang,
	)

	// Build search options
	opts := webresearch.SearchOpts{
		Count:     maxResults,
		Lang:      lang,
		Country:   input.Country,
		Freshness: input.Freshness,
	}

	// Execute search via SearxNG client
	results, err := g.searxClient.Search(r.Context(), input.Query, opts)
	if err != nil {
		g.logger.Errorw("Search failed", "query", input.Query, "error", err)
		http.Error(w, fmt.Sprintf("Search failed: %v", err), http.StatusInternalServerError)
		return
	}

	// Convert to response format
	response := map[string]interface{}{
		"query":   input.Query,
		"count":   len(results),
		"results": make([]map[string]interface{}, 0, len(results)),
	}

	for _, r := range results {
		response["results"] = append(response["results"].([]map[string]interface{}), map[string]interface{}{
			"url":     r.URL,
			"title":   r.Title,
			"snippet": r.Snippet,
			"source":  r.Source,
		})
	}

	g.logger.Infow("✅ Web search completed",
		"query", input.Query,
		"results_count", len(results),
	)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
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
									"type":     "object",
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
