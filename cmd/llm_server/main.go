package main

import (
	"log"
	"net"
	"strings"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/llm"
	"google.golang.org/grpc"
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
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, server{})
	log.Println("llm server listening on :50051")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
