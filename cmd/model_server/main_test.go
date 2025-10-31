// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"net"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestGenerate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		testutil.AssertNoError(t, err, "listen")
	}
	srv := grpc.NewServer()
	pb.RegisterLLMServiceServer(srv, server{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		testutil.AssertNoError(t, err, "dial")
	}
	defer func() { _ = conn.Close() }()

	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Generate(context.Background(), &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		testutil.AssertNoError(t, err, "generate")
	}
	testutil.AssertEqual(t, resp.GetOutputText(), "ok", "unexpected output")
}
