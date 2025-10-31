// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"net"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const redisBufSize = 1024 * 1024

func startRedisTestServer(t *testing.T) (*grpc.ClientConn, func()) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l := bufconn.Listen(redisBufSize)
	s := grpc.NewServer()
	svc := NewRedisService(rdb, 0)
	pb.RegisterNodeRegistryServer(s, svc)
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		testutil.AssertNoError(t, err, "dial")
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
		svc.Close()
		mr.Close()
	}
	return conn, cleanup
}

func TestRedisServiceRegisterAndList(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	conn, cleanup := startRedisTestServer(t)
	defer cleanup()
	client := pb.NewNodeRegistryClient(conn)
	_, err := client.RegisterNode(context.Background(), &pb.RegisterNodeRequest{Name: "r1", Ip: "192.168.1.2", Mac: "AA:BB:CC:DD:EE:11"})
	if err != nil {
		testutil.AssertNoError(t, err, "register")
	}
	resp, err := client.ListNodes(context.Background(), &pb.ListNodesRequest{})
	if err != nil {
		testutil.AssertNoError(t, err, "list")
	}
	testutil.AssertEqual(t, len(resp.GetNodes()), 1, "expected exactly one node")
	if len(resp.GetNodes()) > 0 {
		testutil.AssertEqual(t, resp.GetNodes()[0].GetName(), "r1", "expected node name 'r1'")
	}
}
