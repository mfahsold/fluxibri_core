package main

import (
	"context"
	"net"
	"testing"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

func startServer(t *testing.T) (*grpc.ClientConn, func()) {
	t.Helper()
	l := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	nrSvc := noderegistry.NewService()
	srv, err := newServer(nrSvc.Registry())
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	pb.RegisterLLMServiceServer(s, srv)
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestPing(t *testing.T) {
	conn, cleanup := startServer(t)
	defer cleanup()
	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Ping(context.Background(), &pb.PingRequest{})
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if resp.GetMsg() != "pong" {
		t.Fatalf("unexpected reply %v", resp.GetMsg())
	}
}
