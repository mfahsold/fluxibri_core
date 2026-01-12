package apifetcher

import (
	"context"

	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// Stub implementation for apifetcher package
type Client struct{}

func NewClient() *Client {
	return &Client{}
}

func (c *Client) Fetch(url string) ([]byte, error) {
	return []byte("stub response"), nil
}

// Service implements the APIFetcherServer interface
type Service struct {
	*orchestratorpb.UnimplementedAPIFetcherServer
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Fetch(ctx context.Context, req *orchestratorpb.APICallRequest) (*orchestratorpb.APICallResponse, error) {
	// Stub implementation - return a basic response
	return &orchestratorpb.APICallResponse{
		Status: 200,
		Body:   []byte("stub API response"),
	}, nil
}
