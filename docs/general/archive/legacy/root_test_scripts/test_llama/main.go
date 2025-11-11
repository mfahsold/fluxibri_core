//go:build ignore
//go:build ignore
//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package fluxibri

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/llm"
	fluxitestutil "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

type server struct {
	pb.UnimplementedLLMServiceServer
}

func (server) Generate(req *pb.LLMRequest, stream pb.LLMService_GenerateServer) error {
	words := strings.Split(req.GetPrompt(), " ")
	for _, w := range words {
		if err := stream.Send(&pb.LLMResponse{JobId: req.GetJobId(), Content: w}); err != nil {
			return err
		}
	}
	return nil
}

func startTestServer(t *testing.T) (*grpc.ClientConn, func()) {
	t.Helper()
	l := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, server{})
	go func() { _ = s.Serve(l) }()
	dialer := func(context.Context, string) (net.Conn, error) { return l.Dial() }
	conn, err := grpc.DialContext(context.Background(), "bufnet", grpc.WithContextDialer(dialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
	fluxitestutil.AssertNoError(t, err, "grpc dial should succeed")
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestGenerate(t *testing.T) {
	logger := fluxitestutil.NewLogger(t)
	perf := fluxitestutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	conn, cleanup := startTestServer(t)
	defer cleanup()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Test LLM Generation")
	client := pb.NewLLMServiceClient(conn)
	stream, err := client.Generate(context.Background(), &pb.LLMRequest{JobId: "1", Prompt: "hello world"})
	fluxitestutil.AssertNoError(t, err, "Generate RPC call should succeed")

	var tokens []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		fluxitestutil.AssertNoError(t, err, "recv should not error")
		tokens = append(tokens, resp.GetContent())
	}
	expected := []string{"hello", "world"}
	fluxitestutil.AssertEqual(t, len(expected), len(tokens), "token count should match expected")
	for i, v := range expected {
		fluxitestutil.AssertEqual(t, v, tokens[i], "token content should match expected")
	}
	logger.Success("LLM generation test completed successfully")
	logger.SectionEnd("Test LLM Generation")
}
