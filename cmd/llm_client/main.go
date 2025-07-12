package main

import (
	"context"
	"io"
	"log"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/llm"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	stream, err := client.Generate(context.Background(), &pb.LLMRequest{JobId: "1", Prompt: "hello world"})
	if err != nil {
		log.Fatalf("generate: %v", err)
	}
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatalf("recv: %v", err)
		}
		log.Printf("token: %s", resp.GetContent())
	}
}
