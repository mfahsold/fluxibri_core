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

    embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
    "github.com/mfahsold/fluxibri_core/pkg/embedding"
    llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
    "github.com/mfahsold/fluxibri_core/pkg/logging"
    health "google.golang.org/grpc/health"
    healthpb "google.golang.org/grpc/health/grpc_health_v1"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials"
    "google.golang.org/grpc/credentials/insecure"
)

type server struct{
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
    for i, v := range vec64 { out[i] = float32(v) }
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
        if err != nil { return nil, err }
        pool := x509.NewCertPool()
        if !pool.AppendCertsFromPEM(pem) { return nil, fmt.Errorf("invalid CA") }
        cfg.ClientCAs = pool
    }
    if cert != "" && key != "" {
        c, err := tls.LoadX509KeyPair(cert, key)
        if err != nil { return nil, err }
        cfg.Certificates = []tls.Certificate{c}
    }
    host, _, _ := net.SplitHostPort(addr)
    if host == "" { host = "localhost" }
    cfg.ServerName = host
    return credentials.NewTLS(cfg), nil
}

func decideBackend() (func(string)([]float64,error), error) {
    // Prefer llama-server when explicitly selected
    if strings.ToLower(strings.TrimSpace(os.Getenv("FLUXIBRI_BACKEND"))) == "llama-server" {
        svc, err := llmservice.NewFromEnv("")
        if err == nil {
            return svc.Embed, nil
        }
        logging.Logger.Sugar().Warnf("embed_server: llama-service init failed: %v", err)
    }
    // Fallback to HTTP phi-mini
    httpEmb := embedding.NewFromEnv()
    return func(text string) ([]float64, error) { return httpEmb.Embed(text) }, nil
}

func main() {
    _ = logging.InitFromEnv("info")
    defer logging.Shutdown()

    var addr, ca, cert, key string
    var insecureFlag bool
    flag.StringVar(&addr, "addr", ":8125", "listen address")
    flag.BoolVar(&insecureFlag, "insecure", false, "disable TLS (plaintext)")
    flag.StringVar(&ca, "ca", "", "CA file")
    flag.StringVar(&cert, "cert", "", "TLS certificate")
    flag.StringVar(&key, "key", "", "TLS key")
    flag.Parse()

    embFn, err := decideBackend()
    if err != nil { logging.Logger.Sugar().Fatal(err) }

    var sopts []grpc.ServerOption
    if creds, err := loadCreds(addr, ca, cert, key, insecureFlag); err == nil {
        sopts = append(sopts, grpc.Creds(creds))
    } else {
        logging.Logger.Sugar().Fatalf("TLS setup failed: %v", err)
    }
    gs := grpc.NewServer(sopts...)
    srv := &server{embed: embFn}
    embeddingpb.RegisterEmbeddingServer(gs, srv)
    hs := health.NewServer()
    healthpb.RegisterHealthServer(gs, hs)

    lis, err := net.Listen("tcp", addr)
    if err != nil { logging.Logger.Sugar().Fatal(err) }
    logging.Logger.Sugar().Infof("embedding gRPC listening on %s", addr)
    if err := gs.Serve(lis); err != nil {
        logging.Logger.Sugar().Fatal(err)
    }
}
