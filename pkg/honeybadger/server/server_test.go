// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/honeybadger"
)

func TestServerSubmitBid(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer()
	srv := &Server{Budget: 2}
	pb.RegisterHoneyNegotiatorServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	defer s.Stop()

	conn, err := grpc.DialContext(context.Background(), lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	c := pb.NewHoneyNegotiatorClient(conn)

	resp, err := c.SubmitBid(context.Background(), &pb.Bid{EnergyJ: 1, Quality: 1})
	if err != nil {
		t.Fatalf("SubmitBid: %v", err)
	}
	if !resp.GetGranted() {
		t.Fatalf("expected granted")
	}

	// update budget to lower than energy
	_, err = c.UpdateBudget(context.Background(), &pb.UpdateBudgetRequest{Budget: 0.5})
	if err != nil {
		t.Fatalf("UpdateBudget: %v", err)
	}
	resp, err = c.SubmitBid(context.Background(), &pb.Bid{EnergyJ: 1, Quality: 1})
	if err != nil {
		t.Fatalf("SubmitBid2: %v", err)
	}
	if resp.GetGranted() {
		t.Fatalf("expected reject")
	}
}
