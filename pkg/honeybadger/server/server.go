// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"fmt"

	"github.com/mfahsold/fluxibri_core/pkg/honeybadger/policy"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/honeybadger"
)

// Server implements the HoneyNegotiator gRPC service.
type Server struct {
	pb.UnimplementedHoneyNegotiatorServer
	Pol    *policy.Policy
	Budget float64
}

// SubmitBid applies the policy to decide whether the bid is granted.
func (s *Server) SubmitBid(ctx context.Context, in *pb.Bid) (*pb.Decision, error) {
	if in == nil {
		return nil, fmt.Errorf("nil bid")
	}
	if s.Pol == nil {
		s.Pol = policy.New()
	}
	allowed := s.Pol.Decide(in.GetQuality(), in.GetEnergyJ(), in.GetLatencyMs(), s.Budget)
	s.Pol.Update(allowed)
	return &pb.Decision{Granted: allowed}, nil
}

// UpdateBudget sets a new energy budget.
func (s *Server) UpdateBudget(ctx context.Context, in *pb.UpdateBudgetRequest) (*pb.UpdateBudgetReply, error) {
	s.Budget = in.GetBudget()
	metrics.PowerBudget.Set(s.Budget)
	logging.Logger.Sugar().Infof("[honeybadger] power budget set to %.3f", s.Budget)
	return &pb.UpdateBudgetReply{Ok: true}, nil
}
