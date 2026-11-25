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

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type testServer struct {
	embeddingpb.UnimplementedEmbeddingServer
}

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
	testutil.AssertNoError(t, err, "listen on TCP")
	gs := grpc.NewServer(grpc.Creds(insecure.NewCredentials()))
	embeddingpb.RegisterEmbeddingServer(gs, &testServer{})
	go func() { _ = gs.Serve(lis) }()
	return lis.Addr().String(), func() { gs.Stop() }
}

func TestSelectEmbedderPrefersGRPC(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GRPC Server")
	addr, stop := startTestGRPC(t)
	defer stop()
	t.Setenv("EMBED_GRPC_ADDR", addr)
	t.Setenv("EMBED_INSECURE", "1")
	logger.SectionEnd("Setup GRPC Server")

	logger.SectionStart("Select Embedder")
	emb, err := SelectEmbedder()
	testutil.AssertNoError(t, err, "select embedder")
	testutil.AssertTrue(t, emb != nil && emb.Embed != nil, "embedder is not nil")
	logger.SectionEnd("Select Embedder")

	logger.SectionStart("Test Embedding")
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
		logger.Success("Embedding completed within timeout")
	case <-time.After(3 * time.Second):
		testutil.AssertTrue(t, false, "embed completed within timeout")
	}

	testutil.AssertNoError(t, e, "embed operation")
	testutil.AssertEqual(t, 3, len(vec), "vector dimensions")
	testutil.AssertEqual(t, 3.0, vec[0], "first vector component")
	testutil.AssertEqual(t, 4.0, vec[1], "second vector component")
	testutil.AssertEqual(t, 5.0, vec[2], "third vector component")
	logger.SectionEnd("Test Embedding")

	logger.SectionStart("Validate Environment")
	testutil.AssertEqual(t, addr, os.Getenv("EMBED_GRPC_ADDR"), "environment variable propagation")
	logger.Success("All validations passed")
	logger.SectionEnd("Validate Environment")
}
