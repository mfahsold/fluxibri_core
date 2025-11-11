// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Build timestamp: 2025-10-15 20:45 - Add extensive debug logging: TCP accepts, TLS handshakes, client cert details
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/retriever"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/reflection"

	embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
)

// loggingListener wraps net.Listener to log incoming TCP connections
type loggingListener struct {
	net.Listener
	logger interface {
		Infof(template string, args ...any)
		Debugf(template string, args ...any)
	}
}

// loggingConn wraps net.Conn to log connection lifecycle
type loggingConn struct {
	net.Conn
	logger interface {
		Debugf(template string, args ...any)
	}
	remoteAddr string
}

func (l *loggingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	l.logger.Infof("🔌 TCP connection accepted: remote=%s, local=%s", conn.RemoteAddr(), conn.LocalAddr())

	return &loggingConn{
		Conn:       conn,
		logger:     l.logger,
		remoteAddr: conn.RemoteAddr().String(),
	}, nil
}

func (c *loggingConn) Close() error {
	c.logger.Debugf("🔌 TCP connection closing: remote=%s", c.remoteAddr)
	return c.Conn.Close()
}

func RunE() error {
	// Load configuration via Viper
	if err := cfgpkg.LoadAll(); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	if addr, err := metrics.Start(":"+cfgpkg.PrometheusPort(), nil); err != nil {
		logging.Logger.Sugar().Warnf("metrics exporter failed to start: %v", err)
	} else {
		logging.Logger.Sugar().Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logging.Logger.Sugar().Warnf("metrics exporter shutdown error: %v", stopErr)
			}
		}()
	}

	// Validate critical embedding configuration early (fail-fast on misconfiguration)
	if err := cfgpkg.ValidateEmbeddingConfig(); err != nil {
		logging.Logger.Sugar().Errorf("❌ Embedding configuration validation failed: %v", err)
		logging.Logger.Sugar().Error("Please check EMBED_GRPC_ADDR, EMBED_INSECURE, or WARP_EMBED_ENDPOINT environment variables")
		return fmt.Errorf("embedding config validation: %w", err)
	}

	tlsCert := flag.String("tls-cert", "", "TLS certificate for the gRPC server")
	tlsKey := flag.String("tls-key", "", "TLS key for the gRPC server")
	clientCA := flag.String("client-ca", "", "Client CA certificate for mTLS")
	flag.Parse()

	// Helper: Get TLS config from flag or viper (env vars take precedence over flags)
	getTLSConfig := func(flagVal *string, envKey string) string {
		if envVal := viper.GetString(envKey); envVal != "" {
			return envVal
		}
		if *flagVal != "" {
			return *flagVal
		}
		return ""
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	port := cfgpkg.GetStringWithFallback("RETRIEVER_PORT", "9001")
	// CRITICAL: Use tcp4 network to force IPv4-only binding. Plain "tcp" can bind to IPv6 in dual-stack systems.
	rawLis, err := net.Listen("tcp4", "0.0.0.0:"+port)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	// Wrap listener to log incoming TCP connections
	lis := &loggingListener{
		Listener: rawLis,
		logger:   logging.Logger.Sugar(),
	}
	logging.Logger.Sugar().Infof("📡 Listening on %s (wrapped with connection logging)", lis.Addr())

	var opts []grpc.ServerOption
	// TLS config: environment variables (GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE) take precedence over flags
	tlsCertPath := getTLSConfig(tlsCert, "GRPC_CERT_FILE")
	tlsKeyPath := getTLSConfig(tlsKey, "GRPC_KEY_FILE")
	clientCAPath := getTLSConfig(clientCA, "GRPC_CA_FILE")

	logging.Logger.Sugar().Debugf("🔍 TLS configuration check: cert=%s, key=%s, ca=%s", tlsCertPath, tlsKeyPath, clientCAPath)

	if tlsCertPath != "" && tlsKeyPath != "" {
		var creds credentials.TransportCredentials
		if clientCAPath != "" {
			logging.Logger.Sugar().Infof("🔐 Loading mTLS configuration: cert=%s, key=%s, ca=%s", tlsCertPath, tlsKeyPath, clientCAPath)

			// Load server certificate
			cert, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				logging.Logger.Sugar().Errorf("❌ Failed to load server certificate: %v", err)
				return fmt.Errorf("load tls cert: %w", err)
			}
			logging.Logger.Sugar().Debugf("✅ Server certificate loaded: %d certificates in chain", len(cert.Certificate))

			// Load CA certificate for client verification
			caPEM, err := os.ReadFile(clientCAPath)
			if err != nil {
				logging.Logger.Sugar().Errorf("❌ Failed to read client CA file: %v", err)
				return fmt.Errorf("read client ca: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				logging.Logger.Sugar().Errorf("❌ Failed to parse client CA PEM")
				return fmt.Errorf("parse client ca")
			}
			logging.Logger.Sugar().Infof("✅ Client CA loaded - requiring and verifying client certificates")

			tlsConfig := &tls.Config{
				Certificates: []tls.Certificate{cert},
				ClientCAs:    pool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
				MinVersion:   tls.VersionTLS12,
			}
			// Add TLS connection state callback for debugging
			tlsConfig.VerifyConnection = func(cs tls.ConnectionState) error {
				logging.Logger.Sugar().Infof("🔐 TLS handshake incoming: server_name=%q, peer_certs=%d, cipher=%s, version=%s, alpn=%q",
					cs.ServerName, len(cs.PeerCertificates),
					tls.CipherSuiteName(cs.CipherSuite),
					tlsVersionName(cs.Version),
					cs.NegotiatedProtocol)

				if len(cs.PeerCertificates) == 0 {
					logging.Logger.Sugar().Errorf("❌ TLS handshake failed: no client certificate provided")
					return fmt.Errorf("no client certificate")
				}

				clientCert := cs.PeerCertificates[0]
				logging.Logger.Sugar().Infof("✅ TLS handshake successful: client_cn=%s, client_org=%v, issuer_cn=%s, not_before=%v, not_after=%v",
					clientCert.Subject.CommonName,
					clientCert.Subject.Organization,
					clientCert.Issuer.CommonName,
					clientCert.NotBefore,
					clientCert.NotAfter)
				logging.Logger.Sugar().Debugf("📋 Client cert details: ExtKeyUsage=%v, KeyUsage=%v, IsCA=%v",
					clientCert.ExtKeyUsage, clientCert.KeyUsage, clientCert.IsCA)

				return nil
			}
			creds = credentials.NewTLS(tlsConfig)
		} else {
			var err error
			creds, err = credentials.NewServerTLSFromFile(tlsCertPath, tlsKeyPath)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
		}
		opts = append(opts, grpc.Creds(creds))
		logging.Logger.Sugar().Infof("TLS enabled - cert: %s", tlsCertPath)
	} else {
		opts = append(opts, grpc.Creds(insecure.NewCredentials()))
	}

	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.ChainUnaryInterceptor(
				func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
					// Log TLS peer info for debugging
					if p, ok := peer.FromContext(ctx); ok {
						if p.AuthInfo != nil {
							logging.Logger.Sugar().Debugf("📞 Incoming RPC: method=%s, peer=%s, auth_type=%s", info.FullMethod, p.Addr, p.AuthInfo.AuthType())
						} else {
							logging.Logger.Sugar().Warnf("⚠️ Incoming RPC without auth: method=%s, peer=%s", info.FullMethod, p.Addr)
						}
					}
					return handler(ctx, req)
				},
				logging.UnaryServerInterceptor,
				grpcprometheus.UnaryServerInterceptor,
			),
			grpc.ChainStreamInterceptor(logging.StreamServerInterceptor, grpcprometheus.StreamServerInterceptor),
		)
	} else {
		opts = append(opts,
			grpc.ChainUnaryInterceptor(grpcprometheus.UnaryServerInterceptor),
			grpc.ChainStreamInterceptor(grpcprometheus.StreamServerInterceptor),
		)
	}
	opts = append(opts, grpc.KeepaliveParams(keepalive.ServerParameters{
		Time:    cfgpkg.GRPCKeepaliveTime(),
		Timeout: cfgpkg.GRPCKeepaliveTimeout(),
	}))
	s := grpc.NewServer(opts...)
	pb.RegisterRetrieverServer(s, retriever.NewService())
	embeddingpb.RegisterEmbeddingServer(s, retriever.NewService())

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	reflection.Register(s)

	logging.Logger.Sugar().Infof("retriever listening on %s", lis.Addr())

	// Start gRPC server in goroutine with detailed logging
	serverStarted := make(chan error, 1)
	go func() {
		logging.Logger.Sugar().Infof("🚀 Starting gRPC server goroutine...")
		serverStarted <- nil // Signal that goroutine started
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logging.Logger.Sugar().Fatalf("❌ gRPC server failed: %v", err)
		}
		logging.Logger.Sugar().Infof("✅ gRPC server stopped gracefully")
	}()

	// Wait for server goroutine to start
	if err := <-serverStarted; err != nil {
		return fmt.Errorf("server goroutine failed to start: %w", err)
	}
	logging.Logger.Sugar().Infof("✅ gRPC server accepting connections")

	<-ctx.Done()
	logging.Logger.Sugar().Infof("shutdown signal received")
	stopGRPCServerWithTimeout(s, 10*time.Second, 5*time.Second)
	return nil
}

func tlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS10:
		return "TLS1.0"
	case tls.VersionTLS11:
		return "TLS1.1"
	case tls.VersionTLS12:
		return "TLS1.2"
	case tls.VersionTLS13:
		return "TLS1.3"
	default:
		return fmt.Sprintf("Unknown(0x%04x)", version)
	}
}

func stopGRPCServerWithTimeout(s *grpc.Server, grace, force time.Duration) {
	done := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		return
	case <-time.After(grace):
		logging.Logger.Sugar().Warnf("graceful shutdown exceeded %s; forcing stop", grace)
		s.Stop()
	}
	select {
	case <-done:
	case <-time.After(force):
		logging.Logger.Sugar().Warnf("gRPC server still stopping after extra %s", force)
	}
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
