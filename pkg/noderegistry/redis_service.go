// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"encoding/json"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RedisService exposes the RedisRegistry via gRPC.
type RedisService struct {
	pb.UnimplementedNodeRegistryServer
	reg Registry
}

// NewRedisService creates a Redis-backed NodeRegistry service.
func NewRedisService(rdb *redis.Client, ttl time.Duration) *RedisService {
	return &RedisService{reg: NewRedisRegistry(rdb, ttl)}
}

// Registry exposes the underlying registry.
func (s *RedisService) Registry() Registry { return s.reg }

func (s *RedisService) RegisterNode(ctx context.Context, req *pb.RegisterNodeRequest) (*pb.RegisterNodeReply, error) {
	opts := NodeOptions{
		Tier:      req.GetTier(),
		Models:    req.GetModels(),
		WarmCache: req.GetWarmCache(),
		Backends:  req.GetBackends(),
		Zone:      req.GetZone(),
	}
	if err := s.reg.Register(req.GetName(), req.GetIp(), req.GetMac(), opts); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &pb.RegisterNodeReply{Ok: true}, nil
}

func (s *RedisService) ListNodes(ctx context.Context, req *pb.ListNodesRequest) (*pb.ListNodesReply, error) {
	entries := s.reg.List()
	nodes := make([]*pb.NodeInfo, 0, len(entries))
	for _, e := range entries {
		nodes = append(nodes, &pb.NodeInfo{
			Name:      e.Name,
			Ip:        e.IP,
			Mac:       e.MAC,
			Tier:      e.Tier,
			Models:    append([]string(nil), e.Models...),
			Backends:  append([]string(nil), e.Backends...),
			WarmCache: e.WarmCache,
		})
	}
	return &pb.ListNodesReply{Nodes: nodes}, nil
}

func (s *RedisService) Heartbeat(ctx context.Context, req *pb.NodeHeartbeatRequest) (*pb.NodeHeartbeatReply, error) {
	ok := s.reg.UpdateHeartbeat(req.GetName())
	return &pb.NodeHeartbeatReply{Ok: ok}, nil
}

func (s *RedisService) ActiveSince(ctx context.Context, req *pb.ActiveSinceRequest) (*pb.ListNodesReply, error) {
	secs := req.GetSeconds()
	if secs <= 0 {
		secs = 60
	}
	entries := s.reg.ActiveSince(time.Duration(secs) * time.Second)
	nodes := make([]*pb.NodeInfo, 0, len(entries))
	for _, e := range entries {
		nodes = append(nodes, &pb.NodeInfo{
			Name:      e.Name,
			Ip:        e.IP,
			Mac:       e.MAC,
			Tier:      e.Tier,
			Models:    append([]string(nil), e.Models...),
			Backends:  append([]string(nil), e.Backends...),
			WarmCache: e.WarmCache,
		})
	}
	return &pb.ListNodesReply{Nodes: nodes}, nil
}

func (s *RedisService) UpdateHardwareInfo(ctx context.Context, req *pb.UpdateHardwareInfoRequest) (*pb.NodeHeartbeatReply, error) {
	b, err := json.Marshal(req.GetInfo())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if ok := s.reg.SetHardwareInfo(req.GetName(), b); !ok {
		return nil, status.Error(codes.NotFound, "not found")
	}
	return &pb.NodeHeartbeatReply{Ok: true}, nil
}
func (s *RedisService) GetHardwareInfo(ctx context.Context, req *pb.GetHardwareInfoRequest) (*pb.HardwareInfo, error) {
	data, ok := s.reg.GetHardwareInfo(req.GetName())
	if !ok {
		return nil, status.Error(codes.NotFound, "not found")
	}
	var info pb.HardwareInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &info, nil
}

func (s *RedisService) ListHardwareInfo(ctx context.Context, req *pb.ListHardwareInfoRequest) (*pb.ListHardwareInfoReply, error) {
	entries := s.reg.ListHardwareInfo()
	out := make(map[string]*pb.HardwareInfo, len(entries))
	for name, data := range entries {
		var info pb.HardwareInfo
		if err := json.Unmarshal(data, &info); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		out[name] = &info
	}
	return &pb.ListHardwareInfoReply{Info: out}, nil
}

func (s *RedisService) DeleteNode(ctx context.Context, req *pb.DeleteNodeRequest) (*pb.DeleteNodeReply, error) {
	if err := s.reg.Delete(req.GetName()); err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	return &pb.DeleteNodeReply{Ok: true}, nil
}

func (s *RedisService) Close() error { return s.reg.Close() }
