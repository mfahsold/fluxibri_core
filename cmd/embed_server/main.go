//go:build embed_grpc

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type server struct {
	embeddingpb.UnimplementedEmbeddingServer
	embed func(string) ([]float64, error)
}

func (s *server) Encode(_ context.Context, req *embeddingpb.EmbedRequest) (*embeddingpb.EmbedResponse, error) {
	if s.embed == nil {
		return nil, fmt.Errorf("embed backend not configured")
	}
	vec64, err := s.embed(req.GetText())
	if err != nil {
		return nil, err
	}
	out := make([]float32, len(vec64))
	for i, v := range vec64 {
		out[i] = float32(v)
	}
	return &embeddingpb.EmbedResponse{Vector: out}, nil
}

func (s *server) BatchEncode(ctx context.Context, req *embeddingpb.BatchEmbedRequest) (*embeddingpb.BatchEmbedResponse, error) {
	res := &embeddingpb.BatchEmbedResponse{Outputs: make([]*embeddingpb.EmbedResponse, len(req.Texts))}
	for i, t := range req.Texts {
		v, err := s.Encode(ctx, &embeddingpb.EmbedRequest{Text: t})
		if err != nil {
			return nil, err
		}
		res.Outputs[i] = v
	}
	return res, nil
}

type embedProvider struct {
	fn    func(string) ([]float64, error)
	close func() error
}

var ErrONNXUnavailable = fmt.Errorf("onnx backend not available in this build")

func loadCreds(addr, ca, cert, key string, insecureFlag bool) (credentials.TransportCredentials, error) {
	if insecureFlag {
		return insecure.NewCredentials(), nil
	}
	if cert == "" && key == "" && ca == "" {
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
			return nil, fmt.Errorf("invalid CA")
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		cfg.RootCAs = pool
	}
	if cert != "" && key != "" {
		c, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return nil, err
		}
		cfg.Certificates = []tls.Certificate{c}
	}
	return credentials.NewTLS(cfg), nil
}

func decideBackend(modelPath string) (*embedProvider, error) {
	backend := strings.ToLower(strings.TrimSpace(viper.GetString("FLUXIBRI_BACKEND")))
	if backend == "" {
		backend = "llama.cpp"
	}

	logging.Logger.Sugar().Infof("🔧 embed_server backend selection: requested=%s, modelPath=%s", backend, modelPath)

	onnxRequested := modelPath != "" || strings.TrimSpace(viper.GetString("EMBED_ONNX_MODEL")) != "" || strings.TrimSpace(viper.GetString("ONNX_MODEL_PATH")) != "" || backend == "onnx"
	if onnxRequested {
		logging.Logger.Sugar().Infof("🔍 Attempting ONNX backend: modelPath=%s, EMBED_ONNX_MODEL=%s, ONNX_MODEL_PATH=%s",
			modelPath,
			viper.GetString("EMBED_ONNX_MODEL"),
			viper.GetString("ONNX_MODEL_PATH"))
		if provider, err := newONNXProvider(modelPath); err == nil {
			logging.Logger.Sugar().Info("✅ embed_server: using ONNX runtime backend")
			return provider, nil
		} else {
			if backend == "onnx" {
				logging.Logger.Sugar().Errorf("❌ ONNX backend REQUIRED but failed: %v", err)
				logging.Logger.Sugar().Warn("⚠️  ONNX backend unavailable, falling back to other backends")
			} else {
				logging.Logger.Sugar().Warnf("⚠️  ONNX backend attempted but failed (will try other backends): %v", err)
			}
		}
	}

	if backend == "llama-server" {
		logging.Logger.Sugar().Infof("🔍 Attempting llama-server backend: LLAMA_SERVER_ENDPOINT=%s", viper.GetString("LLAMA_SERVER_ENDPOINT"))
		svc, err := llmservice.NewFromEnv("")
		if err == nil {
			logging.Logger.Sugar().Info("✅ embed_server: using llama-server backend")
			return &embedProvider{fn: svc.Embed, close: svc.Close}, nil
		}
		logging.Logger.Sugar().Errorf("❌ llama-server backend failed: %v", err)
	}

	if backend == "ollama" {
		logging.Logger.Sugar().Infof("🔍 Attempting Ollama backend: url=%s, model=%s",
			viper.GetString("OLLAMA_URL"),
			viper.GetString("OLLAMA_EMBED_MODEL"))
		ollamaSvc := embedding.NewOllamaFromEnv()
		// Test the connection
		_, err := ollamaSvc.Embed("test")
		if err == nil {
			logging.Logger.Sugar().Infof("✅ embed_server: using Ollama backend (model=%s)", ollamaSvc.Model)
			return &embedProvider{fn: ollamaSvc.Embed, close: func() error { return nil }}, nil
		}
		logging.Logger.Sugar().Warnf("⚠️  Ollama backend failed: %v (will try other backends)", err)
	}

	// Fallback to HTTP phi-mini
	httpEndpoint := viper.GetString("WARP_EMBED_ENDPOINT")
	if httpEndpoint == "" {
		httpEndpoint = viper.GetString("PHI_MINI_ENDPOINT")
	}
	if httpEndpoint == "" {
		httpEndpoint = config.GetStringWithFallback("EMBED_HTTP_ENDPOINT", "http://localhost:8123")
	}
	logging.Logger.Sugar().Warnf("⚠️  embed_server: using HTTP phi-mini fallback endpoint=%s (no ONNX/llama-server/Ollama available)", httpEndpoint)
	logging.Logger.Sugar().Warn("💡 To use ONNX: rebuild with '-tags onnx' and set EMBED_ONNX_MODEL")
	logging.Logger.Sugar().Warn("💡 To use llama-server: set FLUXIBRI_BACKEND=llama-server and LLAMA_SERVER_ENDPOINT")
	logging.Logger.Sugar().Warn("💡 To use Ollama: set FLUXIBRI_BACKEND=ollama and OLLAMA_URL")
	httpEmb := embedding.NewFromEnv()
	return &embedProvider{fn: func(text string) ([]float64, error) {
		return httpEmb.Embed(text)
	}}, nil
}

func main() {
	// Load configuration
	if err := config.LoadAll(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	_ = logging.InitFromEnv("info")
	defer logging.Shutdown()

	var addr, ca, cert, key string
	var insecureFlag bool
	var modelPath string
	defaultAddr := config.GetStringWithFallback("EMBED_GRPC_PORT", ":8125")
	flag.StringVar(&addr, "addr", defaultAddr, "listen address")
	flag.BoolVar(&insecureFlag, "insecure", false, "disable TLS (plaintext)")
	flag.StringVar(&ca, "ca", "", "CA file")
	flag.StringVar(&cert, "cert", "", "TLS certificate")
	flag.StringVar(&key, "key", "", "TLS key")
	flag.StringVar(&modelPath, "model", "", "override path to ONNX embedding model")
	flag.Parse()

	provider, err := decideBackend(modelPath)
	if err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
	if provider == nil || provider.fn == nil {
		logging.Logger.Sugar().Fatal("no embedding backend available")
	}
	if provider.close != nil {
		defer func() {
			if err := provider.close(); err != nil {
				logging.Logger.Sugar().Warnf("embed_server: backend close: %v", err)
			}
		}()
	}

	if addr, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		logging.Logger.Sugar().Warnf("metrics exporter failed to start: %v", err)
	} else {
		logging.Logger.Sugar().Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logging.Logger.Sugar().Warnf("metrics exporter shutdown error: %v", stopErr)
			}
		}()
	}

	var sopts []grpc.ServerOption
	if creds, err := loadCreds(addr, ca, cert, key, insecureFlag); err == nil {
		sopts = append(sopts, grpc.Creds(creds))
	} else {
		logging.Logger.Sugar().Fatalf("TLS setup failed: %v", err)
	}
	gs := grpc.NewServer(sopts...)
	srv := &server{embed: provider.fn}
	embeddingpb.RegisterEmbeddingServer(gs, srv)
	hs := health.NewServer()
	healthpb.RegisterHealthServer(gs, hs)

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
	logging.Logger.Sugar().Infof("embedding gRPC listening on %s", addr)
	if err := gs.Serve(lis); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
