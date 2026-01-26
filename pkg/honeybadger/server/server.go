package server

import (
	"context"

	honeybadgerpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/honeybadger"
)

// Stub implementation for honeybadger server package
type Server struct {
	honeybadgerpb.UnimplementedHoneyNegotiatorServer
}

func NewServer() *Server {
	return &Server{}
}

func (s *Server) Start(addr string) error {
	return nil
}

func (s *Server) Stop() error {
	return nil
}

func (s *Server) SubmitBid(ctx context.Context, bid *honeybadgerpb.Bid) (*honeybadgerpb.Decision, error) {
	// Stub implementation - always grant the bid
	return &honeybadgerpb.Decision{Granted: true}, nil
}

func (s *Server) UpdateBudget(ctx context.Context, req *honeybadgerpb.UpdateBudgetRequest) (*honeybadgerpb.UpdateBudgetReply, error) {
	// Stub implementation - always return success
	return &honeybadgerpb.UpdateBudgetReply{Ok: true}, nil
}
