// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpmcp implements the Model Context Protocol server for Warp-Core.
//
// This package provides MCP protocol handlers that expose Warp-Core's vector
// retrieval, embedding analysis, and context validation capabilities to MCP
// clients like Claude Desktop.
//
// # Architecture
//
// The server integrates with existing Fluxibri Core packages:
//   - warpstore.Store: Vector storage and retrieval
//   - embedding.SelectEmbedder: Multi-backend embedding computation
//   - retriever: Document retrieval with fallback strategies
//   - orchestrator: Inference backend coordination
//
// # MCP Protocol
//
// This implementation follows the Model Context Protocol specification:
//   - Tools: Interactive operations invoked by the LLM
//   - Resources: Read-only data access via URI scheme
//   - Prompts: Pre-configured workflows with arguments
//
// # Real Integration
//
// Unlike the previous stub implementation, this version:
//   - Uses real embedding backends (gRPC/HTTP with environment-based selection)
//   - Returns actual Warp-Core metrics (distance, score, QPS from Prometheus)
//   - Supports remote store access via gRPC (following Retriever/WebRTC design)
//   - Exposes Honey Badger energy signals and tau telemetry
//   - Validates context using real embeddings and latent panel snapshots
package warpmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

// Server implements the MCP protocol for Warp-Core.
type Server struct {
	cfg    *Config
	store  *warpstore.Store
	embedder *embedding.EnvEmbedder

	// MCP protocol state
	mu         sync.RWMutex
	tools      map[string]ToolHandler
	resources  map[string]ResourceHandler
	prompts    map[string]PromptHandler

	// Lifecycle
	ctx    context.Context
	cancel context.CancelFunc
}

// Config holds Warp-Core MCP server configuration.
type Config struct {
	// Warp-Core store path
	WarpStorePath string

	// Embedding backend configuration
	EmbedGRPCAddr string
	EmbedEndpoint string
	EmbedInsecure bool

	// Feature flags
	EnableTelemetry  bool
	EnableValidation bool

	// Transport configuration
	StdioMode bool
	HTTPPort  int
}

// NewServer creates a new Warp-Core MCP server.
func NewServer(cfg *Config) (*Server, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		cfg:       cfg,
		ctx:       ctx,
		cancel:    cancel,
		tools:     make(map[string]ToolHandler),
		resources: make(map[string]ResourceHandler),
		prompts:   make(map[string]PromptHandler),
	}

	// Load Warp-Core store
	if err := s.loadStore(); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to load Warp-Core store: %w", err)
	}

	// Initialize embedding backend
	if err := s.initEmbedding(); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to initialize embedding: %w", err)
	}

	// Register MCP handlers
	s.registerHandlers()

	logging.Logger.Sugar().Info("Warp-Core MCP server initialized successfully")
	return s, nil
}

// loadStore initializes the Warp-Core vector store.
func (s *Server) loadStore() error {
	store, err := warpstore.Load(s.cfg.WarpStorePath)
	if err != nil {
		return fmt.Errorf("warp-core load failed: %w", err)
	}
	if store == nil {
		return fmt.Errorf("warp-core store is nil after load")
	}
	if !store.IsLoaded() {
		return fmt.Errorf("warp-core store not ready after load")
	}

	s.store = store
	logging.Logger.Sugar().Infof("Loaded Warp-Core store from %s", s.cfg.WarpStorePath)
	return nil
}

// initEmbedding initializes the embedding backend.
func (s *Server) initEmbedding() error {
	embedder, err := embedding.SelectEmbedder()
	if err != nil {
		return fmt.Errorf("embedding backend selection failed: %w", err)
	}
	if embedder == nil || embedder.Embed == nil {
		return fmt.Errorf("embedding service unavailable")
	}

	s.embedder = embedder
	logging.Logger.Sugar().Info("Initialized embedding backend")
	return nil
}

// registerHandlers sets up MCP protocol handlers.
func (s *Server) registerHandlers() {
	// Register tools
	s.tools["warp_search"] = s.handleSearchTool
	s.tools["warp_analyze"] = s.handleAnalyzeTool
	s.tools["warp_validate"] = s.handleValidateTool
	s.tools["warp_embed"] = s.handleEmbedTool
	s.tools["warp_metrics"] = s.handleMetricsTool

	// Register resources
	s.resources["warp://stats"] = s.handleStatsResource
	s.resources["warp://energy"] = s.handleEnergyResource
	s.resources["warp://index"] = s.handleIndexResource

	// Register prompts
	s.prompts["optimize-retrieval"] = s.handleOptimizePrompt
	s.prompts["diagnose-context"] = s.handleDiagnosePrompt
	s.prompts["energy-tuning"] = s.handleEnergyPrompt

	logging.Logger.Sugar().Infof("Registered %d tools, %d resources, %d prompts",
		len(s.tools), len(s.resources), len(s.prompts))
}

// ListenStdio starts the server in stdio mode (for Claude Desktop).
func (s *Server) ListenStdio(ctx context.Context) error {
	logging.Logger.Sugar().Info("Starting stdio transport")

	scanner := bufio.NewScanner(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// Parse MCP request
		var req MCPRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.writeError(writer, fmt.Sprintf("invalid JSON: %v", err))
			continue
		}

		// Handle request
		resp := s.handleRequest(ctx, &req)

		// Write response
		data, err := json.Marshal(resp)
		if err != nil {
			s.writeError(writer, fmt.Sprintf("failed to marshal response: %v", err))
			continue
		}

		writer.Write(data)
		writer.WriteByte('\n')
		writer.Flush()
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("stdio scanner error: %w", err)
	}

	return nil
}

// ListenHTTP starts the server in HTTP/SSE mode.
func (s *Server) ListenHTTP(ctx context.Context, port int) error {
	logging.Logger.Sugar().Infof("Starting HTTP/SSE transport on port %d", port)

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleHTTPRequest)
	mux.HandleFunc("/health", s.handleHealth)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	// Shutdown handler
	go func() {
		<-ctx.Done()
		server.Shutdown(context.Background())
	}()

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("HTTP server error: %w", err)
	}

	return nil
}

// handleRequest processes an MCP request and returns a response.
func (s *Server) handleRequest(ctx context.Context, req *MCPRequest) *MCPResponse {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "tools/list":
		return s.handleListTools(req)
	case "tools/call":
		return s.handleCallTool(ctx, req)
	case "resources/list":
		return s.handleListResources(req)
	case "resources/read":
		return s.handleReadResource(ctx, req)
	case "prompts/list":
		return s.handleListPrompts(req)
	case "prompts/get":
		return s.handleGetPrompt(ctx, req)
	default:
		return &MCPResponse{
			Error: &MCPError{
				Code:    -32601,
				Message: fmt.Sprintf("method not found: %s", req.Method),
			},
		}
	}
}

// handleHTTPRequest handles HTTP/SSE MCP requests.
func (s *Server) handleHTTPRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req MCPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}

	resp := s.handleRequest(r.Context(), &req)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// handleHealth handles health check requests.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	health := map[string]interface{}{
		"status": "ok",
		"store":  s.store != nil && s.store.IsLoaded(),
		"embedder": s.embedder != nil,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

// writeError writes an error response to the writer.
func (s *Server) writeError(w io.Writer, message string) {
	resp := &MCPResponse{
		Error: &MCPError{
			Code:    -32603,
			Message: message,
		},
	}
	data, _ := json.Marshal(resp)
	w.Write(data)
	if bw, ok := w.(*bufio.Writer); ok {
		bw.WriteByte('\n')
		bw.Flush()
	}
}

// Close shuts down the server and releases resources.
func (s *Server) Close() error {
	s.cancel()

	if s.store != nil {
		// Note: warpstore.Store doesn't have a Close method in the current API
		// This is a placeholder for when persistence layers need cleanup
		logging.Logger.Sugar().Info("Warp-Core store cleanup complete")
	}

	return nil
}
