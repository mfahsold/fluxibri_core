// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration && latentreasoner

package latentreasoner

import (
	"context"
	"fmt"
	"net"
	"testing"

	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	"github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Server bundles a Reasoner-backed gRPC server for integration testing.
type Server struct {
	addr     string
	listener net.Listener
	server   *grpc.Server
	reasoner *orchestrator.Reasoner
}

// Start launches a Reasoner-backed gRPC server and returns a connected client.
func Start(t *testing.T) (*Server, latentpb.LatentReasonerClient) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen latent reasoner")

	s := &Server{
		addr:     lis.Addr().String(),
		listener: lis,
		server:   grpc.NewServer(),
		reasoner: orchestrator.NewReasoner(4096, 32),
	}

	latentpb.RegisterLatentReasonerServer(s.server, &reasonerService{reasoner: s.reasoner})

	go s.server.Serve(lis)

	conn, err := grpc.Dial(s.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial latent reasoner")

	t.Cleanup(func() {
		conn.Close()
		s.Stop()
	})

	return s, latentpb.NewLatentReasonerClient(conn)
}

// Addr returns the listening address of the test server.
func (s *Server) Addr() string {
	if s == nil {
		return ""
	}
	return s.addr
}

// Stop shuts down the gRPC server and closes the listener.
func (s *Server) Stop() {
	if s == nil {
		return
	}
	s.server.GracefulStop()
	_ = s.listener.Close()
}

type reasonerService struct {
	latentpb.UnimplementedLatentReasonerServer
	reasoner *orchestrator.Reasoner
}

func (svc *reasonerService) Reason(ctx context.Context, req *latentpb.LatentRequest) (*latentpb.LatentReply, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}
	if svc.reasoner == nil {
		return nil, fmt.Errorf("reasoner not initialised")
	}

	mode := req.GetMode()
	if mode == "" {
		mode = "auto"
	}

	queryType := orchestrator.ClassifyQuery(req.GetText())
	advice, err := svc.reasoner.Advise(req.GetText(), 5, queryType)
	if err != nil {
		return nil, err
	}

	trace := make([]float32, 0, 8)
	if vec := svc.reasoner.GetCurrentAdvice(); vec != nil && len(vec.Vec) > 0 {
		if len(vec.Vec) < cap(trace) {
			trace = append(trace, vec.Vec...)
		} else {
			trace = append(trace, vec.Vec[:cap(trace)]...)
		}
	}

	response := &latentpb.LatentReply{
		FinalAnswer: fmt.Sprintf(
			"[latent-%s] mode=%s gain=%.3f layers=%d-%d reason=%s",
			queryType.String(), mode, advice.Gain, advice.LayerStart, advice.LayerEnd, advice.Reason,
		),
		Confidence:   advice.Confidence,
		Trace:        trace,
		EvidenceNote: fmt.Sprintf("latent-advice:%s", advice.Reason),
	}

	return response, nil
}
