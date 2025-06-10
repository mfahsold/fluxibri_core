package main

import (
	"context"
	"log"
	"net"

	"google.golang.org/grpc"

	pb "fluxibri/fluxibri/proto/fluxibri/orchestrator"
	"fluxibri/pkg/noderegistry"
)

type server struct {
	pb.UnimplementedLLMServiceServer
}

func (s *server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

func main() {
	lis, err := net.Listen("tcp", ":9000")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, &server{})
	pb.RegisterNodeRegistryServer(s, noderegistry.NewService())
	log.Printf("gRPC server listening on %s", lis.Addr())
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
