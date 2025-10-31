// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// Service is a stub for the web research service.
// NOTE: This is a placeholder. Actual web research is handled by:
// - pkg/webresearch/searxng (SearxNG search client)
// - pkg/mcp/tools/webresearch (MCP tool integration)
type Service struct{}

// Document represents a retrieved web document.
type Document struct {
	URL     string
	Title   string
	Content string
	Score   float32
}

// Retrieve is a stub method for web research retrieval.
// Returns empty results - use MCP webresearch tool instead.
func (s *Service) Retrieve(ctx context.Context, query string) ([]webresearch.Document, error) {
	return []webresearch.Document{}, nil
}
