package main

import (
	"context"
	"log"
	"net"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	otelgrpc "go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

type server struct {
	pb.UnimplementedLLMServiceServer
}

func (server) Generate(context.Context, *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	return &pb.GenerateResponse{OutputText: "ok", Eos: true}, nil
}

func (server) GenerateStream(*pb.GenerateRequest, pb.LLMService_GenerateStreamServer) error {
	return nil
}

func (server) Ping(context.Context, *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

func (server) WakeWorker(context.Context, *pb.WakeWorkerRequest) (*pb.WakeWorkerReply, error) {
	return &pb.WakeWorkerReply{Awake: true}, nil
}

func (server) SetEnergyMode(context.Context, *pb.SetEnergyModeRequest) (*pb.SetEnergyModeReply, error) {
	return &pb.SetEnergyModeReply{Ok: true}, nil
}

func main() {
	lis, err := net.Listen("tcp", ":8081")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	g := grpc.NewServer(
		grpc.ChainUnaryInterceptor(otelgrpc.UnaryServerInterceptor()),
		grpc.ChainStreamInterceptor(otelgrpc.StreamServerInterceptor()),
	)
	pb.RegisterLLMServiceServer(g, server{})
	log.Printf("model server listening on %s", lis.Addr())
	if err := g.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
