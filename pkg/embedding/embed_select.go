// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package embedding provides vector embedding services for Fluxibri Core.
//
// This package handles text-to-vector embedding computation using various
// backend services including gRPC embedding servers, HTTP APIs, and local
// embedding models. It provides automatic backend selection, connection
// management, and error handling for embedding operations.
//
// # Backend Support
//
// The embedding package supports multiple embedding backends:
//   - gRPC Embedding Server: High-performance remote embedding service
//   - HTTP APIs: REST-based embedding endpoints (llama-server, etc.)
//   - Warp-Core: Local embedding with vector storage integration
//   - Fallback Mechanisms: Automatic failover between available backends
//
// # Key Features
//
//   - Automatic Backend Selection: Intelligent selection based on availability
//   - Connection Pooling: Efficient connection management for remote services
//   - Error Recovery: Graceful fallback when primary backends fail
//   - Performance Monitoring: Metrics collection for embedding operations
//   - Lazy Initialization: On-demand backend initialization to reduce startup time
//
// # Configuration
//
// Backend selection is controlled by environment variables:
//   - EMBED_GRPC_ADDR: gRPC embedding server address (preferred)
//   - EMBED_ENDPOINT: HTTP embedding endpoint (fallback)
//   - WARP_EMBED_ENDPOINT: Warp-Core embedding integration
//   - EMBED_INSECURE: Disable TLS verification for gRPC connections
//
// # Usage
//
//	// Get embedder with automatic backend selection
//	embedder, err := embedding.SelectEmbedder()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Compute embedding vector
//	vector, err := embedder.Embed("text to embed")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Use vector for similarity search or other operations
//	fmt.Printf("Embedding dimension: %d\n", len(vector))
//
// # Performance
//
// Embedding operations are optimized for:
//   - Low latency through connection reuse
//   - High throughput via concurrent request handling
//   - Memory efficiency with vector pooling
//   - Network resilience with automatic retry logic
package embedding

import (
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// SelectEmbedder prefers a gRPC embedder when EMBED_GRPC_ADDR is set,
// then falls back to the HTTP phi-mini endpoint selection.
// Returns ErrEnvEmbedderUnavailable when neither mode is configured.
func SelectEmbedder() (*EnvEmbedder, error) {
	if addr := strings.TrimSpace(viper.GetString("EMBED_GRPC_ADDR")); addr != "" {
		if emb, err := newGRPCEmbedder(addr); err == nil && emb != nil {
			logging.Logger.Sugar().Infof("✅ Using gRPC embedder at %s", addr)
			return emb, nil
		} else {
			// Log the fallback to help diagnose startup issues
			logging.Logger.Sugar().Warnf("⚠️ gRPC embedder dial to %s failed, falling back to HTTP: %v", addr, err)
		}
		// fall through to HTTP on error
	}
	return SelectEnvEmbedder()
}
