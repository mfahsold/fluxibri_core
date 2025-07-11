package workerutil

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type errClient struct{}

func (errClient) RegisterNode(context.Context, *pb.RegisterNodeRequest, ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	return nil, nil
}
func (errClient) ListNodes(context.Context, *pb.ListNodesRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (errClient) Heartbeat(context.Context, *pb.NodeHeartbeatRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, errors.New("boom")
}
func (errClient) ActiveSince(context.Context, *pb.ActiveSinceRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (errClient) UpdateHardwareInfo(context.Context, *pb.UpdateHardwareInfoRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, nil
}
func (errClient) GetHardwareInfo(context.Context, *pb.GetHardwareInfoRequest, ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, nil
}
func (errClient) ListHardwareInfo(context.Context, *pb.ListHardwareInfoRequest, ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	return nil, nil
}
func (errClient) DeleteNode(context.Context, *pb.DeleteNodeRequest, ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, nil
}

func TestStartHeartbeatLogs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var buf bytes.Buffer
	oldOut := log.Writer()
	oldFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	}()

	StartHeartbeat(ctx, errClient{}, "n1", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if !strings.Contains(buf.String(), "heartbeat error") {
		t.Fatalf("expected log entry, got %q", buf.String())
	}
}
