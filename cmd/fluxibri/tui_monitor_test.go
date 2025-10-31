package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

type stubRedisClient struct {
	pingErr error
	closed  bool
}

func (s *stubRedisClient) Ping(ctx context.Context) error {
	return s.pingErr
}

func (s *stubRedisClient) Close() error {
	s.closed = true
	return nil
}

type stubHealthClient struct {
	status healthpb.HealthCheckResponse_ServingStatus
	err    error
}

func (s *stubHealthClient) Check(ctx context.Context, in *healthpb.HealthCheckRequest, opts ...grpc.CallOption) (*healthpb.HealthCheckResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	st := s.status
	if st == 0 {
		st = healthpb.HealthCheckResponse_SERVING
	}
	return &healthpb.HealthCheckResponse{Status: st}, nil
}

func (s *stubHealthClient) List(context.Context, *healthpb.HealthListRequest, ...grpc.CallOption) (*healthpb.HealthListResponse, error) {
	return &healthpb.HealthListResponse{}, nil
}

func (s *stubHealthClient) Watch(context.Context, *healthpb.HealthCheckRequest, ...grpc.CallOption) (grpc.ServerStreamingClient[healthpb.HealthCheckResponse], error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

type stubLLMClient struct {
	pingErr error
}

func (s *stubLLMClient) Ping(ctx context.Context, in *pb.PingRequest, opts ...grpc.CallOption) (*pb.PingReply, error) {
	if s.pingErr != nil {
		return nil, s.pingErr
	}
	return &pb.PingReply{Msg: "pong"}, nil
}

func (s *stubLLMClient) Generate(context.Context, *pb.GenerateRequest, ...grpc.CallOption) (*pb.GenerateResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubLLMClient) GenerateStream(context.Context, *pb.GenerateRequest, ...grpc.CallOption) (pb.LLMService_GenerateStreamClient, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubLLMClient) Transcribe(context.Context, *pb.TranscribeRequest, ...grpc.CallOption) (*pb.TranscribeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubLLMClient) WakeWorker(context.Context, *pb.WakeWorkerRequest, ...grpc.CallOption) (*pb.WakeWorkerReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubLLMClient) SetEnergyMode(context.Context, *pb.SetEnergyModeRequest, ...grpc.CallOption) (*pb.SetEnergyModeReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

type stubNodeRegistryClient struct {
	listResp *pb.ListNodesReply
	listErr  error
}

func (s *stubNodeRegistryClient) ListNodes(ctx context.Context, in *pb.ListNodesRequest, opts ...grpc.CallOption) (*pb.ListNodesReply, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	if s.listResp != nil {
		return s.listResp, nil
	}
	return &pb.ListNodesReply{Nodes: []*pb.NodeInfo{{Name: "worker-small"}, {Name: "worker-big"}}}, nil
}

func (s *stubNodeRegistryClient) RegisterNode(context.Context, *pb.RegisterNodeRequest, ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) Heartbeat(context.Context, *pb.NodeHeartbeatRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) ActiveSince(context.Context, *pb.ActiveSinceRequest, ...grpc.CallOption) (*pb.ListNodesReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) UpdateHardwareInfo(context.Context, *pb.UpdateHardwareInfoRequest, ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) GetHardwareInfo(context.Context, *pb.GetHardwareInfoRequest, ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) ListHardwareInfo(context.Context, *pb.ListHardwareInfoRequest, ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (s *stubNodeRegistryClient) DeleteNode(context.Context, *pb.DeleteNodeRequest, ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func TestMonitorCheckOnceSuccess(t *testing.T) {
	t.Setenv("RETRIEVER_ADDR", "retriever:9001")
	t.Setenv("ORCHESTRATOR_ADDR", "orch:9000")
	t.Setenv("REDIS_HOST", "127.0.0.1")
	t.Setenv("REDIS_PORT", "6379")
	viper.Reset()

	m := newMonitorModel()
	m.redisFactory = func(addr string) (redisPinger, error) {
		return &stubRedisClient{}, nil
	}
	m.retrFactory = func(ctx context.Context, addr string) (healthpb.HealthClient, *grpc.ClientConn, error) {
		return &stubHealthClient{}, nil, nil
	}
	m.orchFactory = func(ctx context.Context, addr string) (pb.LLMServiceClient, pb.NodeRegistryClient, *grpc.ClientConn, error) {
		return &stubLLMClient{}, &stubNodeRegistryClient{}, nil, nil
	}

	m.checkOnce()

	if !m.redisOK {
		t.Fatalf("expected redisOK=true, err=%s", m.redisErr)
	}
	if !m.retrOK {
		t.Fatalf("expected retrOK=true, err=%s", m.retrErr)
	}
	if !m.orchOK {
		t.Fatalf("expected orchOK=true, err=%s", m.orchErr)
	}
	if !m.nodesOK {
		t.Fatalf("expected nodesOK=true, err=%s", m.nodesErr)
	}
	if m.nodeCount != 2 {
		t.Fatalf("expected nodeCount=2, got %d", m.nodeCount)
	}
	if len(m.nodeNames) == 0 || m.nodeNames[0] != "worker-small" {
		t.Fatalf("unexpected node names %v", m.nodeNames)
	}
}

func TestMonitorCheckOnceFailures(t *testing.T) {
	t.Setenv("RETRIEVER_ADDR", "retriever:9001")
	t.Setenv("ORCHESTRATOR_ADDR", "orch:9000")
	t.Setenv("REDIS_HOST", "127.0.0.1")
	t.Setenv("REDIS_PORT", "6379")
	viper.Reset()

	m := newMonitorModel()
	redisErr := errors.New("redis down")
	m.redisFactory = func(addr string) (redisPinger, error) {
		return &stubRedisClient{pingErr: redisErr}, nil
	}
	m.retrFactory = func(ctx context.Context, addr string) (healthpb.HealthClient, *grpc.ClientConn, error) {
		return &stubHealthClient{err: errors.New("rpc failed")}, nil, nil
	}
	m.orchFactory = func(ctx context.Context, addr string) (pb.LLMServiceClient, pb.NodeRegistryClient, *grpc.ClientConn, error) {
		return &stubLLMClient{pingErr: errors.New("no route")}, &stubNodeRegistryClient{}, nil, nil
	}

	m.checkOnce()

	if m.redisOK || !strings.Contains(m.redisErr, "redis down") {
		t.Fatalf("expected redis failure, got ok=%v err=%q", m.redisOK, m.redisErr)
	}
	if m.retrOK || !strings.Contains(m.retrErr, "rpc failed") {
		t.Fatalf("expected retriever failure, got ok=%v err=%q", m.retrOK, m.retrErr)
	}
	if m.orchOK || !strings.Contains(m.orchErr, "no route") {
		t.Fatalf("expected orchestrator failure, got ok=%v err=%q", m.orchOK, m.orchErr)
	}
	if m.nodesOK {
		t.Fatalf("expected nodes check to fail when orchestrator ping fails")
	}
}
