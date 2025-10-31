// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package mcp

import (
	"context"
	"fmt"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	// TODO: Re-enable when tools package is implemented
	// "github.com/mfahsold/fluxibri_core/pkg/mcp/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

// ServerConfig holds configuration for the MCP server
type ServerConfig struct {
	Name              string
	Version           string
	OrchestratorAddr  string
	EnableWebResearch bool
	EnableRAG         bool
}

// Server wraps the MCP server with Fluxibri-specific functionality
type Server struct {
	mcpServer *mcp.Server
	config    *ServerConfig
	logger    *zap.SugaredLogger
}

// NewServer creates a new MCP server instance
func NewServer(cfg *ServerConfig) (*Server, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	logger := logging.Logger.Sugar().With("component", "mcp-server")

	// Create MCP server with implementation info
	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    cfg.Name,
		Version: cfg.Version,
	}, nil)

	s := &Server{
		mcpServer: mcpServer,
		config:    cfg,
		logger:    logger,
	}

	// Register tools based on configuration
	if err := s.registerTools(); err != nil {
		return nil, fmt.Errorf("failed to register tools: %w", err)
	}

	logger.Infow("MCP server initialized",
		"name", cfg.Name,
		"version", cfg.Version,
		"webresearch_enabled", cfg.EnableWebResearch,
		"rag_enabled", cfg.EnableRAG,
	)

	return s, nil
}

// registerTools registers all enabled MCP tools
func (s *Server) registerTools() error {
	// Register webresearch tools if enabled
	if s.config.EnableWebResearch {
		// TODO: Re-enable when tools package is implemented
		// if err := tools.RegisterWebResearchTools(s.mcpServer); err != nil {
		// 	return fmt.Errorf("failed to register webresearch tools: %w", err)
		// }
		s.logger.Info("⚠️  Webresearch tools not yet implemented")
	}

	// TODO: Register RAG tools if enabled
	if s.config.EnableRAG {
		s.logger.Info("⚠️  RAG tools not yet implemented")
	}

	return nil
}

// Run starts the MCP server with the specified transport
func (s *Server) Run(ctx context.Context, transport mcp.Transport) error {
	s.logger.Infow("Starting MCP server",
		"transport", fmt.Sprintf("%T", transport),
	)

	if err := s.mcpServer.Run(ctx, transport); err != nil {
		return fmt.Errorf("MCP server error: %w", err)
	}

	return nil
}

// GetMCPServer returns the underlying MCP server for advanced usage
func (s *Server) GetMCPServer() *mcp.Server {
	return s.mcpServer
}
