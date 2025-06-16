package noderegistry

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

func startTestServer(t *testing.T, nodesFile string) (*grpc.ClientConn, func()) {
	t.Helper()
	l := bufconn.Listen(bufSize)
	os.Setenv("NODES_FILE", nodesFile)
	s := grpc.NewServer()
	svc := NewService()
	pb.RegisterNodeRegistryServer(s, svc)
	go func() {
		_ = s.Serve(l)
	}()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("failed to dial bufnet: %v", err)
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
		svc.Close()
	}
	return conn, cleanup
}

func TestServiceRegisterAndList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	if err != nil {
		t.Fatalf("RegisterNode: %v", err)
	}
	resp, err := client.ListNodes(context.Background(), &pb.ListNodesRequest{})
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	if len(resp.GetNodes()) != 1 {
		t.Fatalf("expected 1 node, got %v", resp.GetNodes())
	}
	n := resp.GetNodes()[0]
	if n.GetName() != "n1" || n.GetIp() != "192.168.0.2" || n.GetMac() != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("unexpected node %+v", n)
	}
}

func TestServiceInvalidIP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "bad", Ip: "999.1.1.1", Mac: "AA:BB:CC:DD:EE:FF"})
	if err == nil {
		t.Fatalf("expected error")
	}
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
}

func TestServiceHeartbeat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	if err != nil {
		t.Fatalf("RegisterNode: %v", err)
	}
	hb, err := client.Heartbeat(context.Background(), &pb.NodeHeartbeatRequest{Name: "n1"})
	if err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	if !hb.GetOk() {
		t.Fatalf("expected true")
	}
	missing, err := client.Heartbeat(context.Background(), &pb.NodeHeartbeatRequest{Name: "missing"})
	if err != nil {
		t.Fatalf("Heartbeat missing: %v", err)
	}
	if missing.GetOk() {
		t.Fatalf("expected false for missing node")
	}
}
