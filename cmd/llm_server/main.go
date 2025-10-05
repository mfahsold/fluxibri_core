// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"log"
	"net"
	"strings"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/llm"
	"google.golang.org/grpc"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

// server implements the LLMService defined in llm.proto.
type server struct {
	pb.UnimplementedLLMServiceServer
}

func (server) Generate(req *pb.LLMRequest, stream pb.LLMService_GenerateServer) error {
	words := strings.Split(req.GetPrompt(), " ")
	for _, w := range words {
		resp := &pb.LLMResponse{JobId: req.GetJobId(), Content: w}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	opts := []grpc.ServerOption{
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    config.GRPCKeepaliveTime(),
			Timeout: config.GRPCKeepaliveTimeout(),
		}),
	}
	s := grpc.NewServer(opts...)
	pb.RegisterLLMServiceServer(s, server{})

	// Register gRPC health check
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	log.Println("llm server listening on :50051")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
