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

// SelectEmbedder automatically selects and returns the best available embedding backend.
//
// This function implements intelligent backend selection for text embedding operations,
// prioritizing gRPC-based embedding servers for performance when available, with
// automatic fallback to HTTP-based endpoints. It handles connection management,
// error recovery, and logging for embedding service discovery.
//
// Backend Selection Priority:
//  1. gRPC Embedding Server (EMBED_GRPC_ADDR) - Preferred for performance
//  2. HTTP API Endpoints (EMBED_ENDPOINT) - Fallback for compatibility
//  3. Warp-Core Integration (WARP_EMBED_ENDPOINT) - Local embedding storage
//
// Parameters: None (configuration driven by environment variables)
//
// Returns:
//   - *EnvEmbedder: Configured embedding client with connection management
//   - error: ErrEnvEmbedderUnavailable if no backend is available
//
// Environment Variables:
//   - EMBED_GRPC_ADDR: gRPC server address (e.g., "localhost:9002")
//   - EMBED_ENDPOINT: HTTP API endpoint for fallback embedding
//   - WARP_EMBED_ENDPOINT: Warp-Core embedding service address
//   - EMBED_INSECURE: Disable TLS verification ("1" to disable)
//
// Example:
//
//	embedder, err := embedding.SelectEmbedder()
//	if err != nil {
//	    if errors.Is(err, embedding.ErrEnvEmbedderUnavailable) {
//	        log.Fatal("No embedding backend configured")
//	    }
//	    log.Fatal("Embedding backend error:", err)
//	}
//
//	vector, err := embedder.Embed("text to embed")
//	if err != nil {
//	    log.Fatal("Embedding computation failed:", err)
//	}
//
//	fmt.Printf("Embedding vector: %v (dimension: %d)\n", vector, len(vector))
//
// # Performance Characteristics
//
//   - gRPC Mode: Low latency, high throughput for production deployments
//   - HTTP Mode: Compatible fallback with higher network overhead
//   - Connection Reuse: Automatic connection pooling and keepalive
//   - Error Recovery: Automatic retry with exponential backoff
//
// # Error Handling
//
// The function returns specific errors:
//   - ErrEnvEmbedderUnavailable: No embedding backend is configured
//   - Connection errors: Network or authentication failures
//   - Timeout errors: Backend service unavailable or overloaded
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
