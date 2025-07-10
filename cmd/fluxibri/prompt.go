package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/logging"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func newPromptCmd() *cobra.Command {
	var stream bool
	var translateQuery bool = envBool("AUTO_TRANSLATE", true)
	cmd := &cobra.Command{
		Use:   "prompt <text>",
		Short: "Send a prompt to the orchestrator",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := args[0]
			addr := os.Getenv("ORCHESTRATOR_ADDR")
			if addr == "" {
				host := os.Getenv("ORCHESTRATOR_HOST")
				if host == "" {
					host = "localhost"
				}
				port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
				if port == "" {
					port = "9000"
				}
				addr = host + ":" + port
			}
			opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
			if logging.GRPCEnabled() {
				opts = append(opts,
					grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
					grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
				)
			}
			conn, err := grpc.Dial(addr, opts...)
			if err != nil {
				return err
			}
			defer conn.Close()
			client := pb.NewLLMServiceClient(conn)
			ctx := context.Background()
			req := &pb.GenerateRequest{Prompt: prompt, Translate: translateQuery}
			if stream {
				s, err := client.GenerateStream(ctx, req)
				if err != nil {
					return err
				}
				for {
					res, err := s.Recv()
					if err != nil {
						return err
					}
					fmt.Print(res.GetOutputText())
					if res.GetEos() {
						fmt.Println()
						break
					}
				}
				return nil
			}
			res, err := client.Generate(ctx, req)
			if err != nil {
				return err
			}
			fmt.Println(res.GetOutputText())
			return nil
		},
	}
	cmd.Flags().BoolVar(&stream, "stream", false, "stream tokens as they arrive")
	cmd.Flags().BoolVar(&translateQuery, "translate", translateQuery, "translate query before retrieval")
	return cmd
}
