// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"io"
	"net"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/llm"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

func startTestServer(t *testing.T) (*grpc.ClientConn, func()) {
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
	var got []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		got = append(got, resp.GetContent())
	}
	expected := []string{"hello", "world"}
	if len(got) != len(expected) {
		t.Fatalf("len mismatch: %v", got)
	}
	for i, v := range expected {
		if got[i] != v {
			t.Fatalf("got %v want %v", got, expected)
		}
	}
}
