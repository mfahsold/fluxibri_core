package simpleworker

import (
	"context"
	"os"
	"testing"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type dummyRegistry struct{ req *pb.RegisterNodeRequest }

func (d *dummyRegistry) RegisterNode(ctx context.Context, in *pb.RegisterNodeRequest, opts ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	d.req = in
	return &pb.RegisterNodeReply{Ok: true}, nil
}
func (d *dummyRegistry) ListNodes(context.Context, *pb.ListNodesRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (d *dummyRegistry) Heartbeat(context.Context, *pb.NodeHeartbeatRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, nil
}
func (d *dummyRegistry) ActiveSince(context.Context, *pb.ActiveSinceRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, nil
}
func (d *dummyRegistry) UpdateHardwareInfo(context.Context, *pb.UpdateHardwareInfoRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, nil
}
func (d *dummyRegistry) GetHardwareInfo(context.Context, *pb.GetHardwareInfoRequest, ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, nil
}
func (d *dummyRegistry) ListHardwareInfo(context.Context, *pb.ListHardwareInfoRequest, ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	return nil, nil
}
func (d *dummyRegistry) DeleteNode(context.Context, *pb.DeleteNodeRequest, ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, nil
}

func TestRegisterNode(t *testing.T) {
	d := &dummyRegistry{}
	os.Setenv("NODE_IP", "1.2.3.4")
	registerNode(context.Background(), d, "node")
	if d.req == nil || d.req.GetName() != "node" || d.req.GetIp() != "1.2.3.4" {
		t.Fatalf("unexpected request: %+v", d.req)
	}
}
