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

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/honeybadger"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestServerSubmitBid(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup gRPC Server")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen on port")
	s := grpc.NewServer()
	srv := &Server{Budget: 2}
	pb.RegisterHoneyNegotiatorServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	defer s.Stop()
	logger.Metric("server_budget", srv.Budget, "energy_joules")
	logger.SectionEnd("Setup gRPC Server")

	logger.SectionStart("Setup gRPC Client")
	conn, err := grpc.DialContext(context.Background(), lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial server")
	defer func() { _ = conn.Close() }()
	c := pb.NewHoneyNegotiatorClient(conn)
	logger.SectionEnd("Setup gRPC Client")

	logger.SectionStart("Submit First Bid (Should Grant)")
	resp, err := c.SubmitBid(context.Background(), &pb.Bid{EnergyJ: 1, Quality: 1})
	testutil.AssertNoError(t, err, "submit first bid")
	testutil.AssertTrue(t, resp.GetGranted(), "first bid should be granted")
	logger.Metric("first_bid_energy", 1.0, "joules")
	logger.Metric("first_bid_quality", 1.0, "score")
	logger.Success("First bid granted successfully")
	logger.SectionEnd("Submit First Bid (Should Grant)")

	logger.SectionStart("Update Budget to Lower Value")
	_, err = c.UpdateBudget(context.Background(), &pb.UpdateBudgetRequest{Budget: 0.5})
	testutil.AssertNoError(t, err, "update budget")
	logger.Metric("updated_budget", 0.5, "joules")
	logger.SectionEnd("Update Budget to Lower Value")

	logger.SectionStart("Submit Second Bid (Should Reject)")
	resp, err = c.SubmitBid(context.Background(), &pb.Bid{EnergyJ: 1, Quality: 1})
	testutil.AssertNoError(t, err, "submit second bid")
	testutil.AssertFalse(t, resp.GetGranted(), "second bid should be rejected")
	logger.Metric("second_bid_energy", 1.0, "joules")
	logger.Metric("second_bid_quality", 1.0, "score")
	logger.Success("Second bid correctly rejected due to insufficient budget")
	logger.SectionEnd("Submit Second Bid (Should Reject)")
}
