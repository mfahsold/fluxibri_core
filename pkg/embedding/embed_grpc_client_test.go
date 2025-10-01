//go:build embed_grpc

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
    "context"
    "net"
    "os"
    "testing"
    "time"

    embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

type testServer struct{ embeddingpb.UnimplementedEmbeddingServer }

func (s *testServer) Encode(ctx context.Context, req *embeddingpb.EmbedRequest) (*embeddingpb.EmbedResponse, error) {
    // Deterministic tiny vector based on len(text)
    n := float32(len(req.GetText()))
    return &embeddingpb.EmbedResponse{Vector: []float32{n, n + 1, n + 2}}, nil
}

func (s *testServer) BatchEncode(ctx context.Context, req *embeddingpb.BatchEmbedRequest) (*embeddingpb.BatchEmbedResponse, error) {
    out := make([]*embeddingpb.EmbedResponse, len(req.Texts))
    for i, t := range req.Texts {
        r, _ := s.Encode(ctx, &embeddingpb.EmbedRequest{Text: t})
        out[i] = r
    }
    return &embeddingpb.BatchEmbedResponse{Outputs: out}, nil
}

func startTestGRPC(t *testing.T) (addr string, cleanup func()) {
    t.Helper()
    lis, err := net.Listen("tcp", "127.0.0.1:0")
    if err != nil { t.Fatalf("listen: %v", err) }
    gs := grpc.NewServer(grpc.Creds(insecure.NewCredentials()))
    embeddingpb.RegisterEmbeddingServer(gs, &testServer{})
    go func() { _ = gs.Serve(lis) }()
    return lis.Addr().String(), func() { gs.Stop() }
}

func TestSelectEmbedderPrefersGRPC(t *testing.T) {
    addr, stop := startTestGRPC(t)
    defer stop()
    t.Setenv("EMBED_GRPC_ADDR", addr)
    t.Setenv("EMBED_INSECURE", "1")

    emb, err := SelectEmbedder()
    if err != nil { t.Fatalf("select: %v", err) }
    if emb == nil || emb.Embed == nil { t.Fatal("nil embedder") }

    // Small timeout to avoid hanging tests
    done := make(chan struct{})
    var vec []float64
    var e error
    go func() {
        vec, e = emb.Embed("abc")
        close(done)
    }()
    select {
    case <-done:
    case <-time.After(3 * time.Second):
        t.Fatal("embed timeout")
    }

    if e != nil { t.Fatalf("embed: %v", e) }
    if len(vec) != 3 { t.Fatalf("want 3 dims, got %d", len(vec)) }
    if vec[0] != 3 || vec[1] != 4 || vec[2] != 5 {
        t.Fatalf("unexpected vector: %#v", vec)
    }
    if got := os.Getenv("EMBED_GRPC_ADDR"); got != addr { t.Fatalf("env not propagated: %q != %q", got, addr) }
}

