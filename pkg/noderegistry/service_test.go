// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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
	t.Setenv("NODE_REGISTRY_BACKEND", "file")
	s := grpc.NewServer()
	svc, err := NewService()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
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

func TestServiceRegisterIPv6(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	ip := "2001:db8::2"
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: ip, Mac: "AA:BB:CC:DD:EE:FF"})
	if err != nil {
		t.Fatalf("RegisterNode: %v", err)
	}
	resp, err := client.ListNodes(context.Background(), &pb.ListNodesRequest{})
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	if len(resp.GetNodes()) != 1 || resp.GetNodes()[0].GetIp() != ip {
		t.Fatalf("unexpected nodes %v", resp.GetNodes())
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

func TestServiceHardwareInfoAndDelete(t *testing.T) {
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hwPath := filepath.Join(dir, "hardware.yaml")
	os.Setenv("HARDWARE_FILE", hwPath)

	conn, cleanup := startTestServer(t, nodesPath)
	client := pb.NewNodeRegistryClient(conn)

	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	if err != nil {
		cleanup()
		t.Fatalf("RegisterNode: %v", err)
	}

	update := &pb.UpdateHardwareInfoRequest{
		Name: "n1",
		Info: &pb.HardwareInfo{Cores: 4, MemoryGb: 8, HasGpu: true},
	}
	upResp, err := client.UpdateHardwareInfo(context.Background(), update)
	if err != nil {
		cleanup()
		t.Fatalf("UpdateHardwareInfo: %v", err)
	}
	if !upResp.GetOk() {
		cleanup()
		t.Fatalf("expected UpdateHardwareInfo ok")
	}

	got, err := client.GetHardwareInfo(context.Background(), &pb.GetHardwareInfoRequest{Name: "n1"})
	if err != nil {
		cleanup()
		t.Fatalf("GetHardwareInfo: %v", err)
	}
	if got.GetCores() != 4 || got.GetMemoryGb() != 8 || !got.GetHasGpu() {
		cleanup()
		t.Fatalf("unexpected hardware info %+v", got)
	}

	list, err := client.ListHardwareInfo(context.Background(), &pb.ListHardwareInfoRequest{})
	if err != nil {
		cleanup()
		t.Fatalf("ListHardwareInfo: %v", err)
	}
	if len(list.GetInfo()) != 1 {
		cleanup()
		t.Fatalf("expected 1 hardware entry, got %v", list.GetInfo())
	}
	li, ok := list.GetInfo()["n1"]
	if !ok || li.GetCores() != 4 || li.GetMemoryGb() != 8 || !li.GetHasGpu() {
		cleanup()
		t.Fatalf("unexpected list hardware info %+v", li)
	}

	del, err := client.DeleteNode(context.Background(), &pb.DeleteNodeRequest{Name: "n1"})
	if err != nil || !del.GetOk() {
		cleanup()
		t.Fatalf("DeleteNode: %v %v", err, del)
	}

	_, err = client.GetHardwareInfo(context.Background(), &pb.GetHardwareInfoRequest{Name: "n1"})
	st, _ := status.FromError(err)
	if st == nil || st.Code() != codes.NotFound {
		cleanup()
		t.Fatalf("expected NotFound after delete, got %v", err)
	}

	empty, err := client.ListHardwareInfo(context.Background(), &pb.ListHardwareInfoRequest{})
	if err != nil {
		cleanup()
		t.Fatalf("ListHardwareInfo after delete: %v", err)
	}
	if len(empty.GetInfo()) != 0 {
		cleanup()
		t.Fatalf("expected no hardware entries after delete, got %v", empty.GetInfo())
	}

	cleanup()

	reg := NewWithHardware(nodesPath, hwPath)
	defer reg.Close()
	if entries := reg.List(); len(entries) != 0 {
		t.Fatalf("expected no nodes after reload, got %v", entries)
	}
	if _, ok := reg.GetHardwareInfo("n1"); ok {
		t.Fatalf("expected no hardware info after reload")
	}
}
