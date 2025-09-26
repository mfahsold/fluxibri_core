// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/llm"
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
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestGenerate(t *testing.T) {
	conn, cleanup := startTestServer(t)
	defer cleanup()
	client := pb.NewLLMServiceClient(conn)
	stream, err := client.Generate(context.Background(), &pb.LLMRequest{JobId: "1", Prompt: "hello world"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var tokens []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		tokens = append(tokens, resp.GetContent())
	}
	expected := []string{"hello", "world"}
	if len(tokens) != len(expected) {
		t.Fatalf("len mismatch: %v", tokens)
	}
	for i, v := range expected {
		if tokens[i] != v {
			t.Fatalf("got %v want %v", tokens, expected)
		}
	}
}
