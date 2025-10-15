// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/retriever"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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

func RunE() error {
	// Load configuration via Viper
	if err := cfgpkg.LoadAll(); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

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
	// CRITICAL: Use 0.0.0.0 to listen on IPv4. Plain ":port" only binds to IPv6 in some Docker configs
	lis, err := net.Listen("tcp", "0.0.0.0:"+port)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	var opts []grpc.ServerOption
	// TLS config: environment variables (GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE) take precedence over flags
	tlsCertPath := getTLSConfig(tlsCert, "GRPC_CERT_FILE")
	tlsKeyPath := getTLSConfig(tlsKey, "GRPC_KEY_FILE")
	clientCAPath := getTLSConfig(clientCA, "GRPC_CA_FILE")

	if tlsCertPath != "" && tlsKeyPath != "" {
		var creds credentials.TransportCredentials
		if clientCAPath != "" {
			logging.Logger.Sugar().Infof("🔐 Loading mTLS configuration: cert=%s, key=%s, ca=%s", tlsCertPath, tlsKeyPath, clientCAPath)
			cert, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				return fmt.Errorf("load tls cert: %w", err)
			}
			caPEM, err := os.ReadFile(clientCAPath)
			if err != nil {
				return fmt.Errorf("read client ca: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse client ca")
			}
			logging.Logger.Sugar().Infof("✅ mTLS configured successfully - requiring client certificates")
			creds = credentials.NewTLS(&tls.Config{
				Certificates: []tls.Certificate{cert},
				ClientCAs:    pool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
			})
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
				func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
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

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logging.Logger.Sugar().Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	logging.Logger.Sugar().Infof("shutdown signal received")
	stopGRPCServerWithTimeout(s, 10*time.Second, 5*time.Second)
	return nil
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
