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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	logger.Metric("test_nodes_file", path, "path")
	logger.Success("gRPC test server started")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Register Node")
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	testutil.AssertNoError(t, err, "register node n1")
	logger.Success("Node n1 registered successfully")
	logger.SectionEnd("Register Node")

	logger.SectionStart("List Nodes")
	resp, err := client.ListNodes(context.Background(), &pb.ListNodesRequest{})
	testutil.AssertNoError(t, err, "list nodes")
	testutil.AssertEqual(t, 1, len(resp.GetNodes()), "expected 1 node in list")

	n := resp.GetNodes()[0]
	testutil.AssertEqual(t, "n1", n.GetName(), "node name")
	testutil.AssertEqual(t, "192.168.0.2", n.GetIp(), "node IP")
	testutil.AssertEqual(t, "AA:BB:CC:DD:EE:FF", n.GetMac(), "node MAC")
	logger.Metric("registered_nodes", 1, "count")
	logger.Success("Node listing verified")
	logger.SectionEnd("List Nodes")
}

func TestServiceRegisterIPv6(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	logger.Metric("test_nodes_file", path, "path")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Register IPv6 Node")
	ip := "2001:db8::2"
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: ip, Mac: "AA:BB:CC:DD:EE:FF"})
	testutil.AssertNoError(t, err, "register IPv6 node")
	logger.Metric("ipv6_address", ip, "address")
	logger.Success("IPv6 node registered successfully")
	logger.SectionEnd("Register IPv6 Node")

	logger.SectionStart("Verify IPv6 Node Listing")
	resp, err := client.ListNodes(context.Background(), &pb.ListNodesRequest{})
	testutil.AssertNoError(t, err, "list nodes with IPv6")
	testutil.AssertEqual(t, 1, len(resp.GetNodes()), "expected 1 IPv6 node")
	testutil.AssertEqual(t, ip, resp.GetNodes()[0].GetIp(), "IPv6 address in listing")
	logger.Success("IPv6 node listing verified")
	logger.SectionEnd("Verify IPv6 Node Listing")
}

func TestServiceInvalidIP(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	logger.Metric("test_nodes_file", path, "path")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Test Invalid IP Rejection")
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "bad", Ip: "999.1.1.1", Mac: "AA:BB:CC:DD:EE:FF"})
	testutil.AssertNotNil(t, err, "expected error for invalid IP")

	st, ok := status.FromError(err)
	testutil.AssertTrue(t, ok, "error should be gRPC status")
	testutil.AssertEqual(t, codes.InvalidArgument, st.Code(), "expected InvalidArgument code")
	logger.Metric("invalid_ip", "999.1.1.1", "address")
	logger.Success("Invalid IP correctly rejected")
	logger.SectionEnd("Test Invalid IP Rejection")
}

func TestServiceHeartbeat(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	conn, cleanup := startTestServer(t, path)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	logger.Metric("test_nodes_file", path, "path")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Register Node for Heartbeat")
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	testutil.AssertNoError(t, err, "register node for heartbeat test")
	logger.Success("Node registered for heartbeat testing")
	logger.SectionEnd("Register Node for Heartbeat")

	logger.SectionStart("Test Valid Heartbeat")
	hb, err := client.Heartbeat(context.Background(), &pb.NodeHeartbeatRequest{Name: "n1"})
	testutil.AssertNoError(t, err, "send heartbeat for registered node")
	testutil.AssertTrue(t, hb.GetOk(), "heartbeat should be acknowledged")
	logger.Success("Valid heartbeat acknowledged")
	logger.SectionEnd("Test Valid Heartbeat")

	logger.SectionStart("Test Invalid Heartbeat")
	missing, err := client.Heartbeat(context.Background(), &pb.NodeHeartbeatRequest{Name: "missing"})
	testutil.AssertNoError(t, err, "send heartbeat for missing node")
	testutil.AssertFalse(t, missing.GetOk(), "heartbeat for missing node should fail")
	logger.Success("Invalid heartbeat correctly rejected")
	logger.SectionEnd("Test Invalid Heartbeat")
}

func TestServiceHardwareInfoAndDelete(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.yaml")
	hwPath := filepath.Join(dir, "hardware.yaml")
	os.Setenv("HARDWARE_FILE", hwPath)

	conn, cleanup := startTestServer(t, nodesPath)
	client := pb.NewNodeRegistryClient(conn)
	logger.Metric("nodes_file", nodesPath, "path")
	logger.Metric("hardware_file", hwPath, "path")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Register Node")
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "n1", Ip: "192.168.0.2", Mac: "AA:BB:CC:DD:EE:FF"})
	testutil.AssertNoError(t, err, "register node n1")
	logger.Success("Node registered successfully")
	logger.SectionEnd("Register Node")

	logger.SectionStart("Update Hardware Info")
	update := &pb.UpdateHardwareInfoRequest{
		Name: "n1",
		Info: &pb.HardwareInfo{Cores: 4, MemoryGb: 8, HasGpu: true},
	}
	upResp, err := client.UpdateHardwareInfo(context.Background(), update)
	testutil.AssertNoError(t, err, "update hardware info")
	testutil.AssertTrue(t, upResp.GetOk(), "hardware update should be acknowledged")
	logger.Metric("hardware_cores", 4, "count")
	logger.Metric("hardware_memory", 8, "GB")
	logger.Metric("hardware_has_gpu", true, "bool")
	logger.Success("Hardware info updated successfully")
	logger.SectionEnd("Update Hardware Info")

	logger.SectionStart("Get Hardware Info")
	got, err := client.GetHardwareInfo(context.Background(), &pb.GetHardwareInfoRequest{Name: "n1"})
	testutil.AssertNoError(t, err, "get hardware info")
	testutil.AssertEqual(t, int32(4), got.GetCores(), "hardware cores")
	testutil.AssertEqual(t, float32(8), got.GetMemoryGb(), "hardware memory")
	testutil.AssertTrue(t, got.GetHasGpu(), "hardware has GPU")
	logger.Success("Hardware info retrieved correctly")
	logger.SectionEnd("Get Hardware Info")

	logger.SectionStart("List Hardware Info")
	list, err := client.ListHardwareInfo(context.Background(), &pb.ListHardwareInfoRequest{})
	testutil.AssertNoError(t, err, "list hardware info")
	testutil.AssertEqual(t, 1, len(list.GetInfo()), "expected 1 hardware entry")

	li, ok := list.GetInfo()["n1"]
	testutil.AssertTrue(t, ok, "hardware entry should exist")
	testutil.AssertEqual(t, int32(4), li.GetCores(), "listed hardware cores")
	testutil.AssertEqual(t, float32(8), li.GetMemoryGb(), "listed hardware memory")
	testutil.AssertTrue(t, li.GetHasGpu(), "listed hardware has GPU")
	logger.Success("Hardware info listing verified")
	logger.SectionEnd("List Hardware Info")

	logger.SectionStart("Delete Node")
	del, err := client.DeleteNode(context.Background(), &pb.DeleteNodeRequest{Name: "n1"})
	testutil.AssertNoError(t, err, "delete node")
	testutil.AssertTrue(t, del.GetOk(), "delete should be acknowledged")
	logger.Success("Node deleted successfully")
	logger.SectionEnd("Delete Node")

	logger.SectionStart("Verify Deletion")
	_, err = client.GetHardwareInfo(context.Background(), &pb.GetHardwareInfoRequest{Name: "n1"})
	st, _ := status.FromError(err)
	testutil.AssertNotNil(t, st, "expected error after deletion")
	testutil.AssertEqual(t, codes.NotFound, st.Code(), "expected NotFound after deletion")

	empty, err := client.ListHardwareInfo(context.Background(), &pb.ListHardwareInfoRequest{})
	testutil.AssertNoError(t, err, "list hardware after deletion")
	testutil.AssertEqual(t, 0, len(empty.GetInfo()), "expected no hardware entries after deletion")
	logger.Success("Deletion verified - no hardware info remains")
	logger.SectionEnd("Verify Deletion")

	logger.SectionStart("Verify File State After Reload")
	cleanup()

	reg := NewWithHardware(nodesPath, hwPath)
	defer reg.Close()
	testutil.AssertEqual(t, 0, len(reg.List()), "expected no nodes after reload")
	_, ok = reg.GetHardwareInfo("n1")
	testutil.AssertFalse(t, ok, "expected no hardware info after reload")
	logger.Success("File state verified after reload")
	logger.SectionEnd("Verify File State After Reload")
}
