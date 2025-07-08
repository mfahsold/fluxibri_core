package workerutil

import (
	"context"
	"testing"
	"time"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type dummyNR struct{ hb, hw int }

func (d *dummyNR) RegisterNode(context.Context, *pb.RegisterNodeRequest, ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	return nil, nil
}
func (d *dummyNR) ListNodes(context.Context, *pb.ListNodesRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (d *dummyNR) Heartbeat(context.Context, *pb.NodeHeartbeatRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	d.hb++
	return &pb.NodeHeartbeatReply{}, nil
}
func (d *dummyNR) ActiveSince(context.Context, *pb.ActiveSinceRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (d *dummyNR) UpdateHardwareInfo(ctx context.Context, req *pb.UpdateHardwareInfoRequest, _ ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	d.hw++
	return &pb.NodeHeartbeatReply{}, nil
}
func (d *dummyNR) GetHardwareInfo(context.Context, *pb.GetHardwareInfoRequest, ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, nil
}
func (d *dummyNR) ListHardwareInfo(context.Context, *pb.ListHardwareInfoRequest, ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	return nil, nil
}
func (d *dummyNR) DeleteNode(context.Context, *pb.DeleteNodeRequest, ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, nil
}

func TestStartLoops(t *testing.T) {
	d := &dummyNR{}
	ctx, cancel := context.WithCancel(context.Background())
	StartHardwareUpdate(ctx, d, "n", 10*time.Millisecond)
	StartHeartbeat(ctx, d, "n", 10*time.Millisecond)
	time.Sleep(25 * time.Millisecond)
	cancel()
	time.Sleep(10 * time.Millisecond)
	if d.hw == 0 || d.hb == 0 {
		t.Fatalf("no calls: hw=%d hb=%d", d.hw, d.hb)
	}
}
