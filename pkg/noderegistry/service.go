// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"path/filepath"
	"time"

	json "github.com/goccy/go-json"

	"github.com/mfahsold/llm_local/pkg/config"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Service exposes the NodeRegistry via gRPC.
type Service struct {
	pb.UnimplementedNodeRegistryServer
	registry Registry
}

// Registry exposes the underlying registry instance.
func (s *Service) Registry() Registry { return s.registry }

// NewService creates a Service using the path from NODES_FILE or the default path.
func NewService() *Service {
	nodesPath := config.NodesFile()
	hwPath := config.HardwareFile()
	if hwPath == "" {
		hwPath = filepath.Join(filepath.Dir(nodesPath), "hardware.yaml")
	}
	return NewServiceWithRegistry(NewWithHardware(nodesPath, hwPath))
}

// NewServiceWithRegistry exposes a custom registry implementation (e.g. for
// testing) via the gRPC service.
func NewServiceWithRegistry(reg Registry) *Service {
	return &Service{registry: reg}
}

// RegisterNode adds or updates a node entry.
func (s *Service) RegisterNode(ctx context.Context, req *pb.RegisterNodeRequest) (*pb.RegisterNodeReply, error) {
	opts := NodeOptions{
		Tier:      req.GetTier(),
		Models:    req.GetModels(),
		WarmCache: req.GetWarmCache(),
	}
	if err := s.registry.Register(req.GetName(), req.GetIp(), req.GetMac(), opts); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &pb.RegisterNodeReply{Ok: true}, nil
}

// ListNodes returns all registered nodes.
func (s *Service) ListNodes(ctx context.Context, req *pb.ListNodesRequest) (*pb.ListNodesReply, error) {
	entries := s.registry.List()
	nodes := make([]*pb.NodeInfo, 0, len(entries))
	for _, e := range entries {
		nodes = append(nodes, &pb.NodeInfo{
			Name:      e.Name,
			Ip:        e.IP,
			Mac:       e.MAC,
			Tier:      e.Tier,
			Models:    append([]string(nil), e.Models...),
			WarmCache: e.WarmCache,
		})
	}
	return &pb.ListNodesReply{Nodes: nodes}, nil
}

// Heartbeat updates the last seen timestamp for a node.
func (s *Service) Heartbeat(ctx context.Context, req *pb.NodeHeartbeatRequest) (*pb.NodeHeartbeatReply, error) {
	ok := s.registry.UpdateHeartbeat(req.GetName())
	return &pb.NodeHeartbeatReply{Ok: ok}, nil
}

// ActiveSince returns nodes with a recent heartbeat.
func (s *Service) ActiveSince(ctx context.Context, req *pb.ActiveSinceRequest) (*pb.ListNodesReply, error) {
	secs := req.GetSeconds()
	if secs <= 0 {
		secs = 60
	}
	entries := s.registry.ActiveSince(time.Duration(secs) * time.Second)
	nodes := make([]*pb.NodeInfo, 0, len(entries))
	for _, e := range entries {
		nodes = append(nodes, &pb.NodeInfo{
			Name:      e.Name,
			Ip:        e.IP,
			Mac:       e.MAC,
			Tier:      e.Tier,
			Models:    append([]string(nil), e.Models...),
			WarmCache: e.WarmCache,
		})
	}
	return &pb.ListNodesReply{Nodes: nodes}, nil
}

// UpdateHardwareInfo stores hardware details for a node.
func (s *Service) UpdateHardwareInfo(ctx context.Context, req *pb.UpdateHardwareInfoRequest) (*pb.NodeHeartbeatReply, error) {
	data, err := json.Marshal(req.GetInfo())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	ok := s.registry.SetHardwareInfo(req.GetName(), data)
	return &pb.NodeHeartbeatReply{Ok: ok}, nil
}

// GetHardwareInfo retrieves stored hardware details.
func (s *Service) GetHardwareInfo(ctx context.Context, req *pb.GetHardwareInfoRequest) (*pb.HardwareInfo, error) {
	data, ok := s.registry.GetHardwareInfo(req.GetName())
	if !ok {
		return nil, status.Error(codes.NotFound, "not found")
	}
	var info pb.HardwareInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &info, nil
}

// ListHardwareInfo returns all stored hardware details keyed by node name.
func (s *Service) ListHardwareInfo(ctx context.Context, req *pb.ListHardwareInfoRequest) (*pb.ListHardwareInfoReply, error) {
	entries := s.registry.ListHardwareInfo()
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

// DeleteNode removes an entry from the registry.
func (s *Service) DeleteNode(ctx context.Context, req *pb.DeleteNodeRequest) (*pb.DeleteNodeReply, error) {
	if err := s.registry.Delete(req.GetName()); err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	return &pb.DeleteNodeReply{Ok: true}, nil
}

// Close releases file watchers held by the underlying registry.
func (s *Service) Close() error { return s.registry.Close() }
