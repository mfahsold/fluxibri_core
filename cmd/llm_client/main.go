// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"io"
	"log"
	"time"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/llm"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

func main() {
	keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second}
	conn, err := grpc.Dial("localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keep),
	)
	if err != nil {
		log.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := client.Generate(c, &pb.LLMRequest{JobId: "1", Prompt: "hello world"})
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
