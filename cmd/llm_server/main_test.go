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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	testutil.AssertNoError(t, err, "dial connection")
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestGenerate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	conn, cleanup := startTestServer(t)
	defer cleanup()
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Initialize Client")
	client := pb.NewLLMServiceClient(conn)
	stream, err := client.Generate(context.Background(), &pb.LLMRequest{JobId: "1", Prompt: "hello world"})
	testutil.AssertNoError(t, err, "generate stream")
	logger.SectionEnd("Initialize Client")

	logger.SectionStart("Receive Stream")
	var got []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		testutil.AssertNoError(t, err, "receive from stream")
		got = append(got, resp.GetContent())
	}
	logger.SectionEnd("Receive Stream")

	logger.SectionStart("Validate Results")
	expected := []string{"hello", "world"}
	testutil.AssertEqual(t, len(expected), len(got), "response count")
	for i, v := range expected {
		testutil.AssertEqual(t, v, got[i], "response content")
	}
	logger.Success("All validations passed")
	logger.SectionEnd("Validate Results")
}
