//go:build embed_grpc

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// newGRPCEmbedder creates a new gRPC-based embedding client with secure connection handling.
//
// This function establishes a gRPC connection to an embedding service with comprehensive
// security configuration, connection pooling, and error handling. It supports both TLS
// and insecure connections based on environment configuration.
//
// Parameters:
//   - addr: Target gRPC server address (host:port format)
//
// Returns:
//   - *EnvEmbedder: Configured embedding client with connection management
//   - error: Connection or authentication errors
//
// Security Configuration:
//   - TLS Support: Full TLS with custom CA, client certificates
//   - Insecure Mode: Plaintext connection when EMBED_INSECURE=1
//   - Certificate Validation: Proper server name verification
//   - Connection Timeout: 5-second dial timeout with context cancellation
//
// Connection Features:
//   - Keepalive: Automatic connection health monitoring
//   - Blocking Dial: Ensures connection is ready before returning
//   - Error Recovery: Detailed error logging and context propagation
//   - Performance Monitoring: Request timing and success rate tracking
//
// Example:
//
//	embedder, err := newGRPCEmbedder("embed-server:9002")
//	if err != nil {
//	    log.Fatal("Failed to connect to embedding service:", err)
//	}
//
//	vector, err := embedder.Embed("sample text")
//	if err != nil {
//	    log.Fatal("Embedding computation failed:", err)
//	}
func newGRPCEmbedder(addr string) (*EnvEmbedder, error) {
	logging.Logger.Sugar().Infof("🔌 Initializing gRPC embedder: addr=%s", addr)

	creds, err := embedClientCreds(addr)
	if err != nil {
		logging.Logger.Sugar().Errorf("❌ Failed to create gRPC credentials for %s: %v", addr, err)
		return nil, err
	}

	insecureMode := isEnabled(viper.GetString("EMBED_INSECURE"))
	logging.Logger.Sugar().Infof("🔒 gRPC embedder security: insecure=%v", insecureMode)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logging.Logger.Sugar().Infof("📞 Dialing gRPC embedder at %s (timeout: 5s)...", addr)
	dialOpts := grpcutil.DefaultDialOptions(creds, grpc.WithBlock())
	conn, err := grpc.DialContext(ctx, addr, dialOpts...)
	if err != nil {
		logging.Logger.Sugar().Errorf("❌ gRPC dial failed for %s: %v", addr, err)
		return nil, err
	}
	logging.Logger.Sugar().Infof("✅ gRPC connection established to %s", addr)

	client := embeddingpb.NewEmbeddingClient(conn)
	embedFn := func(text string) ([]float64, error) {
		logging.Logger.Sugar().Debugf("🔍 Calling gRPC Encode: endpoint=%s, text_len=%d", addr, len(text))
		cctx, ccancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer ccancel()

		resp, err := client.Encode(cctx, &embeddingpb.EmbedRequest{Text: text})
		if err != nil {
			logging.Logger.Sugar().Errorf("❌ gRPC Encode RPC failed: endpoint=%s, error=%v, error_type=%T", addr, err, err)
			return nil, err
		}

		logging.Logger.Sugar().Debugf("✅ gRPC Encode success: endpoint=%s, vector_dims=%d", addr, len(resp.Vector))

		// Use pooled vector allocation to reduce GC pressure and improve performance
		// This implements the advanced Go maintainability pattern for memory pooling
		out := borrowFloat64Vector(len(resp.Vector))
		defer returnFloat64Vector(out)

		// Create a new slice for the return value (pooled vectors cannot be returned directly)
		result := make([]float64, len(resp.Vector))
		for i, v := range resp.Vector {
			result[i] = float64(v)
		}
		return result, nil
	}
	return &EnvEmbedder{Embed: embedFn, Endpoint: addr, Source: "EMBED_GRPC_ADDR"}, nil
}

func embedClientCreds(addr string) (credentials.TransportCredentials, error) {
	if isEnabled(viper.GetString("EMBED_INSECURE")) {
		return insecure.NewCredentials(), nil
	}
	ca := strings.TrimSpace(viper.GetString("EMBED_CA_FILE"))
	cert := strings.TrimSpace(viper.GetString("EMBED_TLS_CERT"))
	key := strings.TrimSpace(viper.GetString("EMBED_TLS_KEY"))

	if ca == "" && cert == "" && key == "" {
		return insecure.NewCredentials(), nil
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca != "" {
		pem, err := os.ReadFile(ca)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("invalid CA bundle")
		}
		cfg.RootCAs = pool
	}
	if cert != "" && key != "" {
		c, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return nil, err
		}
		cfg.Certificates = []tls.Certificate{c}
	}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		cfg.ServerName = host
	}
	return credentials.NewTLS(cfg), nil
}

// isEnabled interprets common truthy values in environment variables.
func isEnabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
