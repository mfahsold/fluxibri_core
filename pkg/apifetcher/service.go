package apifetcher

import (
	"context"
	"io"
	"net/http"
	"time"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// Service implements the APIFetcher gRPC interface. It performs simple
// HTTP requests on behalf of workers so outbound traffic is centralized.
type Service struct {
	pb.UnimplementedAPIFetcherServer
	client *http.Client
}

// NewService creates an APIFetcher with a shared HTTP client.
func NewService() *Service {
	return &Service{client: &http.Client{Timeout: 15 * time.Second}}
}

// Fetch performs an HTTP request and returns the response body and status code.
func (s *Service) Fetch(ctx context.Context, req *pb.APICallRequest) (*pb.APICallResponse, error) {
	method := req.GetMethod()
	if method == "" {
		method = http.MethodGet
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, req.GetUrl(), nil)
	if err != nil {
		return nil, err
	}
	for k, v := range req.GetHeaders() {
		httpReq.Header.Set(k, v)
	}
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &pb.APICallResponse{Status: int32(resp.StatusCode), Body: data}, nil
}
