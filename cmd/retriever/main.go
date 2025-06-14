package main

import (
	"log"
	"net"
	"os"

	"github.com/mfahsold/llm_local/pkg/retriever"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

func main() {
	port := os.Getenv("RETRIEVER_PORT")
	if port == "" {
		port = "9001"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer()
	pb.RegisterRetrieverServer(s, retriever.NewService())
	log.Printf("retriever listening on %s", lis.Addr())
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
