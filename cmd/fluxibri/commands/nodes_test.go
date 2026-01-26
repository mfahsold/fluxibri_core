// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

func TestNodesListJSON(t *testing.T) {
	WithHUDQuietScope(false, func() {
		stub := &stubNodeClient{
			listNodesResp: &pb.ListNodesReply{
				Nodes: []*pb.NodeInfo{
					{
						Name:      "alpha",
						Tier:      "gpu",
						Ip:        "10.0.0.5",
						Mac:       "aa:bb:cc",
						Models:    []string{"mixtral"},
						Backends:  []string{"llama.cpp"},
						WarmCache: true,
					},
				},
			},
			hardwareResp: &pb.ListHardwareInfoReply{
				Info: map[string]*pb.HardwareInfo{
					"alpha": {Cores: 32, MemoryGb: 128, HasGpu: true},
				},
			},
		}
		var closed bool
		deps := NodesDeps{
			Dial: func(addr string) (NodeConn, pb.NodeRegistryClient, error) {
				return closerFunc(func() error { closed = true; return nil }), stub, nil
			},
		}

		root := &cobra.Command{Use: "root"}
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.AddCommand(NewNodesCommand(deps))

		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(io.Discard)
		root.SetArgs([]string{"nodes", "list", "--json"})

		require.NoError(t, root.Execute())
		require.True(t, closed, "connection should close")
		require.JSONEq(t, `[
			{
				"name":"alpha",
				"tier":"gpu",
				"ip":"10.0.0.5",
				"mac":"aa:bb:cc",
				"models":["mixtral"],
				"backends":["llama.cpp"],
				"warm_cache":true,
				"hardware":{"cores":32,"memory_gb":128,"has_gpu":true}
			}
		]`, out.String())
	})
}

func TestNodesListNoHardwareWhenFlagSet(t *testing.T) {
	stub := &stubNodeClient{
		listNodesResp: &pb.ListNodesReply{
			Nodes: []*pb.NodeInfo{{Name: "alpha"}},
		},
	}
	deps := NodesDeps{
		Dial: func(addr string) (NodeConn, pb.NodeRegistryClient, error) {
			return closerFunc(func() error { return nil }), stub, nil
		},
	}

	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewNodesCommand(deps))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"nodes", "list", "--no-hardware"})

	require.NoError(t, root.Execute())
	require.False(t, stub.hardwareCalled)
}

func TestNodesListActiveWindowUsesActiveSince(t *testing.T) {
	stub := &stubNodeClient{
		activeResp: &pb.ListNodesReply{Nodes: []*pb.NodeInfo{{Name: "recent"}}},
	}
	deps := NodesDeps{
		Dial: func(addr string) (NodeConn, pb.NodeRegistryClient, error) {
			return closerFunc(func() error { return nil }), stub, nil
		},
	}

	var out bytes.Buffer
	root := &cobra.Command{Use: "root"}
	root.AddCommand(NewNodesCommand(deps))
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"nodes", "list", "--active=2m"})

	require.NoError(t, root.Execute())
	require.True(t, stub.activeCalled)
	require.Contains(t, out.String(), "recent")
}

func TestNodesListNoNodesQuiet(t *testing.T) {
	WithHUDQuietScope(false, func() {
		stub := &stubNodeClient{
			listNodesResp: &pb.ListNodesReply{},
		}
		deps := NodesDeps{
			Dial: func(addr string) (NodeConn, pb.NodeRegistryClient, error) {
				return closerFunc(func() error { return nil }), stub, nil
			},
		}
		var out bytes.Buffer
		root := &cobra.Command{Use: "root"}
		root.AddCommand(NewNodesCommand(deps))
		root.SetOut(&out)
		root.SetErr(io.Discard)
		root.SetArgs([]string{"nodes", "list"})

		require.NoError(t, root.Execute())
		require.Contains(t, out.String(), "No nodes registered.")
	})
}

// --- test helpers ---

type closerFunc func() error

func (c closerFunc) Close() error { return c() }

type stubNodeClient struct {
	listNodesResp  *pb.ListNodesReply
	listErr        error
	activeResp     *pb.ListNodesReply
	activeErr      error
	hardwareResp   *pb.ListHardwareInfoReply
	hardwareErr    error
	hardwareCalled bool
	activeCalled   bool
}

func (s *stubNodeClient) RegisterNode(ctx context.Context, in *pb.RegisterNodeRequest, opts ...grpc.CallOption) (*pb.RegisterNodeReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubNodeClient) ListNodes(ctx context.Context, in *pb.ListNodesRequest, opts ...grpc.CallOption) (*pb.ListNodesReply, error) {
	if s.listNodesResp == nil && s.listErr == nil {
		return &pb.ListNodesReply{}, nil
	}
	return s.listNodesResp, s.listErr
}

func (s *stubNodeClient) Heartbeat(ctx context.Context, in *pb.NodeHeartbeatRequest, opts ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubNodeClient) ActiveSince(ctx context.Context, in *pb.ActiveSinceRequest, opts ...grpc.CallOption) (*pb.ListNodesReply, error) {
	s.activeCalled = true
	if s.activeResp != nil || s.activeErr != nil {
		return s.activeResp, s.activeErr
	}
	return &pb.ListNodesReply{}, nil
}

func (s *stubNodeClient) UpdateHardwareInfo(ctx context.Context, in *pb.UpdateHardwareInfoRequest, opts ...grpc.CallOption) (*pb.NodeHeartbeatReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubNodeClient) GetHardwareInfo(ctx context.Context, in *pb.GetHardwareInfoRequest, opts ...grpc.CallOption) (*pb.HardwareInfo, error) {
	return nil, errors.New("not implemented")
}

func (s *stubNodeClient) ListHardwareInfo(ctx context.Context, in *pb.ListHardwareInfoRequest, opts ...grpc.CallOption) (*pb.ListHardwareInfoReply, error) {
	s.hardwareCalled = true
	if s.hardwareResp != nil || s.hardwareErr != nil {
		return s.hardwareResp, s.hardwareErr
	}
	return &pb.ListHardwareInfoReply{}, nil
}

func (s *stubNodeClient) DeleteNode(ctx context.Context, in *pb.DeleteNodeRequest, opts ...grpc.CallOption) (*pb.DeleteNodeReply, error) {
	return nil, errors.New("not implemented")
}
